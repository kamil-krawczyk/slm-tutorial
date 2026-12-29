// plik: 02-tokeny-i-kv/main.go
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

// Architektura opisuje parametry Transformera odczytane z metadanych GGUF.
type Architektura struct {
	Nazwa        string
	Warstwy      int
	GlowiceQ     int
	GlowiceKV    int
	WymiarGlowicy int
	Slownik      int
}

var znaneArchitektury = []Architektura{
	{
		Nazwa:         "Bielik-1.5B-v3.0",
		Warstwy:       32,
		GlowiceQ:      12,
		GlowiceKV:     2,
		WymiarGlowicy: 128,
		Slownik:       32_000,
	},
	{
		Nazwa:         "Qwen3-4B",
		Warstwy:       36,
		GlowiceQ:      32,
		GlowiceKV:     8,
		WymiarGlowicy: 128,
		Slownik:       151_936,
	},
	{
		Nazwa:         "Qwen3-14B",
		Warstwy:       40,
		GlowiceQ:      40,
		GlowiceKV:     8,
		WymiarGlowicy: 128,
		Slownik:       151_936,
	},
}

// ObliczKVCacheBajty liczy rozmiar bufora KV Cache w bajtach dla jednego slotu.
// Wzór: 2 (K i V) * warstwy * glowiceKV * wymiarGlowicy * bajtyNaElement * kontekst.
func ObliczKVCacheBajty(a Architektura, kontekst, bajtyNaElement int) (int64, error) {
	if kontekst <= 0 || bajtyNaElement <= 0 || a.Warstwy <= 0 || a.GlowiceKV <= 0 || a.WymiarGlowicy <= 0 {
		return 0, fmt.Errorf("wszystkie parametry KV Cache muszą być dodatnie")
	}
	naToken := int64(2) * int64(a.Warstwy) * int64(a.GlowiceKV) * int64(a.WymiarGlowicy) * int64(bajtyNaElement)
	return naToken * int64(kontekst), nil
}

// WspolczynnikGQA zwraca, ile razy GQA zmniejsza KV Cache względem klasycznego MHA.
func WspolczynnikGQA(a Architektura) float64 {
	if a.GlowiceKV <= 0 {
		return 0
	}
	return float64(a.GlowiceQ) / float64(a.GlowiceKV)
}

// Token reprezentuje pojedynczy element zwrócony przez endpoint /tokenize.
// Pole Piece w llama-server bywa napisem UTF-8 albo tablicą surowych bajtów,
// gdy token BPE przecina wielobajtowy znak w połowie.
type Token struct {
	ID    int
	Piece string
}

func (t *Token) UnmarshalJSON(dane []byte) error {
	var surowy struct {
		ID    int             `json:"id"`
		Piece json.RawMessage `json:"piece"`
	}
	if err := json.Unmarshal(dane, &surowy); err != nil {
		return err
	}
	t.ID = surowy.ID
	var napis string
	if err := json.Unmarshal(surowy.Piece, &napis); err == nil {
		t.Piece = napis
		return nil
	}
	var bajty []byte
	if err := json.Unmarshal(surowy.Piece, &bajty); err == nil {
		t.Piece = fmt.Sprintf("<bajty:% X>", bajty)
		return nil
	}
	return fmt.Errorf("nieobsługiwany format pola piece: %s", string(surowy.Piece))
}

type odpowiedzTokenize struct {
	Tokens []Token `json:"tokens"`
}

// Tokenizuj wysyła tekst do lokalnego llama-server (/tokenize) z opcją with_pieces.
func Tokenizuj(ctx context.Context, klient *http.Client, url, tekst string) ([]Token, error) {
	cialo, err := json.Marshal(map[string]any{
		"content":     tekst,
		"with_pieces": true,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/tokenize", bytes.NewReader(cialo))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := klient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("połączenie z %s/tokenize nie powiodło się: %w", url, err)
	}
	defer resp.Body.Close()

	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("serwer zwrócił status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}
	var odp odpowiedzTokenize
	if err := json.Unmarshal(dane, &odp); err != nil {
		return nil, fmt.Errorf("błąd dekodowania odpowiedzi /tokenize: %w", err)
	}
	return odp.Tokens, nil
}

type paraTekstow struct {
	Nazwa string
	EN    string
	PL    string
}

var korpusPorownawczy = []paraTekstow{
	{
		Nazwa: "Wsparcie (krótkie)",
		EN:    "Please send a corrected invoice for 1450 PLN, it is not urgent.",
		PL:    "Proszę o wysłanie skorygowanej faktury na 1450 zł, sprawa nie jest pilna.",
	},
	{
		Nazwa: "Awaria (techniczne)",
		EN:    "The payment gateway has been returning HTTP 502 errors since nine in the morning.",
		PL:    "Bramka płatności zwraca błędy HTTP 502 od godziny dziewiątej rano.",
	},
	{
		Nazwa: "Klauzula biznesowa",
		EN:    "The contractor agrees to preserve confidentiality of all client financial records processed locally.",
		PL:    "Wykonawca zobowiązuje się do zachowania poufności wszystkich dokumentów finansowych klienta przetwarzanych lokalnie.",
	},
	{
		Nazwa: "Komentarz i kod Go",
		EN:    "// Parse invoice amount and reject negative values before saving.",
		PL:    "// Sparsuj kwotę faktury i odrzuć wartości ujemne przed zapisaniem.",
	},
	{
		Nazwa: "Znaki diakrytyczne",
		EN:    "The quick brown fox jumps over the lazy dog.",
		PL:    "Zażółć gęślą jaźń — chrząszcz brzmi w trzcinie.",
	},
}

func wypiszTabeleKV(sloty int) error {
	okna := []int{2048, 8192, 32768}
	fmt.Printf("Kalkulator KV Cache (FP16 = 2 B/element, liczba slotów: %d)\n", sloty)
	fmt.Printf("%-18s %6s %9s %10s %10s %10s\n", "Model", "GQA", "KiB/tok", "ctx 2048", "ctx 8192", "ctx 32768")
	for _, a := range znaneArchitektury {
		naToken, err := ObliczKVCacheBajty(a, 1, 2)
		if err != nil {
			return err
		}
		var kolumny []string
		for _, ctx := range okna {
			bajty, err := ObliczKVCacheBajty(a, ctx, 2)
			if err != nil {
				return err
			}
			mib := float64(bajty*int64(sloty)) / (1024 * 1024)
			kolumny = append(kolumny, fmt.Sprintf("%7.1f MiB", mib))
		}
		fmt.Printf("%-18s %4.0f:1 %9.0f %10s %10s %10s\n",
			a.Nazwa, WspolczynnikGQA(a), float64(naToken)/1024.0,
			kolumny[0], kolumny[1], kolumny[2])
	}
	return nil
}

func wypiszTokeny(ctx context.Context, url, wlasnyTekst string) error {
	klient := &http.Client{Timeout: 15 * time.Second}

	if wlasnyTekst != "" {
		toks, err := Tokenizuj(ctx, klient, url, wlasnyTekst)
		if err != nil {
			return err
		}
		fmt.Printf("Tekst (%d znaków, %d tokenów):\n", utf8.RuneCountInString(wlasnyTekst), len(toks))
		for _, t := range toks {
			fmt.Printf("  [%6d] %q\n", t.ID, t.Piece)
		}
		return nil
	}

	fmt.Printf("Porównanie tokenizacji EN vs PL (serwer: %s)\n", url)
	fmt.Printf("%-22s %7s %7s %10s %10s\n", "Przykład", "EN tok", "PL tok", "Narzut PL", "Znak/tok PL")
	sumaEN, sumaPL := 0, 0
	for _, p := range korpusPorownawczy {
		tokEN, err := Tokenizuj(ctx, klient, url, p.EN)
		if err != nil {
			return err
		}
		tokPL, err := Tokenizuj(ctx, klient, url, p.PL)
		if err != nil {
			return err
		}
		sumaEN += len(tokEN)
		sumaPL += len(tokPL)
		narzut := (float64(len(tokPL))/float64(len(tokEN)) - 1.0) * 100.0
		znakiNaTok := float64(utf8.RuneCountInString(p.PL)) / float64(len(tokPL))
		fmt.Printf("%-22s %7d %7d %+9.1f%% %10.2f\n", p.Nazwa, len(tokEN), len(tokPL), narzut, znakiNaTok)
	}
	narzutRazem := (float64(sumaPL)/float64(sumaEN) - 1.0) * 100.0
	fmt.Printf("%-22s %7d %7d %+9.1f%%\n", "RAZEM", sumaEN, sumaPL, narzutRazem)
	return nil
}

func main() {
	tryb := flag.String("tryb", "tokeny", "tryb działania: tokeny | kv")
	tekst := flag.String("tekst", "", "opcjonalny własny tekst do rozbicia na tokeny (w trybie tokeny)")
	sloty := flag.Int("sloty", 1, "liczba równoległych slotów w kalkulatorze KV Cache")
	flag.Parse()

	url := strings.TrimSpace(os.Getenv("SLM_URL"))
	if url == "" {
		url = "http://127.0.0.1:8080"
	}

	var err error
	switch *tryb {
	case "kv":
		if *sloty < 1 {
			fmt.Fprintln(os.Stderr, "parametr -sloty musi wynosić co najmniej 1")
			os.Exit(1)
		}
		err = wypiszTabeleKV(*sloty)
	case "tokeny":
		err = wypiszTokeny(context.Background(), url, *tekst)
	default:
		err = fmt.Errorf("nieznany tryb %q (dozwolone: tokeny, kv)", *tryb)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "błąd: %v\n", err)
		os.Exit(1)
	}
}
