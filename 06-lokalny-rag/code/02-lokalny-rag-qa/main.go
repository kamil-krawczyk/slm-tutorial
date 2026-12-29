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
