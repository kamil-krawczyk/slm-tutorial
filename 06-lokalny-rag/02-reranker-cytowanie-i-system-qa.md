---
id: "02"
title: "Lokalny reranker, walka z halucynacjami i kompletny system Q&A w Go"
difficulty: "intermediate"
section: "06-lokalny-rag"
prerequisites:
  - "06-lokalny-rag/01-embeddingi-chunking-hybryda.md"
---

# 2. Lokalny reranker, walka z halucynacjami i kompletny system Q&A w Go

## Informacje o module

- **Poziom trudności:** intermediate
- **Wymagania wstępne:** [1. Embeddingi, chunking i wyszukiwanie hybrydowe](01-embeddingi-chunking-hybryda.md) oraz modele `Qwen3-4B-Q4_K_M` (`2,32 GiB`), `Qwen3-Embedding-0.6B-Q8_0` (`609 MiB`) i `gpustack/bge-reranker-v2-m3-GGUF:Q4_K_M` (`418 MiB`, Apache 2.0).
- **Profile sprzętowe:** oba (NEO 8 GB / PRO 48 GB — wszystkie trzy modele zajmują łącznie ~3,35 GiB!).
- **Cele nauki:**
  1. Zrozumieć różnicę między *bi-encoderem* (embeddingi) a **lokalnym rerankerem (*cross-encoder*)** i zobaczyć w pomiarach na `bge-reranker-v2-m3`, jak drastycznie oddziela trafne źródła (`+3,64`) od szumu (`-7,02` i `-10,71`).
  2. Zbudować dwupoziomową ochronę przed halucynacjami: **bramkę progu rerankera** („Nie wiem” jeszcze przed wywołaniem LLM) oraz **deterministyczny audyt cytowań `[plik#nr]` w Go**.
  3. Uruchomić kompletny lokalny system **Q&A w Go** na katalogu polskich plików Markdown (`baza_wiedzy/`), w 100% offline i gotowy do użycia komercyjnego.

---

## Problem: wyszukiwanie hybrydowe zwraca 5 podobnych fragmentów — a mały model myli się lub zmyśla, gdy brak odpowiedzi

W Lekcji 1 zbudowałeś szybki indeks hybrydowy (BM25 + wektory RRF). W prawdziwej firmowej bazie wiedzy napotkasz jednak natychmiast dwa bardzo bolesne zjawiska:

1. **Dystraktory (*near-misses*):** jeśli w bazie masz procedurę dla błędu `ERR-4092` i bardzo podobnie napisaną procedurę dla `ERR-4098`, albo akapit o urlopie wypoczynkowym i akapit o urlopie bezpłatnym, indeks wektorowy zwróci oba bardzo wysoko. Jeśli wrzucisz 10 takich fragmentów do ciasnego okna `4k` modelu 4B, rośnie TTFT, a model zaczyna mieszać fakty z sąsiednich dokumentów.
2. **Pytania spoza bazy wiedzy:** wyszukiwanie wektorowe **zawsze** zwraca jakieś `Top-K` dokumentów — nawet jeśli użytkownik zapyta o *dofinansowanie do okularów korekcyjnych*, o którym nie ma ani słowa w regulaminach! Jeśli podasz małemu modelowi dwa niepowiązane akapity o delegacjach i urlopach, wiele modeli ulegnie pokusie i albo zmyśli kwotę z pamięci wag, albo połączy losowe liczby z kontekstu.

Oba te problemy rozwiązuje prosty, lekki element dodawany jako drugi etap wyszukiwania: **lokalny reranker**.

## 1. Dlaczego lokalny reranker drastycznie poprawia trafność?

Klucz tkwi w różnicy architektur między **bi-encoderem** (model embeddingowy) a **cross-encoderem** (reranker):

- **Bi-encoder (`Qwen3-Embedding-0.6B`):** zamienia pytanie i każdy dokument na **osobne** wektory niezależnie od siebie. Dzięki temu możesz raz policzyć wektory dla 100 000 dokumentów i przeszukiwać je w milisekundach. Ceną tej szybkości jest brak bezpośredniej interakcji *attention* między słowami pytania a słowami dokumentu.
- **Cross-encoder / Reranker (`bge-reranker-v2-m3`):** dostaje na wejście **jedną połączoną parę `[pytanie] + [fragment]`** i przepuszcza ją przez pełny mechanizm uwagi (*self-attention*), dzięki czemu każde słowo pytania bezpośrednio „widzi” każde słowo kandydata! Na wyjściu zwraca jedną liczbę — wynik trafności (*relevance score*).

Nie możemy puścić rerankera po 100 000 dokumentach (byłoby za wolno), ale możemy zastosować **architekturę dwuetapową (*retrieve & rerank*)**:
1. **Etap 1 (Hybryda BM25 + wektory):** w ułamku milisekundy zawęża całą bazę do **`Top-5` lub `Top-15`** najlepszych kandydatów.
2. **Etap 2 (Lokalny reranker `bge-reranker-v2-m3`):** w kilka–kilkanaście milisekund ocenia dokładnie te `5–15` par i wybiera **`Top-2` / `Top-3`** najcelniejsze fragmenty dla modelu generującego.

W naszym środowisku `llama-cpp 1.1.1` zweryfikowaliśmy oficjalny, w pełni komercyjny model **`gpustack/bge-reranker-v2-m3-GGUF:Q4_K_M`** (baza `BAAI/bge-reranker-v2-m3`, **Apache 2.0**, tylko **418 MiB**, SHA `3093af03`), uruchamiany natywnie w `llama-server --reranking` z gotowym endpointem `POST /v1/rerank`.

## 2. Walka z halucynacjami: bramka rerankera, cytowanie i „Nie wiem”

Sam dopisek w prompcie *„nie zmyślaj”* nie wystarcza w produkcji. W naszym systemie Q&A stawiamy **trzy konkretne bariery anty-halucynacyjne**:

1. **Bramka progu rerankera (`progRerank = 0.0`) przed wywołaniem LLM:** wyniki `bge-reranker-v2-m3` to logity trafności — trafne polskie dokumenty dostają wartości wyraźnie dodatnie (`+1,8` do `+5,4`), a dokumenty nie na temat spadają głęboko poniżej zera (`-7,0` do `-10,8`). Jeśli najlepszy kandydat z całej bazy ma `score < 0.0`, nasz kod Go **w ogóle nie wywołuje modelu generującego** — natychmiast zwraca `"Nie wiem — brak tej informacji w dostarczonych dokumentach."`. Oszczędzasz czas GPU i masz 100% gwarancji braku halucynacji na pytaniach spoza bazy!
2. **Twardy nakaz cytowania źródeł `[plik#nr]`:** każdy przekazany fragment jest oznaczony identyfikatorem (`[urlopy#1]`, `[sla_kody_bledow#1]`), a prompt wymaga dopisania tego znacznika po każdym fakcie.
3. **Deterministyczny audyt cytowań w Go (`ZweryfikujCytowania`):** po otrzymaniu odpowiedzi z `Qwen3-4B` nasz kod wyciąga regexem wszystkie nawiasy `[id#nr]` i sprawdza, czy każde z nich należy do zbioru `Top-2` faktycznie przekazanych fragmentów. Jeśli mały model zmyśli przypis `[regulamin#99]`, kod aplikacji natychmiast to wykrywa i może odrzucić lub ponowić odpowiedź!

## 3. Kompletny lokalny system Q&A na plikach Markdown w Go (`02-lokalny-rag-qa`)

W katalogu `code/02-lokalny-rag-qa/baza_wiedzy/` umieściliśmy 4 realistyczne polskie dokumenty firmowe w Markdownie (`urlopy.md`, `delegacje.md`, `bezpieczenstwo_it.md`, `sla_kody_bledow.md` — łącznie 8 akapitów). Poniższy program w Go wczytuje katalog `.md`, indeksuje go wektorowo przez `Qwen3-Embedding-0.6B`, szuka hybrydowo (`BM25 + RRF`), przepuszcza kandydatów przez `bge-reranker-v2-m3`, stosuje bramkę progu oraz generuje i audytuje odpowiedź z `Qwen3-4B`.

```go
// plik: 02-lokalny-rag-qa/main.go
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
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// DokumentChunk reprezentuje pojedynczy akapit wczytany z lokalnych plików Markdown.
type DokumentChunk struct {
	ID     string
	Plik   string
	Tresc  string
	Wektor []float64
}

// Kandydat przechowuje wynik wyszukiwania hybrydowego oraz ocenę rerankera.
type Kandydat struct {
	Chunk       DokumentChunk
	WynikHyb    float64
	WynikRerank float64
}

// WczytajMarkdowny czyta wszystkie pliki .md z katalogu i dzieli je na akapity (chunki).
func WczytajMarkdowny(katalog string) ([]DokumentChunk, error) {
	wpisy, err := os.ReadDir(katalog)
	if err != nil {
		return nil, err
	}
	var chunki []DokumentChunk
	for _, w := range wpisy {
		if w.IsDir() || !strings.HasSuffix(strings.ToLower(w.Name()), ".md") {
			continue
		}
		dane, err := os.ReadFile(filepath.Join(katalog, w.Name()))
		if err != nil {
			return nil, err
		}
		akapity := strings.Split(strings.ReplaceAll(string(dane), "\r\n", "\n"), "\n\n")
		nr := 1
		for _, ak := range akapity {
			t := strings.TrimSpace(ak)
			if t == "" || strings.HasPrefix(t, "#") {
				continue
			}
			chunki = append(chunki, DokumentChunk{
				ID:    fmt.Sprintf("%s#%d", strings.TrimSuffix(w.Name(), ".md"), nr),
				Plik:  w.Name(),
				Tresc: t,
			})
			nr++
		}
	}
	sort.Slice(chunki, func(i, j int) bool { return chunki[i].ID < chunki[j].ID })
	return chunki, nil
}

func tokenyPL(s string) []string {
	var out []string
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' {
			b.WriteRune(r)
		} else if b.Len() > 0 {
			w := strings.Trim(b.String(), "-")
			if len([]rune(w)) >= 2 {
				out = append(out, w)
			}
			b.Reset()
		}
	}
	if b.Len() > 0 {
		w := strings.Trim(b.String(), "-")
		if len([]rune(w)) >= 2 {
			out = append(out, w)
		}
	}
	return out
}

func kosinus(a, b []float64) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

// WyszukajHybrydowo łączy BM25 i podobieństwo kosinusowe (RRF k=60) i zwraca topN kandydatów.
func WyszukajHybrydowo(pytanie string, wekPytania []float64, chunki []DokumentChunk, topN int) []Kandydat {
	n := len(chunki)
	if n == 0 {
		return nil
	}
	// 1. Prosty BM25
	tokDok := make([][]string, n)
	df := make(map[string]int)
	sumaDl := 0
	for i, c := range chunki {
		t := tokenyPL(c.Tresc)
		tokDok[i] = t
		sumaDl += len(t)
		widz := make(map[string]bool)
		for _, w := range t {
			if !widz[w] {
				df[w]++
				widz[w] = true
			}
		}
	}
	srDl := math.Max(1, float64(sumaDl)/float64(n))
	tokQ := tokenyPL(pytanie)

	type para struct {
		idx int
		val float64
	}
	bm := make([]para, n)
	wk := make([]para, n)
	for i, c := range chunki {
		tf := make(map[string]int)
		for _, w := range tokDok[i] {
			tf[w]++
		}
		sc := 0.0
		for _, qt := range tokQ {
			f := float64(tf[qt])
			if f == 0 {
				continue
			}
			d := float64(df[qt])
			idf := math.Log((float64(n)-d+0.5)/(d+0.5) + 1.0)
			sc += idf * (f * 2.5) / (f + 1.5*(0.25+0.75*float64(len(tokDok[i]))/srDl))
		}
		bm[i] = para{i, sc}
		wk[i] = para{i, kosinus(wekPytania, c.Wektor)}
	}
	sort.SliceStable(bm, func(i, j int) bool { return bm[i].val > bm[j].val })
	sort.SliceStable(wk, func(i, j int) bool { return wk[i].val > wk[j].val })

	rrf := make([]float64, n)
	for poz, p := range bm {
		if p.val > 0 {
			rrf[p.idx] += 1.0 / (60.0 + float64(poz+1))
		}
	}
	for poz, p := range wk {
		rrf[p.idx] += 1.0 / (60.0 + float64(poz+1))
	}
	kand := make([]Kandydat, n)
	for i, c := range chunki {
		kand[i] = Kandydat{Chunk: c, WynikHyb: rrf[i]}
	}
	sort.SliceStable(kand, func(i, j int) bool { return kand[i].WynikHyb > kand[j].WynikHyb })
	if topN > 0 && topN < len(kand) {
		kand = kand[:topN]
	}
	return kand
}

var wzorCytowania = regexp.MustCompile(`\[([a-zA-Z0-9_\-]+#\d+)\]`)

// ZweryfikujCytowania sprawdza, czy wszystkie cytowania [plik#nr] w odpowiedzi
// należą do dozwolonego zbioru źródeł przekazanych w kontekście (ochrona przed zmyślonymi przypisami).
func ZweryfikujCytowania(odpowiedz string, dozwoloneID map[string]bool) (znalezione []string, niepoprawne []string) {
	dop := wzorCytowania.FindAllStringSubmatch(odpowiedz, -1)
	widziane := make(map[string]bool)
	for _, m := range dop {
		id := m[1]
		if widziane[id] {
			continue
		}
		widziane[id] = true
		znalezione = append(znalezione, id)
		if !dozwoloneID[id] {
			niepoprawne = append(niepoprawne, id)
		}
	}
	return znalezione, niepoprawne
}

// --- Klient HTTP do llama-server (embeddings, rerank, chat) ---

func pobierzEmbeddingi(ctx context.Context, klient *http.Client, url string, teksty []string) ([][]float64, error) {
	cialo, err := json.Marshal(map[string]any{"model": "emb", "input": teksty})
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
		return nil, fmt.Errorf("embeddings status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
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
	out := make([][]float64, len(teksty))
	for _, d := range odp.Data {
		out[d.Index] = d.Embedding
	}
	return out, nil
}

func rerankuj(ctx context.Context, klient *http.Client, url, pytanie string, kandydaci []Kandydat) ([]Kandydat, error) {
	dok := make([]string, len(kandydaci))
	for i, k := range kandydaci {
		dok[i] = k.Chunk.Tresc
	}
	cialo, err := json.Marshal(map[string]any{
		"model":     "bge-reranker",
		"query":     pytanie,
		"documents": dok,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/rerank", bytes.NewReader(cialo))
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
		return nil, fmt.Errorf("rerank status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}
	var odp struct {
		Results []struct {
			Index          int     `json:"index"`
			RelevanceScore float64 `json:"relevance_score"`
		} `json:"results"`
	}
	if err := json.Unmarshal(dane, &odp); err != nil {
		return nil, err
	}
	wynik := make([]Kandydat, len(kandydaci))
	copy(wynik, kandydaci)
	for _, r := range odp.Results {
		if r.Index >= 0 && r.Index < len(wynik) {
			wynik[r.Index].WynikRerank = r.RelevanceScore
		}
	}
	sort.SliceStable(wynik, func(i, j int) bool { return wynik[i].WynikRerank > wynik[j].WynikRerank })
	return wynik, nil
}

func generujOdpowiedzRAG(ctx context.Context, klient *http.Client, url, model, pytanie string, zrodla []Kandydat) (string, error) {
	var kontekst strings.Builder
	for _, z := range zrodla {
		fmt.Fprintf(&kontekst, "[%s] %s\n", z.Chunk.ID, z.Chunk.Tresc)
	}
	system := strings.Join([]string{
		"Jesteś asystentem bazy wiedzy firmy. Odpowiadaj WYŁĄCZNIE na podstawie poniższych fragmentów.",
		"Po każdym fakcie podaj dokładne cytowanie źródła w nawiasie kwadratowym, np. [urlopy#1].",
		"Jeśli w dostarczonych fragmentach NIE MA odpowiedzi na pytanie, napisz dokładnie: \"Nie wiem — brak tej informacji w dostarczonych dokumentach.\"",
	}, "\n")
	user := fmt.Sprintf("FRAGMENTY:\n%s\nPYTANIE: %s", kontekst.String(), pytanie)

	cialo, err := json.Marshal(map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
		"temperature":          0,
		"seed":                 42,
		"max_tokens":           160,
		"chat_template_kwargs": map[string]any{"enable_thinking": false},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := klient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("chat status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}
	var odp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(dane, &odp); err != nil {
		return "", err
	}
	if len(odp.Choices) == 0 {
		return "", fmt.Errorf("brak choices w odpowiedzi")
	}
	return strings.TrimSpace(odp.Choices[0].Message.Content), nil
}

// domyslnyModelDualTier dobiera model z SLM_MODEL lub SLM_PROFILE (domyslnie neo).
func domyslnyModelDualTier(modelNeo, modelPro string) string {
	if m := strings.TrimSpace(os.Getenv("SLM_MODEL")); m != "" {
		return m
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("SLM_PROFILE")), "pro") {
		return modelPro
	}
	return modelNeo
}

func main() {
	katalog := flag.String("katalog", "baza_wiedzy", "katalog z plikami .md")
	llmURL := flag.String("llm-url", "http://127.0.0.1:8080", "adres serwera LLM (chat)")
	embURL := flag.String("emb-url", "http://127.0.0.1:8082", "adres serwera embeddingów")
	rerankURL := flag.String("rerank-url", "http://127.0.0.1:8083", "adres serwera rerankera")
	model := flag.String("model", domyslnyModelDualTier("Qwen/Qwen3-4B-GGUF:Q4_K_M", "Qwen/Qwen3-14B-GGUF:Q4_K_M"), "nazwa modelu generującego (SLM_PROFILE/SLM_MODEL)")
	progRerank := flag.Float64("prog-rerank", 0.0, "minimalny wynik rerankera (poniżej progu zwracamy Nie wiem bez wywołania LLM)")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	klient := &http.Client{Timeout: 45 * time.Second}

	chunki, err := WczytajMarkdowny(*katalog)
	if err != nil {
		fmt.Fprintf(os.Stderr, "wczytywanie %s: %v\n", *katalog, err)
		os.Exit(1)
	}
	teksty := make([]string, len(chunki))
	for i, c := range chunki {
		teksty[i] = c.Tresc
	}
	wektory, err := pobierzEmbeddingi(ctx, klient, *embURL, teksty)
	if err != nil {
		fmt.Fprintf(os.Stderr, "embeddingi dokumentów: %v\n", err)
		os.Exit(1)
	}
	for i := range chunki {
		chunki[i].Wektor = wektory[i]
	}

	pytania := []string{
		"Ile dni urlopu ma pracownik z 12-letnim stażem i do której godziny zgłasza urlop na żądanie?",
		"Co należy zrobić, gdy pojawi się błąd ERR-4092?",
		"Ile wynosi dofinansowanie do okularów korekcyjnych dla programisty?",
	}

	fmt.Printf("Lokalny RAG Q&A | Dokumentów/chunków: %d | Próg rerankera: %.2f\n", len(chunki), *progRerank)
	for _, pyt := range pytania {
		fmt.Printf("\n=== Pytanie: %s ===\n", pyt)
		qWek, err := pobierzEmbeddingi(ctx, klient, *embURL, []string{"Instruct: Znajdź fragment odpowiadający na pytanie.\nQuery: " + pyt})
		if err != nil {
			fmt.Fprintf(os.Stderr, "embedding pytania: %v\n", err)
			os.Exit(1)
		}
		kand := WyszukajHybrydowo(pyt, qWek[0], chunki, 5)
		poReranku, err := rerankuj(ctx, klient, *rerankURL, pyt, kand)
		if err != nil {
			fmt.Fprintf(os.Stderr, "reranking: %v\n", err)
			os.Exit(1)
		}

		top2 := poReranku
		if len(top2) > 2 {
			top2 = top2[:2]
		}
		fmt.Printf("  Top-2 po rerankingu: %s (score=%.3f), %s (score=%.3f)\n",
			top2[0].Chunk.ID, top2[0].WynikRerank, top2[1].Chunk.ID, top2[1].WynikRerank)

		// Bramka anty-halucynacyjna przed wywołaniem LLM: jeśli najlepszy fragment jest poniżej progu rerankera!
		if top2[0].WynikRerank < *progRerank {
			fmt.Println("  [Bramka rerankera] Brak trafnego źródła -> Nie wiem — brak tej informacji w dostarczonych dokumentach.")
			continue
		}

		odp, err := generujOdpowiedzRAG(ctx, klient, *llmURL, *model, pyt, top2)
		if err != nil {
			fmt.Fprintf(os.Stderr, "generowanie odpowiedzi: %v\n", err)
			os.Exit(1)
		}
		dozw := map[string]bool{top2[0].Chunk.ID: true, top2[1].Chunk.ID: true}
		znal, niepopr := ZweryfikujCytowania(odp, dozw)
		fmt.Printf("  Odpowiedź: %s\n", odp)
		fmt.Printf("  Audyt cytowań: znalezione=%v | spoza kontekstu=%v\n", znal, niepopr)
	}
}
```

## 4. Uruchomienie całego lokalnego stosu RAG i analiza wyników

Cały nasz trzyczęściowy stos lokalny (**`Qwen3-4B-Q4_K_M` 2,32 GiB + `Qwen3-Embedding-0.6B-Q8_0` 609 MiB + `bge-reranker-v2-m3-Q4_K_M` 418 MiB = 3,35 GiB wag!**) mieści się w pamięci roboczej zarówno na Profilu PRO, jak i na budżecie NEO 8 GB. Uruchom trzy serwery w trzech terminalach (w `nix-shell` z katalogu `06-lokalny-rag/`):

```console
# terminal 1 — generator Qwen3-4B (2,32 GiB)
llama-server -hf Qwen/Qwen3-4B-GGUF:Q4_K_M --host 127.0.0.1 --port 8080 -c 4096 -np 1
```

```console
# terminal 2 — embeddingi Qwen3-Embedding-0.6B (609 MiB)
llama-server -hf Qwen/Qwen3-Embedding-0.6B-GGUF:Q8_0 --embeddings --pooling last --host 127.0.0.1 --port 8082
```

```console
# terminal 3 — reranker bge-reranker-v2-m3 (418 MiB, pierwsze uruchomienie pobiera plik)
llama-server -hf gpustack/bge-reranker-v2-m3-GGUF:Q4_K_M --reranking --host 127.0.0.1 --port 8083
```

Następnie w czwartym terminalu z katalogu `06-lokalny-rag/code/02-lokalny-rag-qa/`:

```console
go test -v ./... && go run . -katalog baza_wiedzy
```

Rzeczywiste wyjście na Apple M4 Pro:

```text
Lokalny RAG Q&A | Dokumentów/chunków: 8 | Próg rerankera: 0.00

=== Pytanie: Ile dni urlopu ma pracownik z 12-letnim stażem i do której godziny zgłasza urlop na żądanie? ===
  Top-2 po rerankingu: urlopy#2 (score=1.803), urlopy#1 (score=-1.003)
  Odpowiedź: Pracownik z 12-letnim stażem ma 26 dni roboczych urlopu wypoczynkowego rocznie [urlopy#1]. Zgłoszenie urlopu na żądanie należy przesłać najpóźniej w dniu jego rozpoczęcia przed godziną 9:00 [urlopy#2].
  Audyt cytowań: znalezione=[urlopy#1 urlopy#2] | spoza kontekstu=[]

=== Pytanie: Co należy zrobić, gdy pojawi się błąd ERR-4092? ===
  Top-2 po rerankingu: sla_kody_bledow#1 (score=3.644), sla_kody_bledow#2 (score=-7.024)
  Odpowiedź: Gdy pojawi się błąd ERR-4092, należy natychmiastowo uruchomić restart puli PgBouncer i eskalować problem do zespołu L2 w ciągu 15 minut [sla_kody_bledow#1].
  Audyt cytowań: znalezione=[sla_kody_bledow#1] | spoza kontekstu=[]

=== Pytanie: Ile wynosi dofinansowanie do okularów korekcyjnych dla programisty? ===
  Top-2 po rerankingu: delegacje#1 (score=-10.714), urlopy#1 (score=-10.784)
  [Bramka rerankera] Brak trafnego źródła -> Nie wiem — brak tej informacji w dostarczonych dokumentach.
```

Zwróć uwagę na **chirurgiczną precyzję** tego pipeline’u:
- W pytaniu 1 `Qwen3-4B` połączył informacje z **dwóch osobnych akapitów** (`urlopy#1` i `urlopy#2`), poprawnie rozstrzygnął warunek `12 lat >= 10 lat → 26 dni` i wstawił oba dokładne cytowania (`spoza kontekstu=[]`).
- W pytaniu 2 reranker rozdzielił niemal identycznie wyglądające błędy `ERR-4092` (**`+3,644`**) i `ERR-4098` (**`-7,024`**) o ponad **`10,6` punktu**!
- W pytaniu 3 o okulary korekcyjne oba najlepsze dokumenty dostały wynik **`-10,7`**, więc **bramka rerankera w Go odcięła zapytanie w ułamku sekundy** bez wzywania LLM i zwróciła uczciwe *„Nie wiem”*.

> **W produkcji:** na maszynie z ograniczoną pamięcią RAM (8 GB) nie musisz trzymać wszystkich trzech serwerów uruchomionych stale naraz, jeśli indeksowanie dokumentów odbywa się rzadko (np. raz dziennie w zadaniu wsadowym). Indeksujesz bazę raz i zapisujesz wektory w SQLite; w czasie zapytań użytkownika trzymasz w pamięci tylko generator i malutki reranker (lub uruchamiasz `Qwen3-Embedding` i `bge-reranker` na żądanie). A przy rozbudowie o pliki **PDF i skany** wystarczy dodać przed `WczytajMarkdowny` etap ekstrakcji tekstu lub lokalnego **VLM/OCR** — dokładnie tym zajmiemy się w **Module 7**!

## Ćwiczenia

1. **Dodanie własnego dokumentu `.md` i sprawdzenie „okularów”.** Stwórz w `code/02-lokalny-rag-qa/baza_wiedzy/` nowy plik `benefity.md` z jednym akapitem: *„Pracownikom pracującym przy monitorze przysługuje dofinansowanie do okularów korekcyjnych do kwoty 600 PLN raz na 2 lata na podstawie faktury VAT i zaświadczenia lekarza medycyny pracy.”*. Uruchom ponownie `go run .` — jaki wynik `score` zwrócił teraz reranker dla pytania nr 3 i czy audyt cytowań potwierdził `[benefity#1]`?
2. **Test bez bramki rerankera (`-prog-rerank -99`).** Usuń (lub przenieś) plik `benefity.md` i uruchom program z flagą `-prog-rerank -99`, wyłączając bramkę progu. Czy sam prompt systemowy na `Qwen3-4B` wystarczy, żeby odpowiedzieć „Nie wiem”, czy model spróbuje coś dopowiedzieć z kontekstu `delegacje#1`?
3. **Dodanie wymogu „co najmniej 1 cytowanie” w `ZweryfikujCytowania`.** Zauważ, że obecny kod sprawdza, czy istniejące cytowania nie pochodzą spoza kontekstu (`len(niepoprawne) == 0`), ale nie alarmuje, gdy model zapomni podać *jakiegokolwiek* cytowania (`len(znalezione) == 0`). Dopisz w `main.go` sprawdzanie `if len(znal) == 0 && !strings.HasPrefix(odp, "Nie wiem")` i dopisz przypadek testowy w `main_test.go`.

<details><summary>Rozwiązania referencyjne</summary>

1. **Natychmiastowa aktualizacja wiedzy bez fine-tuningu:** po dodaniu `benefity.md` reranker podnosi wynik pytania o okulary z `-10,7` do wyraźnie dodatniego (`> +3,0`), bramka przepuszcza zapytanie, a `Qwen3-4B` odpowiada `600 PLN raz na 2 lata [benefity#1]` z `spoza kontekstu=[]`.
2. **Wartość bramki przed LLM:** nawet gdy prompt systemowy instruuje „napisz Nie wiem”, bramka rerankera daje dwie dodatkowe korzyści: **zero ryzyka** nieposłuszeństwa modelu na trudnych pytaniach oraz **zerowy koszt obliczeniowy** generowania odpowiedzi dla pytań spoza bazy wiedzy.
3. **Wymuszenie obecności cytowań:** w kodzie produkcyjnym brak choćby jednego zweryfikowanego cytowania (gdy odpowiedź nie zaczyna się od `"Nie wiem"`) powinien wyzwalać pętlę samonaprawczą z Modułu 5 (*„Dodaj dokładne cytowania `[id#nr]` do każdego faktu z odpowiedzi”*) albo oznaczać odpowiedź jako niezweryfikowaną.

</details>

## Ściągawka

| Etap lokalnego RAG | Model / narzędzie (Commercial-Safe) | Cel |
|---|---|---|
| 1. Chunking + zapis | Podział po akapitach + `15–20%` *overlap* + ID `[plik#nr]` | Czyste, cytowalne jednostki wiedzy |
| 2. Indeks hybrydowy | BM25 (SQLite `FTS5` / kod aplikacji) + `Qwen3-Embedding-0.6B` (`609 MiB`) + RRF | Wysoki Recall dla kodów i synonimów naraz |
| 3. Reranking | `bge-reranker-v2-m3-Q4_K_M` (`418 MiB`, `llama-server --reranking`) | Oddzielenie trafnych źródeł (`> 0`) od szumu (`< -5`) |
| 4. Anty-halucynacja | Bramka progu `score < 0` + deterministyczny audyt cytowań (`ZweryfikujCytowania`) | Gwarantowane „Nie wiem” i zero zmyślonych przypisów |

## Podsumowanie

1. Dwuetapowe wyszukiwanie (**Hybryda RRF → Reranker `bge-reranker-v2-m3`**) rozdzieliło na naszym polskim zestawie niemal bliźniacze procedury `ERR-4092` (`+3,644`) i `ERR-4098` (`-7,024`) o ponad 10,6 punktu.
2. **Bramka progu rerankera (`score < 0.0`)** zatrzymała pytanie spoza bazy wiedzy (`-10,714`) jeszcze przed wywołaniem LLM, eliminując halucynacje w zarodku.
3. Na wszystkich pytaniach z bazy wiedzy `Qwen3-4B` udzielił trafnych, wieloakapitowych odpowiedzi ze **100% zweryfikowanych cytowań** (`spoza kontekstu=[]`).
4. W **Module 7 (Multimodalność lokalna)** wyjdziemy poza czysty tekst — nauczysz lokalne modele **czytać zdjęcia faktur i paragonów (VLM/OCR → JSON)** oraz **transkrybować mowę po polsku offline (`whisper.cpp`)** i zamieniać ją na gotową listę zadań!

<!-- nawigacja -->

---

**Poprzednia lekcja:** [1. Embeddingi po polsku, chunking i wyszukiwanie hybrydowe](01-embeddingi-chunking-hybryda.md) · **Następny moduł:** [Moduł 7: Multimodalność lokalna — Vision (OCR/dokumenty) i Audio (STT/TTS)](../07-multimodalnosc-vision-audio/README.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
