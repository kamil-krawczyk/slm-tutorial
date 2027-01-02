---
id: "01"
title: "Embeddingi po polsku, chunking, wyszukiwanie hybrydowe (BM25 + wektory) i bazy wektorowe"
difficulty: "intermediate"
section: "06-lokalny-rag"
prerequisites:
  - "05-workflow-i-context-engineering/02-context-engineering.md"
---

# 1. Embeddingi po polsku, chunking, wyszukiwanie hybrydowe (BM25 + wektory) i bazy wektorowe

## Informacje o module

- **Poziom trudności:** intermediate
- **Wymagania wstępne:** [Moduł 5, Lekcja 2: Context Engineering](../05-workflow-i-context-engineering/02-context-engineering.md) oraz pobrany model embeddingowy `Qwen/Qwen3-Embedding-0.6B-GGUF:Q8_0` (`609 MiB`, Apache 2.0).
- **Profile sprzętowe:** oba (NEO 8 GB / PRO 48 GB).
- **Cele nauki:**
  1. Zrozumieć, dlaczego **RAG (*Retrieval-Augmented Generation*) + SLM** jest największą komercyjną przewagą małych modeli nad modelami chmurowymi.
  2. Dobrać lokalny model embeddingowy dobrze rozumiejący język polski (**`Qwen3-Embedding-0.6B`** lub **`bge-m3`**) i podzielić dokumenty na fragmenty (*chunking* z zakładką *overlap*).
  3. Zaimplementować w Go i zmierzyć porównanie: czysty **BM25** kontra czyste **wektory** kontra **wyszukiwanie hybrydowe RRF (*Reciprocal Rank Fusion*)**.
  4. Dobrać lekką, osadzaną bazę wektorową do architektury produktu (**`sqlite-vec` + SQLite FTS5**, **DuckDB VSS**, **Qdrant lokalnie**).

---

## Problem: mały model 4B nie zna regulaminu twojej firmy (i myli kwantyzację z pikselami)

W poprzednim module zobaczyliśmy coś bardzo charakterystycznego dla małych modeli: `Qwen3-4B` świetnie sformatował JSON i wywołał narzędzia MCP, ale gdy w turze 2 zapytaliśmy go z marszu o definicję kwantyzacji `Q4_K_M`, pomylił wagi sieci z pikselami obrazu! A co dopiero, gdy zapytasz go o **wewnętrzny regulamin urlopów, stawki diet krajowych albo procedurę naprawy błędu `ERR-4092` w twojej firmie** — tych dokumentów nigdy nie było w jego zbiorze treningowym.

Najgorszy możliwy odruch to próba „douczenia” modelu faktów firmy przez fine-tuning. Fakty firmowe zmieniają się co kwartał (nowy cennik, nowa umowa, poprawka w regulaminie), a wagi modelu są statyczne i słabo nadają się na bazę danych. Rozwiązaniem jest **RAG (*Retrieval-Augmented Generation*)** — i w połączeniu z lokalnym SLM daje ono efekt, dla którego firmy płacą realne pieniądze.

## 1. Dlaczego RAG + SLM to kluczowa przewaga komercyjna lokalnego AI?

Wielki model frontier wygrywa z małym SLM przede wszystkim **rozległością wiedzy encyklopedycznej zapamiętanej w wagach**. Kiedy jednak dostarczysz 4-miliardowemu modelowi **dwa krótkie, idealnie trafione akapity z dokumentu firmy** i poprosisz: *„Odpowiedz wyłącznie na podstawie tego tekstu i zacytuj źródło”*, zadanie zmienia się z „pamiętania całego internetu” w **rozumienie czytanego tekstu i syntezę**.

A w czytaniu i syntezie podanego akapitu `Qwen3-4B` lub `Bielik-4.5B` działający w 100% offline na 8-gigabajtowym laptopie osiąga jakość bardzo bliską wielkim modelom chmurowym — przy **zerowych kosztach API**, pełnym zatrzymaniu dokumentów w sieci firmy (co ułatwia spełnienie technicznych wymagań ochrony danych; formalna ocena zgodności z RODO zawsze należy do prawnika) oraz natychmiastowej aktualizacji wiedzy (wystarczy podmienić plik `.md`/`.pdf` w indeksie, bez żadnego retrenowania wag!).

## 2. Lokalne modele embeddingowe dla języka polskiego i chunking

Pierwszym elementem pipeline’u RAG jest zamiana tekstu dokumentów i pytań użytkownika na gęste wektory liczb — **embeddingi** (np. wektor `1 024` liczb zmiennoprzecinkowych). Dwa teksty o podobnym znaczeniu (np. *„wyżywienie w delegacji”* oraz *„dieta krajowa podczas wyjazdu służbowego”*) lądują blisko siebie w przestrzeni wektorowej, nawet jeśli **nie dzielą ani jednego wspólnego słowa**!

> **Uwaga dla początkujących — dwa różne znaczenia słowa „embedding”:** w [Module 1, Lekcja 2](../01-fundamenty-teoretyczne/02-transformer-tokeny-kv-cache.md) poznaliśmy *token embedding* (wewnętrzną tablicę wektorów pojedynczych tokenów na wejściu modelu czatowego). W RAG używamy słowa **embedding** w drugim znaczeniu: jako **embedding dokumentu / fragmentu (*sentence/document embedding*)**, wyliczany przez **osobny, wyspecjalizowany model embeddingowy** (np. `Qwen3-Embedding-0.6B` lub `bge-m3`), który ściska cały akapit do jednego wektora służącego wyłącznie do mierzenia podobieństwa znaczeniowego w wyszukiwarce.

Nie każdy popularny model embeddingowy radzi sobie dobrze po polsku (wiele klasyków w rodzaju `all-MiniLM-L6-v2` trenowano niemal wyłącznie na angielskim). Oto trzy zweryfikowane, **Commercial-Safe** modele embeddingowe świetnie obsługujące język polski i mieszczące się nawet na profilu NEO (8 GB):

| Model (zweryfikowany 2026-12-28) | Licencja | Rozmiar GGUF | Wymiar | Uwagi praktyczne dla języka polskiego |
|---|---|---:|---:|---|
| **`Qwen/Qwen3-Embedding-0.6B-GGUF`** (`Q8_0`, SHA `370f27d7`) | **Apache 2.0** | **609 MiB** | `1 024` | Bardzo silny w wielojęzycznym wyszukiwaniu i polskim; natywnie w `llama-server --embeddings --pooling last`; wspiera instrukcję w zapytaniu (`Instruct: ... Query: ...`). |
| **`ggml-org/bge-m3-Q8_0-GGUF`** (baza `BAAI/bge-m3`, SHA `9eba04c5`) | **MIT** | **605 MiB** | `1 024` | Klasyk wielojęzyczny (100+ języków, długie dokumenty do 8 192 tok); sprawdzony standard produkcyjny w Europie. |
| **`sdadas/mmlw-retrieval-roberta-base`** | **Apache 2.0** | ~500 MiB (`safetensors`) | `768` | Specjalizowany polski model zespołu OPI/Sławomira Dadasa — bardzo szybki w mikroserwisach Python/ONNX na CPU. |

### Strategie dzielenia dokumentów (*Chunking*)

Dlaczego nie wrzucamy całego 40-stronicowego regulaminu jako jednego wektora? Bo pojedynczy wektor `1 024` liczb musi „uśrednić” 50 różnych tematów (urlopy, parking, delegacje, BHP) — przez co traci ostrość dla każdego z nich, a dodatkowo cały dokument nie zmieściłby się w ciasnym oknie `4k–8k`!

W praktyce sprawdzają się trzy zasady dobrego chunkingu:
1. **Szacunek dla struktury dokumentu:** najpierw dziel po nagłówkach Markdown (`#`, `##`) i akapitach (`\n\n`), a dopiero gdy akapit jest za długi (np. `> 500–800` znaków / `~150–250` tokenów), tnij go na mniejsze kawałki.
2. **Zakładka (*overlap*) ok. 15–20%:** powtarzaj ostatnie 1–2 zdania poprzedniego chunku na początku kolejnego, żeby warunek z końca akapitu (np. *„wyjątek dla faktur powyżej 50 000 PLN”*) nie został rozdarty na pół.
3. **Zachowanie metadanych źródła:** każdy chunk musi nieść ze sobą dokładny identyfikator (`urlopy.md#1`, nazwa sekcji, numer strony PDF), bo to z niego w Lekcji 2 zbudujemy weryfikowalne cytowania!

## 3. Wyszukiwanie hybrydowe (**BM25 + wektory RRF**) i osadzane bazy wektorowe

Wiele poradników uczy wyłącznie „czystego wyszukiwania wektorowego”. W produkcji to poważny błąd:
- **Wektory (wyszukiwanie semantyczne)** są znakomite w synonimach i parafrazach (*„po jakim czasie komputer się zablokuje”* → *„automatyczna blokada ekranu po 5 minutach bezczynności”*), ale potrafią mylić **dokładne identyfikatory, kody błędów (`ERR-4092` vs `ERR-4098`), numery SKU i nazwiska**!
- **BM25 (wyszukiwanie leksykalne / pełnotekstowe)** bezbłędnie znajduje dokładne kody `ERR-4092` i numery paragrafów, ale zawodzi przy parafrazach bez wspólnych słów (i przy bogatej polskiej odmianie przez przypadki bez lematyzacji!).

Rozwiązaniem jest **wyszukiwanie hybrydowe** łączące oba rankingi bez ręcznego zgadywania wag przez prosty, odporny na różnice skali wzór **RRF (*Reciprocal Rank Fusion*)**:

$$\text{RRF}(d) = \sum_{r \in \lbrace \text{BM25},\thinspace \text{wektory} \rbrace} \frac{1}{k + \text{pozycja}_r(d)}, \qquad k = 60$$

Zauważ elegancję RRF: BM25 zwraca liczby z przedziału `[0, 20+]`, a podobieństwo kosinusowe wektorów z `[-1, 1]`. Nie da się ich bezpośrednio dodać bez żmudnej kalibracji. RRF patrzy **wyłącznie na miejsca w obu rankingach** (`#1`, `#2`, `#3`...): dokument, który był wysoko w obu metodach, wygrywa pewnie; a dokument z zerowym wynikiem BM25 nie dostaje sztucznych punktów za samą obecność na końcu listy.

### Którą lokalną bazę wektorową wybrać w produkcie?

Do kilkuset lub kilku tysięcy fragmentów (np. dokumentacja jednego projektu lub lokalna baza notatek) prosty odczyt wektorów z pliku/SQLite i policzenie kosinusa w pamięci aplikacji trwa **poniżej 1 milisekundy**! Kiedy korpus rośnie do dziesiątek tysięcy dokumentów, sięgasz po lekką, osadzaną bazę:

| Baza lokalna | Licencja | Jak działa? | Kiedy ją wybrać? |
|---|---|---|---|
| **SQLite + `FTS5` (BM25) + `sqlite-vec`** | **MIT / Apache 2.0** | Jeden plik `.db` bez osobnego serwera; `FTS5` jest wbudowane w `sqlite3` (zweryfikowaliśmy `bm25()` w `sqlite 3.54.0`), a rozszerzenie `sqlite-vec` dodaje tabele wektorowe `vec0`. | Aplikacje desktopowe (Go/Flutter), narzędzia CLI, systemy offline-first — zero dodatkowych daemonów. |
| **DuckDB (+ rozszerzenie `vss` / `fts`)** | **MIT** | Osadzana analityczna baza kolumnowa z indeksem HNSW (`vss`) i pełnotekstowym `fts`. | Analityka dużych paczek dokumentów, połączenie SQL + RAG na plikach Parquet/CSV. |
| **Qdrant (lokalny serwer / kontener)** | **Apache 2.0** | Dedykowany serwer wektorowy w Ruście z natywnym filtrowaniem metadanych, wektorami rzadkimi (SPLADE/BM25) i gęstymi w jednym API. | Firmowe serwery on-premise B2B obsługujące miliony fragmentów i wielu użytkowników równolegle (Moduł 9). |

## 4. Kod w Go: chunker, BM25, embeddingi z `llama-server` i fuzja RRF

Poniższy program w czystym Go implementuje podział tekstu z zakładką (`PodzielNaChunki`), pełny ranking **Okapi BM25** (`SzukajBM25`), obliczanie podobieństwa kosinusowego na wektorach pobranych z `llama-server --embeddings`, fuzję **RRF** (`PolaczRRF`) oraz pomiar metryki **MRR (*Mean Reciprocal Rank*)** dla czterech kontrastowych polskich zapytań.

```go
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
```

## 5. Uruchomienie i rzeczywisty pomiar (`Qwen3-Embedding-0.6B-Q8_0`)

Uruchom serwer embeddingów w pierwszym terminalu (w `nix-shell` w katalogu `06-lokalny-rag/`; pierwsze uruchomienie pobierze `609 MiB` wag Apache 2.0):

```console
llama-server -hf Qwen/Qwen3-Embedding-0.6B-GGUF:Q8_0 --embeddings --pooling last --host 127.0.0.1 --port 8082
```

*(Zwróć uwagę na flagę `--pooling last`: rodzina `Qwen3-Embedding` wykorzystuje ostatni token sekwencji jako reprezentację zdania — pominięcie tej flagi może obniżyć jakość wektorów!)*

W drugim terminalu uruchom testy jednostkowe oraz benchmark z katalogu `06-lokalny-rag/code/01-indeks-hybrydowy/`:

```console
go test -v ./... && go run . -emb-url http://127.0.0.1:8082
```

Rzeczywiste wyjście na Apple M4 Pro:

```text
Zaindeksowano 8 fragmentów (wymiar embeddingu: 1024).

Zapytanie (typ)                              | BM25   | Wektory  | Hybryda
Dokładny kod (mocny BM25)                    | #2     | #1       | #1
Synonim: dieta/wyżywienie (mocne wektory)    | #1     | #1       | #1
Parafraza bez słów kluczowych                | #3     | #1       | #1
Hybryda słów i sensu                         | #1     | #1       | #1

MRR (Mean Reciprocal Rank, max 1.00): BM25=0.71 | Wektory=1.00 | Hybryda RRF=1.00
```

Spójrz na dwie rzeczy w tych wynikach:
1. Na parafrazie *„Po jakim czasie bez pracy komputer ma się sam zablokować?”* (gdzie nie padło ani słowo „laptop”, ani „ekran”, ani „bezczynności”) czysty BM25 spadł na **`#3` miejsce** (`MRR = 0,71`), podczas gdy lokalny 600-megabajtowy `Qwen3-Embedding-0.6B` i **Hybryda RRF** trafiły w **`#1` (`MRR = 1,00`)**!
2. Dlaczego mimo świetnego wyniku wektorów na 8 dokumentach w produkcji nadal używamy **Hybrydy RRF**? Gdy baza urośnie z `8` do `8 000` dokumentów z dziesiątkami podobnych kodów `ERR-4090..ERR-4099`, wektory potrafią pomylić `ERR-4092` z `ERR-4098` (oba opisy są niemal identyczne semantycznie!) — a dokładne dopasowanie tokenu `err-4092` w BM25 bezbłędnie wyciąga właściwy wiersz na sam szczyt.

## Ćwiczenia

1. **Test SQLite FTS5 (`bm25()`) z linii poleceń.** W `nix-shell` w katalogu `06-lokalny-rag/` uruchom w pamięci `sqlite3 :memory:` polecenie tworzące tabelę `CREATE VIRTUAL TABLE dok USING fts5(id, tresc);`, wstaw 3 polskie zdania (w tym jedno z kodem `ERR-4092`) i uruchom zapytanie `SELECT id, bm25(dok) FROM dok WHERE dok MATCH 'ERR-4092' ORDER BY bm25(dok);`. *(Wskazówka: w SQLite FTS5 funkcja `bm25()` zwraca wartości **ujemne** — im bardziej ujemna liczba, tym lepsze dopasowanie!)*
2. **Wpływ braku instrukcji w `Qwen3-Embedding`.** W `01-indeks-hybrydowy/main.go` usuń tymczasowo prefiks `"Instruct: Znajdź dokument odpowiadający na pytanie.\nQuery: "` z zapytania i wypisz surowe wartości `PodobienstwoKosinusowe` dla Top-1 i Top-2 w obu wersjach. O ile zmienia się margines rozdzielenia między trafionym a nietrafionym dokumentem?
3. **Dobór rozmiaru chunku i zakładki.** Masz 30-stronicowy regulamin świadczenia usług (ok. 60 000 znaków) i profil `neo` (8 GB, okno `4 096` tok). Zaproponuj parametry `(maksZnakow, zakladka)` dla `PodzielNaChunki` oraz liczbę zwracanych fragmentów `topK`, żeby cały kontekst RAG nie przekroczył `1 200` tokenów.

<details><summary>Rozwiązania referencyjne</summary>

1. **Weryfikacja FTS5:** `sqlite3 :memory: "CREATE VIRTUAL TABLE dok USING fts5(id, tresc); INSERT INTO dok VALUES ('SLA-1','Błąd ERR-4092 w bazie PostgreSQL'), ('SLA-2','Certyfikat ERR-4098 wygasł'); SELECT id, bm25(dok) FROM dok WHERE dok MATCH '\"ERR-4092\"' ORDER BY bm25(dok);"` — zwraca `SLA-1` (uwaga na ujęcie `ERR-4092` w cudzysłów w FTS5, bo myślnik `-` w składni zapytań FTS5 oznacza operator `NOT`!).
2. **Efekt prefiksu `Instruct:`:** dodanie instrukcji zadania w zapytaniu (model asymetryczny: dokumenty bez prefiksu, zapytania z `Instruct: ... Query: ...`) poszerza odstęp kosinusowy między właściwym dokumentem a dokumentami tła — w dużych indeksach poprawia to Recall@5 o kilka punktów procentowych bez żadnego kosztu RAM.
3. **Budżet chunków dla NEO (`<= 1 200` tok):** przy `~3,2` znaku na polski token `1 200` tokenów to ok. `3 800` znaków łącznie. Dla `topK = 4` daje to `maksZnakow = 800` znaków (~`250` tokenów na chunk, `4 × 250 = 1 000` tok + narzut nagłówków) z zakładką `zakladka = 120` znaków (~15%).

</details>

## Ściągawka

| Składnik wyszukiwania | Rozwiązanie Commercial-Safe | Uwaga praktyczna |
|---|---|---|
| Embeddingi PL (NEO i PRO) | `Qwen3-Embedding-0.6B-Q8_0` (`609 MiB`, Apache 2.0) lub `bge-m3` (`605 MiB`, MIT) | W `llama-server` używaj `--embeddings --pooling last` dla Qwen3 |
| Wyszukiwanie dokładne | BM25 (w kodzie aplikacji lub SQLite `FTS5`) | W FTS5 otaczaj kody z myślnikiem cudzysłowem (`"ERR-4092"`) |
| Fuzja wyników | **RRF** — $1 / (60 + \text{poz})$ | Nie wymaga kalibracji skali między BM25 a kosinusem |
| Baza lokalna | **SQLite (`FTS5` + `sqlite-vec`)** / DuckDB / Qdrant | Na desktop/CLI jeden plik `.db` bez osobnego daemona |

## Podsumowanie

1. **RAG + SLM** zamienia słabość małych modeli (brak pamięci encyklopedycznej) w ich największą siłę (tanią, prywatną, błyskawiczną syntezę dostarczonych fragmentów).
2. Lokalny model **`Qwen3-Embedding-0.6B-Q8_0`** (`609 MiB`, Apache 2.0, `1 024` wymiary) w połączeniu z **BM25 + RRF** podniósł na naszym polskim zestawie testowym MRR z `0,71` (sam BM25) do **`1,00`**.
3. Dobry chunking szanuje akapity, stosuje `15–20%` zakładki (*overlap*) i zawsze przechowuje dokładny identyfikator źródła.
4. W **Lekcji 2** dołożymy do tego lokalny **reranker (`bge-reranker-v2-m3`)** i zbudujemy pełny system Q&A na polskich plikach Markdown z **obowiązkowym cytowaniem** i twardą bramką anty-halucynacyjną „Nie wiem”.

<!-- nawigacja -->

---

**Poprzednia lekcja:** [Moduł 5, Lekcja 2: Context Engineering](../05-workflow-i-context-engineering/02-context-engineering.md) · **Następna lekcja:** [2. Lokalny reranker, walka z halucynacjami i kompletny system Q&A w Go](02-reranker-cytowanie-i-system-qa.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
