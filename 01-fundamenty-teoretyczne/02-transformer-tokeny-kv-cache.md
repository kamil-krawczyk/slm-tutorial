---
id: "02"
title: "Architektura Transformera w pigułce praktyka: tokeny, Attention, GQA i KV Cache"
difficulty: "beginner"
section: "01-fundamenty-teoretyczne"
prerequisites:
  - "01-fundamenty-teoretyczne/01-czym-jest-slm.md"
---

# 2. Architektura Transformera w pigułce praktyka: tokeny, Attention, GQA i KV Cache

## Informacje o module

- **Poziom trudności:** beginner
- **Wymagania wstępne:** [1. Czym jest SLM i kiedy „mały” wygrywa z „dużym”](01-czym-jest-slm.md) oraz podstawy Go. Znajomość algebry liniowej, rachunku macierzowego ani sieci neuronowych nie jest potrzebna.
- **Cele nauki:**
  1. Wyjaśnić krok po kroku działanie tokenizacji BPE i zmierzyć narzut języka polskiego w tokenizerze wielojęzycznym (`Qwen3`) w porównaniu z polskim tokenizerem (`Bielik v3`).
  2. Rozumieć rolę embeddingów, mechanizmu uwagi (*Attention*) i oszczędności pamięci wynikającej z *Grouped Query Attention* (GQA) na policzonym przykładzie liczbowym.
  3. Policzyć rozmiar bufora KV Cache ze wzoru dla dowolnego modelu i długości okna kontekstowego.
  4. Zmierzyć w `llama-server`, jak długość okna (`--ctx-size`), liczba slotów (`-np`) i kwantyzacja KV Cache (`-ctk q8_0 -ctv q8_0`) wpływają na faktyczne zużycie RAM.

---

Kiedy uruchamiasz lokalny model na laptopie z 8 GB RAM, bardzo szybko zderzasz się z dwoma pozornie zagadkowymi zjawiskami. Po pierwsze, ten sam model potrafi odpowiadać wyraźnie wolniej po polsku niż po angielsku i szybciej zapełnia limit długości rozmowy. Po drugie, plik modelu zajmujący na dysku 2,3 GiB po zwiększeniu limitu kontekstu do 32 768 tokenów potrafi nagle zająć w pamięci ponad 7 GiB — zanim jeszcze wyślesz pierwsze pytanie.

Żadne z tych zjawisk nie jest błędem programu. Oba wynikają wprost z tego, jak działa współczesny model językowy oparty na architekturze **Transformera** (ang. *Transformer*). Nie musisz wyprowadzać pochodnych ani pisać własnego silnika obliczeniowego, żeby podejmować trafne decyzje projektowe. Wystarczy zrozumieć cztery mechanizmy, przez które przechodzi każdy tekst: tokenizację, embeddingi, mechanizm uwagi z GQA oraz bufor KV Cache.

```mermaid
flowchart LR
    T["Tekst wejściowy<br/>(UTF-8)"] --> B["Tokenizacja (BPE)<br/>ciąg liczb ID"]
    B --> E["Embeddingi<br/>wektory liczb"]
    E --> A["Warstwy Transformera<br/>Attention (GQA) + KV Cache"]
    A --> L["Logity na wyjściu<br/>wybór kolejnego tokenu"]
```

Wszystkie polecenia wykonujesz w katalogu `slm-tutorial/01-fundamenty-teoretyczne/` wewnątrz `nix-shell`.

## 1. Tokenizacja (BPE): jak tekst staje się liczbami

Sieć neuronowa nie rozumie liter ani słów — umie wyłącznie mnożyć i dodawać liczby. Zanim tekst trafi do pierwszej warstwy modelu, osobny, deterministyczny program zwany **tokenizerem** (ang. *tokenizer*) tnie napis na kawałki zwane **tokenami** (ang. *tokens*) i zamienia każdy kawałek na jego numer w słowniku modelu.

Czemu nie zamienić po prostu każdego znaku na jedną liczbę? Słownik miałby wtedy tylko kilkaset pozycji, ale proste 100-wyrazowe zdanie zamieniłoby się w ciąg ponad 600 tokenów, a model musiałby uczyć się pisowni każdego słowa od zera i zużywałby wielokrotnie więcej pamięci kontekstu. Z kolei słownik zawierający wszystkie całe słowa świata musiałby mieć miliony wpisów (szczególnie w języku z odmianą przez przypadki, takim jak polski: *faktura, faktury, fakturze, fakturę, fakturą, fakturami*) i nadal załamywałby się na każdej literówce albo nowym identyfikatorze typu `FV/2026/104`.

Kompromisem stosowanym przez niemal wszystkie współczesne SLM jest algorytm **BPE** (ang. *Byte Pair Encoding*, kodowanie par bajtów), pracujący na **podwyrazach** (ang. *subwords*). Działa zaskakująco prosto. Podczas budowania słownika (przed właściwym treningiem modelu) tokenizer dostaje wielki zbiór tekstów, zaczyna od pojedynczych bajtów UTF-8 (256 bazowych symboli) i w pętli łączy najczęściej występującą parę sąsiednich symboli w jeden nowy token, dopóki słownik nie osiągnie ustalonego rozmiaru (np. 32 000 w Bieliku albo 151 936 w Qwen3).

Prześledź to na mikroskopijnym korpusie czterech słów: `kasa`, `kasy`, `kasą`, `kasa`:

1. **Stan początkowy (pojedyncze znaki):** `k a s a`, `k a s y`, `k a s ą`, `k a s a`. Najczęstsza para to `k` + `a` (występuje 4 razy) oraz `a` + `s` (4 razy).
2. **Łączenie 1 (`k` + `a` → `ka`):** dostajemy `ka s a`, `ka s y`, `ka s ą`, `ka s a`. Teraz najczęstszą parą jest `ka` + `s` (4 razy).
3. **Łączenie 2 (`ka` + `s` → `kas`):** dostajemy `kas a`, `kas y`, `kas ą`, `kas a`. Najczęstsza para to `kas` + `a` (2 razy).
4. **Łączenie 3 (`kas` + `a` → `kasa`):** częste słowo `kasa` staje się jednym tokenem, a rzadsze odmiany dzielą się czysto na rdzeń i końcówkę: `kas` + `y` oraz `kas` + `ą`.

Z faktu, że słownik BPE startuje od wszystkich 256 pojedynczych bajtów UTF-8, wynika bardzo praktyczna własność: tokenizer nigdy nie wyrzuca błędu „nieznany znak”. Jeśli w tekście pojawi się symbol, którego nie ma w słowniku (na przykład pauza typograficzna `—` zapisana w UTF-8 jako trzy bajty `E2 80 94`), BPE rozbija go na trzy surowe tokeny bajtowe. Za chwilę zobaczysz to na żywym przykładzie w kodzie.

## 2. Dlaczego język polski zużywa więcej tokenów (i jak wypada Bielik v3)

Skoro słownik BPE ma skończony rozmiar i powstaje przez łączenie najczęstszych par w danych treningowych, o jego kształcie decyduje **proporcja języków w korpusie treningowym**. Wielkie modele ogólne (takie jak `Qwen3`) trenuje się głównie na tekstach angielskich, chińskich i kodzie źródłowym, a język polski stanowi niewielki ułamek danych. Skutek jest natychmiastowy: typowe angielskie słowo biznesowe (`confidentiality`, `invoice`) mieści się w jednym tokenie, a polskie słowo ze znakami diakrytycznymi (`księgowość`, `zażółć`) zostaje pocięte na dwa, trzy lub cztery kawałki.

To ma dwa bezpośrednie koszty w produkcji:

- **Szybkość generowania:** model tworzy odpowiedź z określoną prędkością w tokenach na sekundę (np. 73 tok/s). Jeśli polska odpowiedź wymaga o 80% więcej tokenów niż angielska o tej samej treści, użytkownik czeka o 80% dłużej.
- **Pojemność okna kontekstowego:** limit okna kontekstowego (np. 4096 lub 8192) liczy się w **tokenach**, nie w słowach ani znakach. Więcej tokenów na stronę tekstu oznacza, że do pamięci mieści się mniej dokumentów.

Sprawdźmy to eksperymentalnie, porównując dwa modele na licencji **Apache 2.0**:
- `Qwen/Qwen3-4B-GGUF:Q4_K_M` (słownik **151 936** tokenów, wielojęzyczny — masz go już w cache z lekcji 1),
- `speakleash/Bielik-1.5B-v3.0-Instruct-GGUF:Q8_0` (słownik **32 000** tokenów, polski tokenizer **APT4** dopasowany specjalnie do języka polskiego).

### Pobranie modelu `Bielik-1.5B-v3.0-Instruct` (profil `neo`)

- **Rozmiar pobrania na dysk:** 1 620 MiB (~1,58 GiB), zapisane w `~/Library/Caches/llama.cpp`.
- **Zajętość RAM/GPU:** ok. 1,8–2,0 GiB przy `--ctx-size 2048` i `-np 1` (bezpiecznie na 8 GB RAM).
- **Licencja:** Apache 2.0.

```console
llama-server -hf speakleash/Bielik-1.5B-v3.0-Instruct-GGUF:Q8_0 --host 127.0.0.1 --port 8080 --ctx-size 2048 -np 1
```

### Program w Go: `/tokenize` i kalkulator KV Cache

Program `code/02-tokeny-i-kv/main.go` ma dwa tryby:
- `-tryb tokeny` wysyła pięć par równoważnych zdań angielskich i polskich na endpoint `POST /tokenize` działającego `llama-server` (z parametrem `"with_pieces": true`), liczy narzut polszczyzny w procentach, a z flagą `-tekst "..."` rozbija dowolny napis na pojedyncze tokeny i ich numery ID.
- `-tryb kv` działa bez uruchomionego serwera i liczy dokładny rozmiar bufora KV Cache ze wzoru z sekcji 4.

Podczas dekodowania odpowiedzi `/tokenize` pojawia się ciekawy szczegół techniczny, który łatwo przeoczyć bez uruchomienia kodu na prawdziwym tekście. Gdy tokenizer BPE rozbija wielobajtowy znak UTF-8 (jak pauza `—`) na osobne bajty, pojedynczy bajt nie jest poprawnym napisem UTF-8 — dlatego `llama-server` zwraca w polu `piece` tablicę liczb (np. `[226]`) zamiast napisu JSON. Własna metoda `UnmarshalJSON` obsługuje oba warianty bez błędu parsowania:

```go nocheck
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
```

<details><summary>Pełny plik: <code>02-tokeny-i-kv/main.go</code> (247 linii)</summary>

```go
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
```

</details>

<details><summary>Pełny plik testów: <code>02-tokeny-i-kv/main_test.go</code> (69 linii)</summary>

```go
// plik: 02-tokeny-i-kv/main_test.go
package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestObliczKVCacheBajty(t *testing.T) {
	const MiB = 1024 * 1024
	testy := []struct {
		indeks     int
		kontekst   int
		bajtyElem  int
		oczekMiB   int64
		oczekGQA   float64
	}{
		// Liczby zweryfikowane z logami llama-server (MTL0 KV buffer size) dla ctx=2048, FP16:
		{indeks: 0, kontekst: 2048, bajtyElem: 2, oczekMiB: 64, oczekGQA: 6},  // Bielik-1.5B-v3.0
		{indeks: 1, kontekst: 2048, bajtyElem: 2, oczekMiB: 288, oczekGQA: 4}, // Qwen3-4B
		{indeks: 2, kontekst: 2048, bajtyElem: 2, oczekMiB: 320, oczekGQA: 5}, // Qwen3-14B
		// Kwantyzacja KV Cache do 1 bajta (Q8_0) zmniejsza bufor dwukrotnie:
		{indeks: 1, kontekst: 8192, bajtyElem: 1, oczekMiB: 576, oczekGQA: 4},
	}

	for _, tc := range testy {
		a := znaneArchitektury[tc.indeks]
		bajty, err := ObliczKVCacheBajty(a, tc.kontekst, tc.bajtyElem)
		if err != nil {
			t.Fatalf("%s: nieoczekiwany błąd: %v", a.Nazwa, err)
		}
		if bajty != tc.oczekMiB*MiB {
			t.Errorf("%s (ctx=%d, B=%d): otrzymano %d B (%.2f MiB), oczekiwano %d MiB",
				a.Nazwa, tc.kontekst, tc.bajtyElem, bajty, float64(bajty)/MiB, tc.oczekMiB)
		}
		if gqa := WspolczynnikGQA(a); gqa != tc.oczekGQA {
			t.Errorf("%s: GQA = %.1f, oczekiwano %.1f", a.Nazwa, gqa, tc.oczekGQA)
		}
	}

	if _, err := ObliczKVCacheBajty(znaneArchitektury[0], 0, 2); err == nil {
		t.Errorf("oczekiwano błędu dla kontekstu 0")
	}
}

func TestTokenizuj(t *testing.T) {
	serwer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/tokenize" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(`{"tokens":[{"id":607,"piece":" Za"},{"id":27792,"piece":"żół"},{"id":229,"piece":[226,128]}]}`))
		if err != nil {
			t.Errorf("błąd zapisu odpowiedzi testowej: %v", err)
		}
	}))
	defer serwer.Close()

	toks, err := Tokenizuj(context.Background(), serwer.Client(), serwer.URL, "Zażół—")
	if err != nil {
		t.Fatalf("Tokenizuj zwróciło błąd: %v", err)
	}
	if len(toks) != 3 || toks[1].Piece != "żół" || toks[2].Piece != "<bajty:E2 80>" {
		t.Errorf("nieoczekiwane tokeny: %+v", toks)
	}
}
```

</details>

W drugim terminalu (katalog `slm-tutorial/01-fundamenty-teoretyczne/code/02-tokeny-i-kv`, wewnątrz `nix-shell`) uruchom testy, a potem program kolejno przeciwko serwerowi z `Qwen3-4B` i serwerowi z `Bielik-1.5B-v3.0`:

```console
cd code/02-tokeny-i-kv
go test -v ./...
go run . -tryb tokeny
go run . -tryb tokeny -tekst "Zażółć gęślą jaźń — faktura za księgowość."
```

Oto prawdziwe wyniki z obu modeli (`llama-cpp 1.1.1`):

| Przykład (EN vs PL) | `Qwen3-4B` (EN / PL) | Narzut PL w Qwen3 | `Bielik-1.5B-v3.0` (EN / PL) | Narzut PL w Bieliku |
|---|---:|---:|---:|---:|
| Wsparcie (krótkie) | 19 / 28 | +47,4% | 26 / 22 | −15,4% |
| Awaria (techniczne) | 18 / 28 | +55,6% | 30 / 18 | −40,0% |
| Klauzula biznesowa | 14 / 30 | **+114,3%** | 31 / 17 | **−45,2%** |
| Komentarz i kod Go | 11 / 23 | +109,1% | 21 / 16 | −23,8% |
| Znaki diakrytyczne | 10 / 25 | +150,0% | 17 / 18 | +5,9% |
| **RAZEM** | **72 / 134** | **+86,1%** | **125 / 91** | **−27,2%** |

Zestawienie jest uderzające. W wielojęzycznym `Qwen3-4B` polskie zdania z naszego korpusu wymagały łącznie **+86,1% więcej tokenów** niż ich angielskie odpowiedniki — a polska klauzula biznesowa aż **30 tokenów zamiast 14**. Tymczasem polski `Bielik-1.5B-v3.0`, mimo niemal pięciokrotnie mniejszego słownika (32 000 wobec 151 936 tokenów), zakodował tę samą klauzulę w zaledwie **17 tokenach** (średnio 6,82 znaku na token!), a cały polski korpus w **91 tokenach zamiast 134** (−32% względem Qwen3).

Spójrz jeszcze na dosłowny podział zdania `"Zażółć gęślą jaźń — faktura za księgowość."` w obu modelach:

```text
# Fragment wyjścia: Qwen3-4B (19 tokenów) vs Bielik-1.5B-v3.0 (17 tokenów)
# Qwen3-4B:       "Z" | "aż" | "ół" | "ć" | " g" | "ę" | "śl" | "ą" | " ja" | "ź" | "ń" | " —" | " fakt" | "ura" | " za" | " księ" | "gow" | "ość" | "."
# Bielik-1.5B:    " Za" | "żół" | "ć" | " gę" | "ślą" | " ja" | "źń" | " " | "<bajty:E2>" | "<bajty:80>" | "<bajty:94>" | " fak" | "tura" | " za" | " księg" | "owość" | "."
```

W `Bieliku` słowa `gęślą`, `jaźń` i `księgowość` rozpadają się na dwa zgrabne kawałki zamiast trzech–czterech, ale typograficzna pauza `—` nie znalazła się w słowniku 32 000 tokenów i rozpadła się na trzy surowe tokeny bajtowe (`E2`, `80`, `94`).

> **W produkcji:** jeśli budujesz system przetwarzający głównie polskie dokumenty (umowy, pisma, transkrypcje), wybór modelu z polskim tokenizerem (jak rodzina Bielik v3) daje realne przyspieszenie i oszczędność miejsca w oknie kontekstowym jeszcze przed jakąkolwiek optymalizacją kodu.

## 3. Embeddingi i mechanizm Attention (w tym GQA)

Numer tokenu — na przykład `66792` dla kawałka `" fakt"` — jest tylko etykietą. To, że `66792` leży obok `66793`, nie oznacza żadnego pokrewieństwa znaczeń. Dlatego pierwszym krokiem wewnątrz sieci jest zamiana każdego numeru na **embedding** (ang. *token embedding*), czyli wiersz z wyuczonej podczas treningu tablicy liczb zmiennoprzecinkowych. W `Bielik-1.5B` każdy token zamienia się w wektor 1 536 liczb, w `Qwen3-4B` w 2 560 liczb, a w `Qwen3-14B` w 5 120 liczb. W trakcie treningu model układa tę tablicę tak, że tokeny występujące w podobnych kontekstach (np. `"faktura"` i `"rachunek"`) dostają podobne wektory.

### Po co mechanizm uwagi (*Attention*)

Sam embedding nie zna jeszcze otoczenia. Słowo `"zamek"` ma ten sam początkowy wektor w zdaniu *"zepsuł się zamek w drzwiach"* i *"zwiedzaliśmy zamek na wzgórzu"*. Dopiero **mechanizm uwagi** (ang. *self-attention*) pozwala każdemu tokenowi spojrzeć na poprzedzające go tokeny i zaktualizować swoje znaczenie na podstawie kontekstu.

Wewnątrz każdej warstwy Transformera wektor każdego tokenu zostaje zamieniony przez trzy małe mnożenia macierzowe na trzy role (pomyśl o wyszukiwarce):

- **Zapytanie `Q`** (ang. *Query*): *„czego teraz szukam w poprzednich tokenach?”*
- **Klucz `K`** (ang. *Key*): *„jaką informację oferuję, gdy ktoś mnie szuka?”*
- **Wartość `V`** (ang. *Value*): *„co konkretnie przekażę, jeśli zwrócisz na mnie uwagę?”*

Policzmy to na miniaturowym przykładzie dwuwymiarowych wektorów dla trzeciego tokenu `"zamek"`, który patrzy wstecz na dwa wcześniejsze tokeny: `"stare"` oraz `"drzwi"`. Załóżmy, że po rzutowaniu mamy:

- aktualny token `"zamek"`: zapytanie `Q = [1, 0]` (szuka cech związanych z przedmiotami domowymi),
- wcześniejszy token `"stare"`: klucz `K₁ = [0, 1]`, wartość `V₁ = [10, 0]`,
- wcześniejszy token `"drzwi"`: klucz `K₂ = [2, 0]`, wartość `V₂ = [0, 10]`.

Krok 1 — mierzymy dopasowanie `Q` do każdego klucza przez iloczyn skalarny (mnożymy odpowiednie współrzędne i sumujemy):
- dopasowanie do `"stare"`: `Q · K₁ = 1×0 + 0×1 = 0`,
- dopasowanie do `"drzwi"`: `Q · K₂ = 1×2 + 0×0 = 2`.

Krok 2 — zamieniamy surowe wyniki (`0` i `2`) na wagi sumujące się do 1 (funkcją *softmax*, którą dokładnie policzysz w kolejnej lekcji; dla `0` i `2` daje to w przybliżeniu `0,12` oraz `0,88`):
- waga uwagi dla `"stare"`: **12%**,
- waga uwagi dla `"drzwi"`: **88%**.

Krok 3 — wynik dla tokenu `"zamek"` to ważona suma wartości `V`:
`0,12 × [10, 0] + 0,88 × [0, 10] = [1,2, 8,8]`.

Nowa reprezentacja słowa `"zamek"` przejęła 88% informacji od słowa `"drzwi"`, więc w kolejnej warstwie model wie już, że chodzi o zamek w drzwiach, a nie o budowlę. Prawdziwa warstwa robi to równolegle w wielu niezależnych „kanałach” zwanych **głowicami** (ang. *attention heads*) — jedna głowica śledzi powiązania gramatyczne, inna odniesienia zaimków, a kolejna strukturę nawiasów JSON.

### GQA (*Grouped Query Attention*): dlaczego nie każda głowica potrzebuje własnych K i V

W klasycznym Transformerze (**MHA**, ang. *Multi-Head Attention*) każda głowica zapytania `Q` miała własną parę głowic `K` i `V`. Dla modelu takiego jak `Qwen3-4B`, który ma 32 głowice `Q`, oznaczałoby to przechowywanie w pamięci 32 osobnych par kluczy i wartości dla każdego tokenu w każdej z 36 warstw.

Nowoczesne SLM stosują **GQA** (ang. *Grouped Query Attention*, grupowa uwaga zapytań): głowice `Q` dzieli się na grupy i cała grupa współdzieli jedną parę głowic `K` i `V`. Jakość pozostaje niemal identyczna, a rozmiar pamięci na klucze i wartości spada dokładnie tyle razy, ile głowic przypada na jedną grupę. Sprawdź prawdziwe parametry odczytane wprost z plików GGUF naszych trzech modeli:

| Model | Warstwy (`n_layer`) | Głowice `Q` (`n_head`) | Głowice `KV` (`n_head_kv`) | Wymiar głowicy | Stosunek GQA | Oszczędność KV względem MHA |
|---|---:|---:|---:|---:|---:|---:|
| `Bielik-1.5B-v3.0` | 32 | 12 | 2 | 128 | **6:1** | 6× mniej pamięci KV |
| `Qwen3-4B` | 36 | 32 | 8 | 128 | **4:1** | 4× mniej pamięci KV |
| `Qwen3-14B` | 40 | 40 | 8 | 128 | **5:1** | 5× mniej pamięci KV |

Bez GQA model `Qwen3-4B` potrzebowałby **cztery razy więcej** pamięci na kontekst — a `Bielik-1.5B` aż **sześć razy więcej**.

## 4. Okno kontekstowe i KV Cache: wzór, pomiar i alokacja z góry

Model generuje odpowiedź po jednym tokenie naraz. Przy tworzeniu tokenu nr 1000 musi obliczyć uwagę względem wszystkich 999 poprzednich tokenów, czyli potrzebuje ich kluczy `K` i wartości `V` w każdej warstwie. Gdyby silnik przeliczał `K` i `V` wszystkich poprzednich tokenów od nowa przy każdym kroku, koszt generowania rósłby kwadratowo z długością tekstu.

Zamiast tego silnik zapamiętuje raz policzone wektory `K` i `V` każdego tokenu w osobnym buforze pamięci — to właśnie **KV Cache**. Maksymalna liczba tokenów (prompt + odpowiedź), którą model może jednocześnie utrzymać w tym buforze, to **okno kontekstowe** (ang. *context window*).

### Dokładny wzór policzony na `Qwen3-4B`

Rozmiar KV Cache dla jednego równoległego zapytania (**slotu KV**, ang. *KV slot*) da się wyliczyć co do bajta ze wzoru:

$$\text{KV Cache} = 2 \times \text{warstwy} \times \text{głowice KV} \times \text{wymiar głowicy} \times \text{bajty na element} \times \text{kontekst}$$

Pierwsza dwójka bierze się stąd, że przechowujemy dwa osobne tensory: klucze `K` oraz wartości `V`. Domyślnie `llama.cpp` zapisuje KV Cache w 16-bitowym formacie zmiennoprzecinkowym FP16, czyli `2 bajty` na element. Podstawmy prawdziwe liczby dla `Qwen3-4B` (36 warstw, 8 głowic KV, wymiar głowicy 128):

- **Jeden token:** $2 \times 36 \times 8 \times 128 \times 2\text{ B} = 147\thinspace 456\text{ B} = \mathbf{144\text{ KiB}}$
- **Okno 2 048 tokenów:** $2048 \times 144\text{ KiB} = 294\thinspace 912\text{ KiB} = \mathbf{288\text{ MiB}}$
- **Okno 8 192 tokeny:** $8192 \times 144\text{ KiB} = \mathbf{1\thinspace 152\text{ MiB}}$ (1,125 GiB)
- **Okno 32 768 tokenów:** $32768 \times 144\text{ KiB} = \mathbf{4\thinspace 608\text{ MiB}}$ (4,50 GiB)

Uruchom kalkulator w katalogu `code/02-tokeny-i-kv/` najpierw dla jednego slotu, a potem dla czterech (tyle `llama-server` tworzy domyślnie, jeśli nie podasz flagi `-np 1`):

```console
cd code/02-tokeny-i-kv
go run . -tryb kv
go run . -tryb kv -sloty 4
```

```text
# Przykładowe wyjście (go run . -tryb kv oraz -sloty 4)
Kalkulator KV Cache (FP16 = 2 B/element, liczba slotów: 1)
Model                 GQA   KiB/tok   ctx 2048   ctx 8192  ctx 32768
Bielik-1.5B-v3.0      6:1        32    64.0 MiB   256.0 MiB  1024.0 MiB
Qwen3-4B              4:1       144   288.0 MiB  1152.0 MiB  4608.0 MiB
Qwen3-14B             5:1       160   320.0 MiB  1280.0 MiB  5120.0 MiB

Kalkulator KV Cache (FP16 = 2 B/element, liczba slotów: 4)
Model                 GQA   KiB/tok   ctx 2048   ctx 8192  ctx 32768
Bielik-1.5B-v3.0      6:1        32   256.0 MiB  1024.0 MiB  4096.0 MiB
Qwen3-4B              4:1       144  1152.0 MiB  4608.0 MiB 18432.0 MiB
Qwen3-14B             5:1       160  1280.0 MiB  5120.0 MiB 20480.0 MiB
```

Zwróć uwagę na kolumnę `ctx 32768` przy 4 slotach: sam bufor KV Cache dla „małego” 4-miliardowego modelu osiągnąłby **18 GiB**!

### Weryfikacja w `llama-server`: czy pamięć rośnie w trakcie rozmowy, czy jest rezerwowana z góry?

Często powtarza się skrót myślowy, że „zużycie RAM rośnie w trakcie rozmowy w miarę przybywania tokenów”. To zależy od silnika. Sprawdziliśmy empirycznie w `llama-server` (`llama-cpp 1.1.1`, `Qwen3-4B-Q4_K_M`, `-np 1`), ile pamięci zajmuje proces (RSS) **przed pierwszym zapytaniem** oraz **po wysłaniu promptu na 1 821 tokenów**, porównując też kwantyzację samego KV Cache do 8 bitów (`-ctk q8_0 -ctv q8_0`):

| Flagi `llama-server` (`Qwen3-4B-Q4_K_M`, `-np 1`) | Wzór (teoria) | `MTL0 KV buffer size` z logu | RSS przed promptem | RSS po prompcie (1 821 tok) |
|---|---:|---:|---:|---:|
| `--ctx-size 2048` (FP16) | 288,0 MiB | **288,00 MiB** | 2 826 MiB | 2 844 MiB (+18 MiB) |
| `--ctx-size 8192` (FP16) | 1 152,0 MiB | **1 152,00 MiB** | 3 688 MiB | 3 706 MiB (+18 MiB) |
| `--ctx-size 32768` (FP16) | 4 608,0 MiB | **4 608,00 MiB** | 7 147 MiB | 7 164 MiB (+17 MiB) |
| `--ctx-size 8192 -ctk q8_0 -ctv q8_0` | 576,0 MiB *(czyste 1 B)* | **612,00 MiB** | 3 157 MiB | 3 175 MiB (+18 MiB) |

Z tych pomiarów wynikają trzy niezwykle ważne obserwacje:

1. **Wzór zgadza się co do megabajta.** Zmierzone przez `llama-server` rozmiary `288,00`, `1152,00` i `4608,00 MiB` są identyczne z wyliczeniem z naszego programu Go.
2. **W `llama.cpp` KV Cache jest rezerwowany z góry przy starcie serwera.** Wysłanie długiego promptu na 1 821 tokenów podniosło RSS zaledwie o 17–18 MiB, niezależnie od ustawionego `--ctx-size`. Za to samo podniesienie `--ctx-size` z `2048` na `32768` od razu przy starcie skoczyło z 2,76 GiB do **7,0 GiB RAM** — na komputerze z 8 GB RAM (profil `neo`) taki start natychmiast wywołałby dławienie pamięci. *(W innych silnikach, np. `mlx-lm`, bufor KV Cache rośnie dynamicznie porcjami w trakcie rozmowy — tam pamięć faktycznie rośnie z każdą kolejną turą czatu).*
3. **Kwantyzacja KV Cache (`-ctk q8_0 -ctv q8_0`) tnie bufor niemal o połowę.** Skąd dokładnie `612,00 MiB` zamiast `576,00 MiB`? Format `Q8_0` pakuje liczby w bloki po 32 elementy (32 bajty) i do każdego bloku dopisuje 2-bajtowy współczynnik skali FP16: $576 \times \frac{34}{32} = \mathbf{612,00\text{ MiB}}$. Dzięki dwóm flagom okno 8 192 tokenów na `Qwen3-4B` zamyka się w 3,1 GiB całkowitego RSS i bez problemu mieści się w profilu `neo`.

> **Pułapka:** na laptopie z 8 GB RAM nigdy nie zostawiaj `--ctx-size` na wartości maksymalnej modelu (`40960` w Qwen3) ani nie zostawiaj niepotrzebnych równoległych slotów. Jeśli z lokalnego serwera korzysta jedna aplikacja, uruchamiaj `llama-server` z `-np 1`, dobierz realne `--ctx-size` (np. `4096` albo `8192`) i w razie potrzeby włącz `-ctk q8_0 -ctv q8_0`.

## Ćwiczenia

1. **Analiza własnego tekstu w obu tokenizerach.** Uruchom kolejno `llama-server` z `Qwen3-4B-Q4_K_M` i `Bielik-1.5B-v3.0-Instruct:Q8_0`, a w drugim terminalu wykonaj `go run . -tryb tokeny -tekst "Przeanalizuj załączoną fakturę korygującą za usługi informatyczne."`. Ile tokenów zwraca każdy z modeli i które polskie słowa zostały najmocniej pocięte?
2. **Budżet pamięci dla profilu `neo` (8 GB).** Na podstawie wzoru z sekcji 4 sprawdź (ręcznie i przez `go run . -tryb kv`), ile pamięci zajmie sam KV Cache dla `Qwen3-4B` przy oknie `16 384` tokenów w FP16 (1 slot) oraz czy taki serwer zmieści się w bezpiecznym budżecie 3–4,5 GiB na 8 GB RAM (pamiętaj o 2,33 GiB na same wagi modelu). Jakie dwie zmiany flag w `llama-server` sprowadzą zużycie pamięci z powrotem do bezpiecznego przedziału?
3. **Dodanie nowego modelu do kalkulatora w Go.** W `code/02-tokeny-i-kv/main.go` dodaj do `znaneArchitektury` hipotetyczny model o 28 warstwach, 16 głowicach `Q`, 4 głowicach `KV` i wymiarze głowicy `128`. Zanim uruchomisz `go run . -tryb kv`, policz na kartce: ile KiB zajmie 1 token w FP16, jaki będzie współczynnik GQA i ile MiB zajmie okno 4 096 tokenów dla 1 slotu — a potem zweryfikuj wynik programem i testem jednostkowym.

<details><summary>Rozwiązania referencyjne</summary>

1. **Oczekiwany wynik (zweryfikowany na `llama-cpp 1.1.1`):**
   - `Qwen3-4B` rozbija 66-znakowe zdanie na **24 tokeny** (np. `"Pr" | "ze" | "anal" | "iz" | "uj"`, `" za" | "łącz" | "on" | "ą"`, `" fakt" | "ur" | "ę"`, `" k" | "ory" | "gu" | "jącą"`, `" us" | "ł" | "ugi"`).
   - `Bielik-1.5B-v3.0` rozbija to samo zdanie na **15 tokenów** (o 37,5% mniej; całe słowa `" fakturę"` i `" usługi"` są pojedynczymi tokenami, a `" załączoną"` i `" korygującą"` dzielą się tylko na dwa kawałki).
   **Dlaczego:** polski tokenizer APT4 w Bieliku łączy częste polskie słowa i końcówki w pojedyncze tokeny, podczas gdy wielojęzyczny BPE w Qwen3 poświęca większość słownika językom o większym udziale w danych treningowych.
2. **Wyliczenie:**
   - Dla `Qwen3-4B`: 1 token w FP16 = `144 KiB`. Dla `16 384` tokenów: $16\thinspace 384 \times 144\text{ KiB} = 2\thinspace 359\thinspace 296\text{ KiB} = \mathbf{2\thinspace 304\text{ MiB}}$ (2,25 GiB).
   - Razem z wagami (`2,33 GiB`) i narzutem silnika (~`0,25 GiB`) proces przekroczy **4,8 GiB**, czyli wyjdzie poza bezpieczny budżet 3–4,5 GiB na 8 GB RAM (a przy domyślnych 4 slotach sam bufor zająłby 9 GiB!).
   - **Dwie konkretne zmiany flag:** (1) jawne `-np 1` (jeden slot zamiast czterech) oraz (2) zmniejszenie `--ctx-size` do `4096`–`8192` i/lub włączenie kwantyzacji KV Cache `-ctk q8_0 -ctv q8_0` (dla `8192` tokenów z `Q8_0` cały proces zajmuje zmierzone **3,1 GiB**).
3. **Wyliczenie ręczne:**
   - Współczynnik GQA: $16 / 4 = \mathbf{4{:}1}$.
   - Jeden token (FP16, 2 B): $2 \times 28 \times 4 \times 128 \times 2\text{ B} = 57\thinspace 344\text{ B} = \mathbf{56\text{ KiB/tok}}$.
   - Okno 4 096 tokenów (1 slot): $4096 \times 56\text{ KiB} = 229\thinspace 376\text{ KiB} = \mathbf{224\text{ MiB}}$.
   Wpis do `znaneArchitektury` i wywołanie `ObliczKVCacheBajty(a, 4096, 2)` w teście zwraca dokładnie `224 * 1024 * 1024 = 234 881 024` bajtów.

</details>

## Ściągawka

| Pojęcie / mechanizm | Co robi | Skutek praktyczny / liczby |
|---|---|---|
| **Tokenizacja BPE** | Zamienia tekst na podwyrazy i numery ID (z fallbackiem na bajty UTF-8) | `Qwen3` zużywa +86% tokenów po polsku vs EN; `Bielik v3` o 32% mniej tokenów PL niż `Qwen3` |
| **Embedding** | Zamienia numer tokenu na wektor liczb (`n_embd`: 1536–5120) | Punkt startowy znaczenia przed kontekstem |
| **Attention + GQA** | Łączy tokeny kontekstem; grupy głowic `Q` współdzielą głowice `K/V` | 4×–6× mniejszy KV Cache niż w klasycznym MHA |
| **KV Cache** | Zapamiętuje policzone `K` i `V` poprzednich tokenów | Wzór: $2 \times L \times H_{kv} \times d \times B \times \text{ctx}$ (`144 KiB/tok` dla `Qwen3-4B` FP16) |
| **Alokacja w `llama-server`** | Rezerwuje KV Cache z góry pod `--ctx-size` i `-np` | Zawsze ustawiaj `-np 1` dla jednego klienta; `-ctk q8_0 -ctv q8_0` tnie KV o ~47% |

## Podsumowanie

1. Tokenizer BPE tnie tekst na podwyrazy (i surowe bajty UTF-8 dla nieznanych znaków). W naszym korpusie wielojęzyczny `Qwen3-4B` potrzebował o 86,1% więcej tokenów po polsku niż po angielsku, a polski `Bielik-1.5B-v3.0` zakodował ten sam polski tekst w 91 tokenach zamiast 134.
2. Embedding nadaje tokenowi początkowy wektor liczb, a mechanizm Attention dopasowuje zapytania `Q` do kluczy `K` wcześniejszych tokenów i miesza ich wartości `V`, żeby uchwycić znaczenie w kontekście.
3. Nowoczesne SLM stosują *Grouped Query Attention* (GQA): dzieląc jedną głowicę K/V między 4–6 głowic Q, zmniejszają rozmiar KV Cache 4×–6× względem klasycznego MHA.
4. Rozmiar KV Cache rośnie liniowo z oknem kontekstowym i liczbą slotów (`288 MiB` @ 2048 → `4608 MiB` @ 32768 dla `Qwen3-4B` w FP16).
5. W `llama-server` bufor KV Cache jest rezerwowany z góry przy starcie pod całe `--ctx-size`. Na profilu `neo` (8 GB RAM) utrzymuj świadomy limit `--ctx-size`, używaj `-np 1` i w razie potrzeby włączaj `-ctk q8_0 -ctv q8_0`.

<!-- nawigacja -->

---

**Poprzednia lekcja:** [1. Czym jest SLM i kiedy „mały” wygrywa z „dużym”](01-czym-jest-slm.md) · **Następna lekcja:** [3. Proces generowania tekstu: logity, prawdopodobieństwa i sampling](03-sampling-generowanie-tekstu.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
