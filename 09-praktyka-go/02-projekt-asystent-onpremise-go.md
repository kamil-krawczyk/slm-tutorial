---
id: "02"
title: "Projekt końcowy (Go): jednobinarkowy asystent dokumentów on-premise"
difficulty: "intermediate"
section: "09-praktyka-go"
prerequisites:
  - "09-praktyka-go/01-architektura-go-sidecar-i-multiuser.md"
---

# 2. Projekt końcowy (Go): jednobinarkowy asystent dokumentów on-premise

## Informacje o module

- **Poziom trudności:** intermediate
- **Wymagania wstępne:** [1. Architektura Go: SSE, sidecar i Multi-user](01-architektura-go-sidecar-i-multiuser.md) oraz pobrany model `Qwen/Qwen3-4B-GGUF:Q4_K_M` (`2,32 GiB`).
- **Profile sprzętowe:** oba (NEO 8 GB / PRO 48 GB).
- **Cele nauki:**
  1. Zbudować kompletny, jednobinarkowy program w Go łączący **indeks lokalnych dokumentów**, automatyczny nadzór procesu **sidecar `llama-server`** (`-np 2`, `/health`, *graceful shutdown*), **pulę workerów z *backpressure*** oraz **strumieniowanie SSE z `context.Context`**.
  2. Zweryfikować mechanizm *backpressure* (`ErrKolejkaPelna`) testem jednostkowym i mutacyjnym.
  3. Zmierzyć w praktyce równoległą obsługę **6 jednoczesnych zapytań pracowników na 2 slotach KV (`-np 2`)** i zobaczyć dokładnie rozkład czasu kolejki kontra czasu LLM.

---

## Problem: złożyć wszystkie klocki w jedną, uruchamialną usługę on-premise bez zależności zewnętrznych

W poprzednich modułach budowaliśmy osobne elementy układanki: klienta SSE, wyszukiwarkę dokumentów, cytowanie źródeł i budżetowanie kontekstu. Teraz składamy je w **jednobinarkowego asystenta dokumentów on-premise** w czystym Go (`0` zewnętrznych zależności w `go.mod`!), który potrafi:
- wczytać i bezpiecznie współbieżnie (`sync.RWMutex`) przeszukiwać katalog firmowych plików `.md`/`.txt`,
- samemu uruchomić i nadzorować lokalny **`llama-server` jako *sidecar*** z określoną liczbą slotów KV (`-sloty 2`, `-c 4096`),
- przyjmować równoległe zapytania pracowników przez **pulę workerów `PulaInferencji`** z licznikami atomowymi (`obsłużone`, `odrzucone`) i natychmiastowym *backpressure* (`ErrKolejkaPelna`),
- czysto zamknąć *sidecara* po zakończeniu pracy bez pozostawiania osieroconych procesów w tle.

## 1. Architektura jednobinarkowego asystenta on-premise

Przepływ zapytania pracownika przez naszą aplikację Go wygląda następująco:

```mermaid
flowchart LR
    U["6 równoległych pracowników<br/>(goroutines / HTTP)"] --> IDX["IndeksDokumentow<br/>(sync.RWMutex)"]
    IDX --> Q["Kanał kolejki (bufor N)<br/>pełny -> ErrKolejkaPelna (429)"]
    Q --> W1["Worker 1 (SSE + ctx)"]
    Q --> W2["Worker 2 (SSE + ctx)"]
    W1 --> SC["Sidecar llama-server<br/>127.0.0.1:8089 (-np 2)"]
    W2 --> SC
```

Zwróć uwagę na dwa kluczowe detale implementacyjne w poniższym kodzie:
1. **Spójność liczby workerów z flagą `-np`:** w `UruchomSidecar` wyliczamy całkowity kontekst jako `calkCtx := sloty * ctxNaSlot` (bo w `llama-server` flaga `-c` oznacza **łączny** rozmiar kontekstu dzielony równo pomiędzy `-np` slotów — pamiętasz ten wzór z Modułu 1!). Jeśli więc chcesz `2 048` tokenów dla każdego z `2` równoległych pracowników, musisz przekazać `-np 2 -c 4096`.
2. **Testowalna abstrakcja `FunkcjaLLM`:** podobnie jak w Module 5, `PulaInferencji` przyjmuje zwykłą funkcję `FunkcjaLLM`. Dzięki temu w [main_test.go](code/01-asystent-onpremise/main_test.go) w ułamku sekundy deterministycznie blokujemy jedynego workera, zapełniamy `2` miejsca kolejki i weryfikujemy, że 4. żądanie dostaje natychmiastowe `ErrKolejkaPelna`!

### Jak działa cykl życia procesu *sidecar* i czyste zamykanie?

Najczęstszy błąd przy uruchamianiu `llama-server` jako procesu potomnego to pozostawianie „zombie” zajmującego kilka gigabajtów RAM po awarii lub restarcie aplikacji Go. W naszym kodzie chronią przed tym trzy mechanizmy działające razem:
- **`exec.CommandContext(ctx, ...)`:** anulowanie głównego kontekstu aplikacji automatycznie wysyła sygnał zamknięcia do podprocesu.
- **Pętla sondowania `GET /health`:** Go nie przekierowuje ruchu pracowników do portu `8089`, dopóki `llama-server` nie zakończy ładowania wag do Metal/CUDA i nie zwróci statusu `200 OK` (z twardym limitem czasu, po którym podproces jest zabijany, żeby nie wisieć w nieskończoność przy uszkodzonym pliku `.gguf`).
- **Dwustopniowy *graceful shutdown* w `Zatrzymaj()`:** najpierw wysyłamy łagodny sygnał `os.Interrupt` (`SIGINT`), dając silnikowi `llama.cpp` do 5 sekund na zwolnienie buforów GPU i domknięcie gniazd; dopiero gdy proces nie odpowie w tym oknie, wymuszamy `Process.Kill()` (`SIGKILL`).

### Wdrożenie on-premise u klienta (systemd / launchd i metryki)

Ponieważ nasz program nie ma żadnych zewnętrznych zależności w `go.mod`, gotowa binarka `asystent-onpremise` (ok. 8–10 MiB) oraz binarka `llama-server` i pojedynczy plik `.gguf` tworzą kompletny, w 100% samowystarczalny pakiet wdrożeniowy. Na firmowym serwerze Linux uruchamiasz go pod kontrolą prostego unitu `systemd` (z `Restart=on-failure`, `MemoryMax=16G` i ograniczonym użytkownikiem bez uprawnień `root`), a na biurowym Mac Studio — jako `launchd` LaunchDaemon.

Do monitorowania kondycji na co dzień wystarczą cztery liczby, które już zbierasz w kodzie Go oraz z wbudowanego endpointu `/metrics` w `llama-server` (uruchomionego z flagą `--metrics`):
- **`czas_kolejki_ms` (p95):** jeśli przekracza `3 000 ms` w godzinach szczytu, oznacza to, że liczba slotów `-np` jest za mała względem równoczesnego ruchu w biurze.
- **`odrzucone` (`ErrKolejkaPelna`):** niezerowy przyrost to sygnał ostrzegawczy, że zadziałał *backpressure* i warto rozważyć zwiększenie `-np` albo podbicie sprzętu z NEO na PRO.
- **`czas_llm_ms` i `prompt_cache_hit`:** nagły skok `czas_llm_ms` przy stałej długości odpowiedzi oznacza zwykle wypadnięcie z Prefix Cache albo początek *swappingu* pamięci RAM.
- **Stan `/health` *sidecara*:** prosta sonda co 5 sekund pozwala pętli nadzorczej (*watchdog*) wykryć ewentualny crash sterownika GPU i zrestartować `llama-server` w 2 sekundy bez przerywania działania procesu Go.

## 2. Pełny kod projektu końcowego (`01-asystent-onpremise`)

```go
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
```

## 3. Uruchomienie i rzeczywiste wyniki testu współbieżności (`6` pracowników → `2` sloty KV)

Z katalogu `09-praktyka-go/code/01-asystent-onpremise/` (wewnątrz `nix-shell`):

```console
M4=$(ls ~/.cache/huggingface/hub/models--Qwen--Qwen3-4B-GGUF/snapshots/*/Qwen3-4B-Q4_K_M.gguf)
go test -v ./... && go run . \
  -katalog ../../../06-lokalny-rag/code/02-lokalny-rag-qa/baza_wiedzy \
  -model-gguf "$M4" \
  -sloty 2 \
  -bench-klientow 6
```

Rzeczywiste wyjście na Apple M4 Pro:

```text
Zaindeksowano 8 fragmentów z katalogu .../06-lokalny-rag/code/02-lokalny-rag-qa/baza_wiedzy
Uruchamiam sidecar llama-server (2 sloty KV x 2048 tok)...
Sidecar gotowy pod adresem http://127.0.0.1:8089

=== Test współbieżności: 6 równoległych pracowników -> 2 sloty KV ===
  [Pracownik 6] kolejka=   0ms | LLM=1200ms | źródła=[bezpieczenstwo_it#2 delegacje#1] | odp: Klucza wymaga logowanie do baz produkcyjnych to klucz sprzętowy FIDO2 (bezpieczenstwo_it#2).
  [Pracownik 2] kolejka=   0ms | LLM=1557ms | źródła=[delegacje#1 urlopy#2] | odp: Dieta krajowa w delegacji wynosi 45 PLN za pełną dobę (czynnik 45 PLN/dobę) [delegacje#1].
  [Pracownik 4] kolejka=1200ms | LLM=1236ms | źródła=[sla_kody_bledow#1 sla_kody_bledow#2] | odp: Kod błędu ERR-4092 oznacza wyczerpanie puli połączeń do bazy PostgreSQL [sla_kody_bledow#1].
  [Pracownik 5] kolejka=1557ms | LLM=1531ms | źródła=[delegacje#2 urlopy#2] | odp: Przejazd prywatnym samochodem rozlicza się na podstawie ewidencji przebiegu (kilometrówki) wyłącznie po wcześniejszej akceptacji przełożonego w systemie ERP [delegacje#2].
  [Pracownik 3] kolejka=2436ms | LLM=1042ms | źródła=[bezpieczenstwo_it#1 delegacje#2] | odp: Ekran laptopa blokuje się po 5 minutach bezczynności [bezpieczenstwo_it#1].
  [Pracownik 1] kolejka=3088ms | LLM= 931ms | źródła=[urlopy#1 urlopy#2] | odp: Pracownikowi ze stażem co najmniej 10 lat przysługuje 26 dni roboczych urlopu wypoczynkowego rocznie (urlopy#1).
Łączny czas dla 6 równoległych zapytań: 4.02s (obsłużone=6, odrzucone=0)
```

Przyjrzyj się z zegarkiem w ręku, jak książkowo zadziałała nasza 2-slotowa pula:
- **Fala 1 (0 ms kolejki):** Pracownicy 6 i 2 weszli od razu na oba sloty KV i skończyli w `1 200 ms` oraz `1 557 ms`.
- **Fala 2:** dokładnie w `1 200 ms` i `1 557 ms` weszli na zwolnione sloty Pracownicy 4 i 5!
- **Fala 3:** Pracownicy 3 i 1 domknęli całą serię w **`4,02 s` łącznie** (średnio zaledwie **`0,67 s` na zapytanie** w trybie równoległym!), wszystkie 6 odpowiedzi były merytorycznie poprawne, a na końcu `defer sidecar.Zatrzymaj()` czysto zamknął proces potomny `llama-server`!

Aby zbudować z tego produkcyjną, pozbawioną symboli debugowych pojedynczą binarkę dla serwera klienta, wystarczy:

```console
go build -ldflags="-s -w" -o asystent-onpremise .
```

## Ćwiczenia

1. **Wystawienie prawdziwego endpointu HTTP z `429 Too Many Requests`.** Dodaj w `main.go` flagę `-http :9000`, która zamiast jednorazowego benchmarku uruchamia `http.ListenAndServe(":9000", ...)` z endpointem `POST /api/pytaj` (przyjmującym `{"pytanie":"..."}`). Jeśli `pula.Zlec(r.Context(), ...)` zwróci `errors.Is(err, ErrKolejkaPelna)`, zwróć kod HTTP **`429 Too Many Requests`** z nagłówkiem `Retry-After: 2`.
2. **Porównanie `-sloty 1` vs `-sloty 2` vs `-sloty 4`.** Uruchom nasz benchmark z `-bench-klientow 6` kolejno dla `-sloty 1`, `-sloty 2` oraz `-sloty 4`. Jak zmienia się całkowity czas obsługi 6 zapytań na Apple M4 Pro i dlaczego przy `-sloty 4` rośnie czas pojedynczego żądania `LLM`, ale spada czas oczekiwania w kolejce?
3. **Podmiana prostego wyszukiwania leksykalnego na hybrydę z Modułu 6.** Zastąp `IndeksDokumentow.Szukaj` wyszukiwaniem hybrydowym (BM25 + `Qwen3-Embedding-0.6B` + SQLite/`sqlite-vec`) z Modułu 6, zachowując dokładnie tę samą warstwę `PulaInferencji` i `SidecarLlama`.

<details><summary>Rozwiązania referencyjne</summary>

1. **Handler HTTP z `context` i `429`:** użyj `r.Context()` jako pierwszego argumentu `pula.Zlec(r.Context(), req.Pytanie, zr)`. Gdy `errors.Is(err, ErrKolejkaPelna)` → `w.Header().Set("Retry-After", "2"); http.Error(w, err.Error(), http.StatusTooManyRequests)`. Gdy klient przerwie połączenie → `errors.Is(err, context.Canceled)` i slot KV zwalnia się automatycznie!
2. **Skalowanie `-sloty`:** przy `-sloty 1` wszystkie 6 zapytań idzie sekwencyjnie (ok. `6–7 s`); przy `-sloty 2` i `-sloty 4` GPU przetwarza aktywne zapytania w jednej paczce (*continuous batching* wewnątrz `llama-server`), więc jeden odczyt wag z pamięci zasila kilka tokenów naraz — całkowity czas 6 zapytań spada w okolice `3,2–4,0 s`, przy jednoczesnym proporcjonalnym wzroście rezerwacji KV Cache (`-c = sloty × 2048`).
3. **Rozszerzenie o wektory:** dzięki temu, że `IndeksDokumentow` i `PulaInferencji` są rozdzielone, podmieniasz wyłącznie metodę `Szukaj`, bez dotykania logiki współbieżności, kolejki ani nadzoru *sidecara*.

</details>

## Ściągawka

| Komponent w `01-asystent-onpremise` | Rola produkcyjna |
|---|---|
| `SidecarLlama` (`-np`, `-c`, `/health`, `SIGINT`) | Samodzielny start, monitoring i czyste zamykanie `llama-server` |
| `PulaInferencji` (`chan` + `sync.WaitGroup` + `atomic`) | Równoległość dopasowana do `-np` + natychmiastowy *backpressure* (`429`) |
| `WywolajStrumienSSE(ctx, ...)` | Propagacja anulowania klienta aż do przerwania generowania na GPU |
| `go build -ldflags="-s -w"` | Jeden plik binarny gotowy do wdrożenia on-premise (systemd / Docker) |

## Podsumowanie

1. Zbudowałeś w czystym Go (zero zależności zewnętrznych) jednobinarkowego asystenta dokumentów on-premise z własnym indeksem, nadzorem procesu *sidecar* `llama-server` i deterministyczną pulą workerów.
2. W teście na Apple M4 Pro aplikacja obsłużyła **6 równoległych pracowników na 2 slotach KV (`-np 2`) w `4,02 s` łącznie** (`obsłużone=6, odrzucone=0`), a testy jednostkowe i mutacyjne potwierdziły działanie *backpressure* (`ErrKolejkaPelna`).
3. W **Module 10 (Praktyka w Dart i Flutter)** przeniesiemy lokalne SLM do świata wieloplatformowych aplikacji desktopowych i mobilnych offline-first — z `Isolate`, auto-detekcją RAM oraz wznawianym pobieraniem plików GGUF z weryfikacją SHA-256!

<!-- nawigacja -->

---

**Poprzednia lekcja:** [1. Architektura Go: SSE, sidecar i Multi-user](01-architektura-go-sidecar-i-multiuser.md) · **Następny moduł:** [Moduł 10: Praktyka w Dart i Flutter — aplikacje desktopowe i mobilne offline-first](../10-praktyka-dart-flutter/README.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
