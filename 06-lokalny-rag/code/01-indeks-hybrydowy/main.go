// plik: 01-indeks-hybrydowy/main.go
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Fragment reprezentuje pojedynczy kawałek (chunk) dokumentu w lokalnym indeksie RAG.
type Fragment struct {
	ID     string
	Zrodlo string
	Tresc  string
	Wektor []float64
}

// WynikRankingu łączy identyfikator fragmentu z wynikiem punktowym wybranej metody.
type WynikRankingu struct {
	ID    string
	Wynik float64
}

// PodzielNaChunki dzieli długi tekst na fragmenty po ok. maksZnakow z zakładką (overlap),
// starając się ciąć na granicach akapitów lub spacji, żeby nie rozrywać słów.
func PodzielNaChunki(zrodlo, tekst string, maksZnakow, zakladka int) []Fragment {
	runy := []rune(strings.TrimSpace(tekst))
	if len(runy) == 0 {
		return nil
	}
	if maksZnakow <= 0 {
		maksZnakow = 400
	}
	if zakladka < 0 || zakladka >= maksZnakow {
		zakladka = maksZnakow / 5
	}

	var wynik []Fragment
	start := 0
	nr := 1
	for start < len(runy) {
		koniec := start + maksZnakow
		if koniec > len(runy) {
			koniec = len(runy)
		} else {
			// Cofamy się do najbliższej spacji lub nowej linii w ostatnich 20% okna.
			minGranica := start + (maksZnakow*4)/5
			for i := koniec; i > minGranica; i-- {
				if unicode.IsSpace(runy[i-1]) {
					koniec = i
					break
				}
			}
		}
		kawalek := strings.TrimSpace(string(runy[start:koniec]))
		if kawalek != "" {
			wynik = append(wynik, Fragment{
				ID:     fmt.Sprintf("%s#%d", zrodlo, nr),
				Zrodlo: zrodlo,
				Tresc:  kawalek,
			})
			nr++
		}
		if koniec == len(runy) {
			break
		}
		start = koniec - zakladka
	}
	return wynik
}

// TokenizujPL dzieli polski tekst na znormalizowane tokeny leksykalne (pod BM25).
func TokenizujPL(tekst string) []string {
	var tok []string
	var buf strings.Builder
	for _, r := range strings.ToLower(tekst) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' {
			buf.WriteRune(r)
		} else if buf.Len() > 0 {
			s := strings.Trim(buf.String(), "-")
			if len([]rune(s)) >= 2 {
				tok = append(tok, s)
			}
			buf.Reset()
		}
	}
	if buf.Len() > 0 {
		s := strings.Trim(buf.String(), "-")
		if len([]rune(s)) >= 2 {
			tok = append(tok, s)
		}
	}
	return tok
}

// SzukajBM25 implementuje klasyczny ranking Okapi BM25 (k1=1.5, b=0.75) nad listą fragmentów.
func SzukajBM25(pytanie string, fragmenty []Fragment) []WynikRankingu {
	if len(fragmenty) == 0 {
		return nil
	}
	const (
		k1 = 1.5
		b  = 0.75
	)
	n := float64(len(fragmenty))
	docTok := make([][]string, len(fragmenty))
	df := make(map[string]int)
	sumaDl := 0

	for i, f := range fragmenty {
		toki := TokenizujPL(f.Tresc)
		docTok[i] = toki
		sumaDl += len(toki)
		widziane := make(map[string]bool)
		for _, t := range toki {
			if !widziane[t] {
				df[t]++
				widziane[t] = true
			}
		}
	}
	sredniaDl := float64(sumaDl) / n
	if sredniaDl == 0 {
		sredniaDl = 1
	}

	zapTok := TokenizujPL(pytanie)
	wyniki := make([]WynikRankingu, 0, len(fragmenty))
	for i, f := range fragmenty {
		tf := make(map[string]int)
		for _, t := range docTok[i] {
			tf[t]++
		}
		dl := float64(len(docTok[i]))
		score := 0.0
		for _, qt := range zapTok {
			czest := float64(tf[qt])
			if czest == 0 {
				continue
			}
			d := float64(df[qt])
			idf := math.Log((n-d+0.5)/(d+0.5) + 1.0)
			score += idf * (czest * (k1 + 1.0)) / (czest + k1*(1.0-b+b*(dl/sredniaDl)))
		}
		wyniki = append(wyniki, WynikRankingu{ID: f.ID, Wynik: score})
	}
	sort.SliceStable(wyniki, func(i, j int) bool { return wyniki[i].Wynik > wyniki[j].Wynik })
	return wyniki
}

// PodobienstwoKosinusowe liczy cos(a, b) w przedziale [-1, 1].
func PodobienstwoKosinusowe(a, b []float64) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var iloczyn, normA, normB float64
	for i := range a {
		iloczyn += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return iloczyn / (math.Sqrt(normA) * math.Sqrt(normB))
}

// SzukajWektorowo sortuje fragmenty malejąco według podobieństwa kosinusowego.
func SzukajWektorowo(wekPytania []float64, fragmenty []Fragment) []WynikRankingu {
	wyniki := make([]WynikRankingu, 0, len(fragmenty))
	for _, f := range fragmenty {
		wyniki = append(wyniki, WynikRankingu{
			ID:    f.ID,
			Wynik: PodobienstwoKosinusowe(wekPytania, f.Wektor),
		})
	}
	sort.SliceStable(wyniki, func(i, j int) bool { return wyniki[i].Wynik > wyniki[j].Wynik })
	return wyniki
}

// PolaczRRF łączy dwa rankingi (BM25 i wektory) metodą Reciprocal Rank Fusion (k=60).
// Ignoruje dokumenty z BM25, które miały zerowy wynik (brak jakichkolwiek wspólnych słów).
func PolaczRRF(bm25, wektory []WynikRankingu, k float64) []WynikRankingu {
	if k <= 0 {
		k = 60
	}
	punkty := make(map[string]float64)
	for poz, r := range bm25 {
		if r.Wynik > 0 {
			punkty[r.ID] += 1.0 / (k + float64(poz+1))
		}
	}
	for poz, r := range wektory {
		punkty[r.ID] += 1.0 / (k + float64(poz+1))
	}
	wyniki := make([]WynikRankingu, 0, len(punkty))
	for id, p := range punkty {
		wyniki = append(wyniki, WynikRankingu{ID: id, Wynik: p})
	}
	sort.SliceStable(wyniki, func(i, j int) bool {
		if wyniki[i].Wynik == wyniki[j].Wynik {
			return wyniki[i].ID < wyniki[j].ID
		}
		return wyniki[i].Wynik > wyniki[j].Wynik
	})
	return wyniki
}

// PobierzEmbeddingi wysyła wsadowe zapytanie na /v1/embeddings w llama-server.
func PobierzEmbeddingi(ctx context.Context, klient *http.Client, url, model string, teksty []string) ([][]float64, error) {
	cialo, err := json.Marshal(map[string]any{
		"model": model,
		"input": teksty,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/embeddings", bytes.NewReader(cialo))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := klient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}
	var odp struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float64 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.Unmarshal(dane, &odp); err != nil {
		return nil, err
	}
	wynik := make([][]float64, len(teksty))
	for _, d := range odp.Data {
		if d.Index >= 0 && d.Index < len(wynik) {
			wynik[d.Index] = d.Embedding
		}
	}
	return wynik, nil
}

func pozycjaID(ranking []WynikRankingu, szukaneID string) int {
	for i, r := range ranking {
		if r.ID == szukaneID {
			return i + 1
		}
	}
	return 999
}

func main() {
	embURL := flag.String("emb-url", "http://127.0.0.1:8082", "adres serwera embeddingów (llama-server --embeddings)")
	flag.Parse()

	fragmenty := []Fragment{
		{ID: "URLOP-1", Zrodlo: "urlopy.md", Tresc: "Pracownikowi ze stażem pracy poniżej 10 lat przysługuje 20 dni roboczych urlopu wypoczynkowego rocznie, a przy stażu co najmniej 10 lat — 26 dni."},
		{ID: "URLOP-2", Zrodlo: "urlopy.md", Tresc: "Urlop na żądanie wynosi maksymalnie 4 dni w roku kalendarzowym i należy go zgłosić najpóźniej w dniu rozpoczęcia przed godziną 9:00."},
		{ID: "DELEG-1", Zrodlo: "delegacje.md", Tresc: "Dieta krajowa podczas wyjazdu służbowego wynosi 45 PLN za pełną dobę. Zwrot kosztów noclegu wymaga faktury VAT wystawionej na firmę."},
		{ID: "DELEG-2", Zrodlo: "delegacje.md", Tresc: "Rozliczenie kosztów przejazdu prywatnym autem rozlicza się według kilometrówki po uprzedniej zgodzie przełożonego w systemie ERP."},
		{ID: "SEC-1", Zrodlo: "bezpieczenstwo.md", Tresc: "Każdy laptop służbowy musi mieć włączone szyfrowanie dysku (FileVault lub BitLocker) oraz automatyczną blokadę ekranu po 5 minutach bezczynności."},
		{ID: "SEC-2", Zrodlo: "bezpieczenstwo.md", Tresc: "Dostęp do baz produkcyjnych wymaga klucza sprzętowego FIDO2 i aktywnego tunelu VPN. Udostępnianie haseł na czacie jest zabronione."},
		{ID: "SLA-1", Zrodlo: "sla.md", Tresc: "Incydent o kodzie ERR-4092 oznacza wyczerpanie puli połączeń do bazy PostgreSQL. Wymaga natychmiastowego restartu puli PgBouncer i eskalacji L2."},
		{ID: "SLA-2", Zrodlo: "sla.md", Tresc: "Incydent o kodzie ERR-4098 oznacza przeterminowany certyfikat TLS bramy API. Odnowienie wykonuje skrypt renew-cert w ciągu 15 minut."},
	}

	zapytania := []struct {
		tekst      string
		oczekiwany string
		typ        string
	}{
		{"Co oznacza błąd ERR-4092 i co trzeba zrobić?", "SLA-1", "Dokładny kod (mocny BM25)"},
		{"Ile pieniędzy przysługuje za dobę wyżywienia w delegacji w Polsce?", "DELEG-1", "Synonim: dieta/wyżywienie (mocne wektory)"},
		{"Po jakim czasie bez pracy komputer ma się sam zablokować?", "SEC-1", "Parafraza bez słów kluczowych"},
		{"Kiedy najpóźniej zgłosić dzień wolny na żądanie?", "URLOP-2", "Hybryda słów i sensu"},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	klient := &http.Client{Timeout: 30 * time.Second}

	teksty := make([]string, len(fragmenty))
	for i, f := range fragmenty {
		teksty[i] = f.Tresc
	}
	wektoryDok, err := PobierzEmbeddingi(ctx, klient, *embURL, "qwen3-emb", teksty)
	if err != nil {
		fmt.Fprintf(os.Stderr, "błąd pobierania embeddingów dokumentów z %s: %v\n", *embURL, err)
		os.Exit(1)
	}
	for i := range fragmenty {
		fragmenty[i].Wektor = wektoryDok[i]
	}

	fmt.Printf("Zaindeksowano %d fragmentów (wymiar embeddingu: %d).\n\n", len(fragmenty), len(fragmenty[0].Wektor))
	fmt.Printf("%-44s | %-6s | %-8s | %-6s\n", "Zapytanie (typ)", "BM25", "Wektory", "Hybryda")

	mrrBM25, mrrWek, mrrHyb := 0.0, 0.0, 0.0
	for _, z := range zapytania {
		// Qwen3-Embedding wspiera instrukcję dla zapytania poprawiającą precyzję wyszukiwania.
		qWek, err := PobierzEmbeddingi(ctx, klient, *embURL, "qwen3-emb", []string{"Instruct: Znajdź dokument odpowiadający na pytanie.\nQuery: " + z.tekst})
		if err != nil {
			fmt.Fprintf(os.Stderr, "błąd embeddingu zapytania: %v\n", err)
			os.Exit(1)
		}
		rBM25 := SzukajBM25(z.tekst, fragmenty)
		rWek := SzukajWektorowo(qWek[0], fragmenty)
		rHyb := PolaczRRF(rBM25, rWek, 60)

		pB := pozycjaID(rBM25, z.oczekiwany)
		pW := pozycjaID(rWek, z.oczekiwany)
		pH := pozycjaID(rHyb, z.oczekiwany)

		mrrBM25 += 1.0 / float64(pB)
		mrrWek += 1.0 / float64(pW)
		mrrHyb += 1.0 / float64(pH)

		fmt.Printf("%-44s | #%d     | #%d       | #%d\n", z.typ, pB, pW, pH)
	}
	n := float64(len(zapytania))
	fmt.Printf("\nMRR (Mean Reciprocal Rank, max 1.00): BM25=%.2f | Wektory=%.2f | Hybryda RRF=%.2f\n",
		mrrBM25/n, mrrWek/n, mrrHyb/n)
}
