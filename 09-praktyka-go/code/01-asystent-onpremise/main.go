// plik: 01-asystent-onpremise/main.go
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

// --- 1. Indeks dokumentów (SQLite-friendly lekki indeks BM25 w jednym binarnym pliku Go) ---

// FragmentDok to pojedynczy zaindeksowany akapit z katalogu dokumentów on-premise.
type FragmentDok struct {
	ID    string
	Plik  string
	Tresc string
}

// IndeksDokumentow przechowuje wczytane fragmenty lokalnych plików Markdown/TXT.
type IndeksDokumentow struct {
	mu        sync.RWMutex
	fragmenty []FragmentDok
}

// ZaindeksujKatalog wczytuje pliki .md i .txt z dysku i dzieli je na akapity.
func (idx *IndeksDokumentow) ZaindeksujKatalog(katalog string) (int, error) {
	wpisy, err := os.ReadDir(katalog)
	if err != nil {
		return 0, err
	}
	var lista []FragmentDok
	for _, w := range wpisy {
		if w.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(w.Name()))
		if ext != ".md" && ext != ".txt" {
			continue
		}
		dane, err := os.ReadFile(filepath.Join(katalog, w.Name()))
		if err != nil {
			return 0, err
		}
		nr := 1
		for _, ak := range strings.Split(strings.ReplaceAll(string(dane), "\r\n", "\n"), "\n\n") {
			t := strings.TrimSpace(ak)
			if t == "" || strings.HasPrefix(t, "#") {
				continue
			}
			lista = append(lista, FragmentDok{
				ID:    fmt.Sprintf("%s#%d", strings.TrimSuffix(w.Name(), ext), nr),
				Plik:  w.Name(),
				Tresc: t,
			})
			nr++
		}
	}
	idx.mu.Lock()
	idx.fragmenty = lista
	idx.mu.Unlock()
	return len(lista), nil
}

func slowaPL(s string) []string {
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

// Szukaj zwraca topK najlepiej pasujących fragmentów (lekki ranking leksykalny bezpieczny współbieżnie).
func (idx *IndeksDokumentow) Szukaj(pytanie string, topK int) []FragmentDok {
	idx.mu.RLock()
	fragi := idx.fragmenty
	idx.mu.RUnlock()

	qSlowa := slowaPL(pytanie)
	type traf struct {
		f     FragmentDok
		score int
	}
	var wynik []traf
	for _, f := range fragi {
		zestaw := make(map[string]bool)
		for _, w := range slowaPL(f.Tresc) {
			zestaw[w] = true
		}
		sc := 0
		for _, qs := range qSlowa {
			if zestaw[qs] {
				sc++
			}
		}
		if sc > 0 {
			wynik = append(wynik, traf{f: f, score: sc})
		}
	}
	sort.SliceStable(wynik, func(i, j int) bool { return wynik[i].score > wynik[j].score })
	if topK > len(wynik) {
		topK = len(wynik)
	}
	out := make([]FragmentDok, 0, topK)
	for i := 0; i < topK; i++ {
		out = append(out, wynik[i].f)
	}
	return out
}

// --- 2. Pula workerów + ogranicznik kolejki (Multi-user backpressure pod sloty KV -np) ---

// ZadanieInferencji reprezentuje pojedyncze zapytanie pracownika w kolejce serwera.
type ZadanieInferencji struct {
	Ctx      context.Context
	Pytanie  string
	Kontekst []FragmentDok
	WynikCh  chan WynikInferencji
}

// WynikInferencji niesie odpowiedź modelu, cytowania i statystyki kolejki.
type WynikInferencji struct {
	Odpowiedz   string   `json:"odpowiedz"`
	Zrodla      []string `json:"zrodla"`
	CzasKolejki int64    `json:"czas_kolejki_ms"`
	CzasLLM     int64    `json:"czas_llm_ms"`
	Blad        error    `json:"-"`
}

// FunkcjaLLM to sygnatura wywołania silnika inferencji (podmienialna w testach).
type FunkcjaLLM func(ctx context.Context, pytanie string, zrodla []FragmentDok) (string, error)

// PulaInferencji ogranicza równoległość dokładnie do liczby slotów KV (-np) w llama-server
// i natychmiast zwraca 429 (ErrKolejkaPelna), gdy kolejka przekroczy bezpieczny limit.
type PulaInferencji struct {
	kolejka    chan ZadanieInferencji
	wykonaj    FunkcjaLLM
	wg         sync.WaitGroup
	obsłużone  atomic.Int64
	odrzucone  atomic.Int64
	zamkniete  atomic.Bool
}

// ErrKolejkaPelna oznacza przeciążenie serwera (backpressure -> HTTP 429 Too Many Requests).
var ErrKolejkaPelna = errors.New("kolejka inferencji jest pełna — spróbuj ponownie za chwilę")

// NowaPulaInferencji uruchamia `sloty` równoległych workerów z buforem `rozmiarKolejki`.
func NowaPulaInferencji(sloty, rozmiarKolejki int, fn FunkcjaLLM) *PulaInferencji {
	if sloty < 1 {
		sloty = 1
	}
	if rozmiarKolejki < sloty {
		rozmiarKolejki = sloty * 2
	}
	p := &PulaInferencji{
		kolejka: make(chan ZadanieInferencji, rozmiarKolejki),
		wykonaj: fn,
	}
	for i := 0; i < sloty; i++ {
		p.wg.Add(1)
		go p.worker()
	}
	return p
}

func (p *PulaInferencji) worker() {
	defer p.wg.Done()
	for zad := range p.kolejka {
		if zad.Ctx.Err() != nil {
			zad.WynikCh <- WynikInferencji{Blad: zad.Ctx.Err()}
			continue
		}
		startLLM := time.Now()
		odp, err := p.wykonaj(zad.Ctx, zad.Pytanie, zad.Kontekst)
		zrodla := make([]string, 0, len(zad.Kontekst))
		for _, f := range zad.Kontekst {
			zrodla = append(zrodla, f.ID)
		}
		p.obsłużone.Add(1)
		zad.WynikCh <- WynikInferencji{
			Odpowiedz: odp,
			Zrodla:    zrodla,
			CzasLLM:   time.Since(startLLM).Milliseconds(),
			Blad:      err,
		}
	}
}

// Zlec przekazuje zadanie do puli workerów z obsługą anulowania kontekstu i backpressure.
func (p *PulaInferencji) Zlec(ctx context.Context, pytanie string, kontekst []FragmentDok) (WynikInferencji, error) {
	if p.zamkniete.Load() {
		return WynikInferencji{}, errors.New("pula inferencji została zamknięta")
	}
	startKolejki := time.Now()
	ch := make(chan WynikInferencji, 1)
	zad := ZadanieInferencji{Ctx: ctx, Pytanie: pytanie, Kontekst: kontekst, WynikCh: ch}

	select {
	case p.kolejka <- zad:
	default:
		p.odrzucone.Add(1)
		return WynikInferencji{}, ErrKolejkaPelna
	}

	select {
	case <-ctx.Done():
		return WynikInferencji{}, ctx.Err()
	case w := <-ch:
		w.CzasKolejki = time.Since(startKolejki).Milliseconds() - w.CzasLLM
		if w.CzasKolejki < 0 {
			w.CzasKolejki = 0
		}
		return w, w.Blad
	}
}

// Zamknij zatrzymuje przyjmowanie zadań i czeka na dokończenie trwających zapytań (graceful shutdown).
func (p *PulaInferencji) Zamknij() {
	if p.zamkniete.Swap(true) {
		return
	}
	close(p.kolejka)
	p.wg.Wait()
}

// --- 3. Zarządzanie procesem sidecar `llama-server` oraz strumieniowaniem SSE ---

// SidecarLlama uruchamia i nadzoruje lokalny proces potomny llama-server.
type SidecarLlama struct {
	cmd   *exec.Cmd
	adres string
}

// UruchomSidecar startuje llama-server na porcie lokalnym z określoną liczbą slotów (-np)
// i czeka aż endpoint /health zwróci 200 OK.
func UruchomSidecar(ctx context.Context, sciezkaModelu string, port, sloty, ctxNaSlot int) (*SidecarLlama, error) {
	calkCtx := sloty * ctxNaSlot
	cmd := exec.CommandContext(ctx, "llama-server",
		"-m", sciezkaModelu,
		"--host", "127.0.0.1",
		"--port", fmt.Sprintf("%d", port),
		"-np", fmt.Sprintf("%d", sloty),
		"-c", fmt.Sprintf("%d", calkCtx),
	)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("nie udało się uruchomić llama-server: %w", err)
	}
	adres := fmt.Sprintf("http://127.0.0.1:%d", port)
	klient := &http.Client{Timeout: 2 * time.Second}
	for i := 0; i < 120; i++ {
		if ctx.Err() != nil {
			if errKill := cmd.Process.Kill(); errKill != nil {
				fmt.Fprintf(os.Stderr, "ostrzeżenie: nie udało się zakończyć llama-server: %v\n", errKill)
			}
			return nil, ctx.Err()
		}
		resp, err := klient.Get(adres + "/health")
		if err == nil {
			if errClose := resp.Body.Close(); errClose != nil {
				fmt.Fprintf(os.Stderr, "ostrzeżenie: zamknięcie odpowiedzi /health: %v\n", errClose)
			}
			if resp.StatusCode == http.StatusOK {
				return &SidecarLlama{cmd: cmd, adres: adres}, nil
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	if errKill := cmd.Process.Kill(); errKill != nil {
		fmt.Fprintf(os.Stderr, "ostrzeżenie: kill po timeout: %v\n", errKill)
	}
	return nil, fmt.Errorf("timeout oczekiwania na /health w %s", adres)
}

// Zatrzymaj czysto zamyka proces potomny llama-server.
func (s *SidecarLlama) Zatrzymaj() error {
	if s == nil || s.cmd == nil || s.cmd.Process == nil {
		return nil
	}
	if err := s.cmd.Process.Signal(os.Interrupt); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- s.cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		if errKill := s.cmd.Process.Kill(); errKill != nil {
			return errKill
		}
		return <-done
	}
}

// WywolajStrumienSSE wysyła żądanie SSE z context.Context — przerwanie kontekstu
// natychmiast zamyka połączenie HTTP i zwalnia slot KV na llama-server!
func WywolajStrumienSSE(ctx context.Context, klient *http.Client, url, model, pytanie string, zrodla []FragmentDok) (string, error) {
	var kon strings.Builder
	for _, z := range zrodla {
		fmt.Fprintf(&kon, "[%s] %s\n", z.ID, z.Tresc)
	}
	sys := "Jesteś asystentem dokumentów on-premise. Odpowiadaj krótko po polsku wyłącznie na podstawie podanych fragmentów i podawaj cytowania w nawiasach [id]."
	usr := fmt.Sprintf("FRAGMENTY:\n%s\nPYTANIE: %s", kon.String(), pytanie)

	cialo, err := json.Marshal(map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": sys},
			{"role": "user", "content": usr},
		},
		"temperature":          0,
		"seed":                 42,
		"max_tokens":           128,
		"stream":               true,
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
	if resp.StatusCode != http.StatusOK {
		b, readErr := io.ReadAll(resp.Body)
		if readErr != nil {
			return "", fmt.Errorf("status %d", resp.StatusCode)
		}
		return "", fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	var tresc strings.Builder
	skaner := bufio.NewScanner(resp.Body)
	skaner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for skaner.Scan() {
		linia := strings.TrimSpace(skaner.Text())
		payload, ok := strings.CutPrefix(linia, "data:")
		if !ok {
			continue
		}
		payload = strings.TrimSpace(payload)
		if payload == "[DONE]" {
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			return "", err
		}
		if len(chunk.Choices) > 0 {
			tresc.WriteString(chunk.Choices[0].Delta.Content)
		}
	}
	if err := skaner.Err(); err != nil {
		return "", err
	}
	return strings.TrimSpace(tresc.String()), nil
}

func domyslneSlotyDualTier() int {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("SLM_PROFILE")), "pro") {
		return 4
	}
	return 2
}

func main() {
	katalog := flag.String("katalog", "../../06-lokalny-rag/code/02-lokalny-rag-qa/baza_wiedzy", "katalog dokumentów .md/.txt")
	modelPath := flag.String("model-gguf", strings.TrimSpace(os.Getenv("SLM_MODEL")), "ścieżka do pliku .gguf lub SLM_MODEL (uruchamia automatycznie sidecar llama-server)")
	urlFlag := flag.String("url", "http://127.0.0.1:8080", "adres istniejącego llama-server (gdy brak -model-gguf)")
	sloty := flag.Int("sloty", domyslneSlotyDualTier(), "liczba równoległych slotów KV (-np) oraz workerów Go (SLM_PROFILE: neo=2, pro=4)")
	benchRownolegli := flag.Int("bench-klientow", 6, "liczba równoległych zapytań w teście obciążeniowym multi-user")
	flag.Parse()

	idx := &IndeksDokumentow{}
	ile, err := idx.ZaindeksujKatalog(*katalog)
	if err != nil {
		fmt.Fprintf(os.Stderr, "indeksowanie %s: %v\n", *katalog, err)
		os.Exit(1)
	}
	fmt.Printf("Zaindeksowano %d fragmentów z katalogu %s\n", ile, *katalog)

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	adresLLM := *urlFlag
	var sidecar *SidecarLlama
	if strings.TrimSpace(*modelPath) != "" {
		fmt.Printf("Uruchamiam sidecar llama-server (%d sloty KV x 2048 tok)...\n", *sloty)
		sidecar, err = UruchomSidecar(ctx, *modelPath, 8089, *sloty, 2048)
		if err != nil {
			fmt.Fprintf(os.Stderr, "sidecar: %v\n", err)
			os.Exit(1)
		}
		defer func() {
			if errStop := sidecar.Zatrzymaj(); errStop != nil {
				fmt.Fprintf(os.Stderr, "ostrzeżenie przy zamykaniu sidecar: %v\n", errStop)
			}
		}()
		adresLLM = sidecar.adres
		fmt.Printf("Sidecar gotowy pod adresem %s\n", adresLLM)
	}

	klientHTTP := &http.Client{Timeout: 60 * time.Second}
	pula := NowaPulaInferencji(*sloty, *benchRownolegli, func(c context.Context, pyt string, zr []FragmentDok) (string, error) {
		return WywolajStrumienSSE(c, klientHTTP, adresLLM, "local-slm", pyt, zr)
	})
	defer pula.Zamknij()

	pytania := []string{
		"Ile dni urlopu ma pracownik ze stażem 10 lat?",
		"Ile wynosi dieta krajowa w delegacji?",
		"Po ilu minutach bezczynności blokuje się ekran laptopa?",
		"Co oznacza kod błędu ERR-4092?",
		"Jak rozlicza się przejazd prywatnym samochodem?",
		"Jakiego klucza wymaga logowanie do baz produkcyjnych?",
	}

	fmt.Printf("\n=== Test współbieżności: %d równoległych pracowników -> %d sloty KV ===\n", *benchRownolegli, *sloty)
	startAll := time.Now()
	var wg sync.WaitGroup
	for i := 0; i < *benchRownolegli; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			pyt := pytania[id%len(pytania)]
			zr := idx.Szukaj(pyt, 2)
			w, err := pula.Zlec(ctx, pyt, zr)
			if err != nil {
				fmt.Printf("  [Pracownik %d] BŁĄD: %v\n", id+1, err)
				return
			}
			fmt.Printf("  [Pracownik %d] kolejka=%4dms | LLM=%4dms | źródła=%v | odp: %s\n",
				id+1, w.CzasKolejki, w.CzasLLM, w.Zrodla, strings.ReplaceAll(w.Odpowiedz, "\n", " "))
		}(i)
	}
	wg.Wait()
	fmt.Printf("Łączny czas dla %d równoległych zapytań: %v (obsłużone=%d, odrzucone=%d)\n",
		*benchRownolegli, time.Since(startAll).Round(time.Millisecond), pula.obsłużone.Load(), pula.odrzucone.Load())
}
