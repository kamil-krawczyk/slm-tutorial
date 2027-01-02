---
id: slm-17-01
title: Pomiar pod obciążeniem (p50/p95/p99), kolejki, degradacja i metryki Prometheus
difficulty: Zaawansowany
section: Faza B2B — Bezpieczeństwo i utrzymanie on-premise
prerequisites:
  - ../09-praktyka-go/01-architektura-go-sidecar-i-multiuser.md
  - ../14-supply-chain-i-governance-modeli/02-promocja-rollback-i-airgap.md
---

# 1. Pomiar pod obciążeniem (p50/p95/p99), kolejki, degradacja i metryki Prometheus

## Informacje o module

- **Poziom trudności:** Zaawansowany.
- **Wymagania wstępne:** [Moduł 9: Praktyka w Go](../09-praktyka-go/README.md) oraz [Moduł 14: Supply-chain i governance modeli](../14-supply-chain-i-governance-modeli/README.md). Nie musisz znać Prometheusa ani Grafany — generujemy czysty, tekstowy format metryk `/metrics` w standardowej bibliotece Go.
- **Cele nauki:** Po tej lekcji potrafisz:
  1. Zmierzyć realne zachowanie lokalnego `llama-server` pod obciążeniem `1, 10, 25, 50` równoległych użytkowników i odczytać percentyle **p50 / p95 / p99** dla **TTFT** i **tok/s**.
  2. Zbudować w Go bramę kontroli przyjęć (*admission control*) z limitem kolejki, polityką degradacji (`X-SLM-Degraded: 1`) oraz bezpiecznym odrzucaniem nadmiarowego ruchu (`HTTP 429` + `Retry-After`) chroniącym przed OOM.
  3. Wystawić metryki długości kolejki i odrzucenia w formacie **Prometheus** bez wycieku treści zapytań użytkownika.

---

Serwer SLM, który na biurku programisty odpowiada jednemu użytkownikowi w `63 ms`, zachowuje się zupełnie inaczej o 9:00 rano w poniedziałek, gdy pięćdziesięciu pracowników otwiera aplikację w tej samej minucie. Średnia arytmetyczna czasu odpowiedzi kłamie, bo ukrywa ogon opóźnień: jeśli 45 osób czeka 1 sekundę, a 5 osób czeka 12 sekund, średnia wygląda znośnie, ale co dziesiąty użytkownik widzi zawieszony ekran.

W tej lekcji budujemy narzędzie **„Serwer pod ostrzałem”** (`code/01-serwer-pod-ostrzalem/`), uruchamiamy prawdziwy test obciążeniowy na lokalnym `llama-server` i nakładamy na serwer bramę *admission control* z degradacją i metrykami Prometheus.

## 1. Percentyle p50/p95/p99 pod obciążeniem — prawdziwe pomiary

Uruchomiliśmy `llama-server` (`1.1.1`) z modelem `Qwen3-4B-Q4_K_M.gguf` (Apache 2.0, `-c 4096 -np 4 -ngl 99`) na maszynie Apple M4 Pro (48 GiB RAM), a następnie wysłaliśmy z naszego generatora w Go kolejno `1`, `10`, `25` oraz `50` równoległych zapytań strumieniowych SSE (po rozgrzewce, limit `max_tokens=24`, krótki prompt systemowy + pytanie po polsku):

| Równolegli użytkownicy | Udane / błędy | TTFT `p50` | TTFT `p95` | TTFT `p99` | `tok/s` `p50` | `tok/s` `p95` |
|---:|---:|---:|---:|---:|---:|---:|
| `1` | `1 / 0` | `63,6 ms` | `63,6 ms` | `63,6 ms` | `79,3` | `79,3` |
| `10` | `10 / 0` | `806,5 ms` | `1323,5 ms` | `1323,5 ms` | `47,2` | `54,4` |
| `25` | `25 / 0` | `1638,4 ms` | `2681,0 ms` | `3132,5 ms` | `48,6` | `48,8` |
| `50` | `50 / 0` | `3192,1 ms` | `5776,3 ms` | `6261,1 ms` | `48,0` | `49,3` |

Te liczby pokazują trzy fundamentalne zjawiska operacyjne, które trzeba policzyć przed podpisaniem SLA z klientem:
1. **Prędkość generowania (`tok/s`) spada po nasyceniu 4 slotów KV** (z `79,3 tok/s` przy 1 użytkowniku do stabilnych `~48 tok/s` przy 10–50 użytkownikach), ponieważ pamięć GPU obsługuje teraz 4 równoległe dekodowania jednocześnie i dzieli między nie przepustowość pamięci (Moduł 2).
2. **TTFT rośnie liniowo z długością kolejki:** przy 50 równoległych zapytaniach na 4 sloty KV ostatnie zapytania czekają w kolejce ponad **6,2 sekundy** (`p99 = 6261,1 ms`) jeszcze przed wygenerowaniem pierwszego tokenu! Przy dłuższej odpowiedzi (np. `256` tokenów zamiast `24`, czyli ok. `5,3 s` na slot) czas oczekiwania dla 50. użytkownika urósłby do około `(50 / 4) × 5,3 s ≈ 66 sekund` — czyli powyżej typowego timeoutu HTTP.
3. **Średnia ukrywa ogon p99:** przy 25 użytkownikach mediana (`p50 = 1,64 s`) wygląda bardzo dobrze, ale najwolniejsze 1% zapytań (`p99 = 3,13 s`) czeka niemal dwa razy dłużej. Dlatego w umowach i alertach Day-2 zawsze monitorujemy `p95` i `p99`, a nie średnią.

Warto też zwrócić uwagę na metodę liczenia percentyli w `PoliczPercentyle`: dla próbek produkcyjnych o małej lub średniej liczebności (np. 10–50 równoległych zapytań) stosujemy **metodę najbliższej rangi** (`ceil(p * N) - 1`). Nie wymyśla ona pośrednich wartości przez interpolację, lecz wskazuje dokładnie najgorszy realny pomiar w danym progu. Przykładowo dla 25 posortowanych pomiarów próg `p95` to indeks `ceil(0,95 × 25) - 1 = 24 - 1 = 23` (przedostatni najwolniejszy wynik).

## 2. Kontrola przyjęć (*admission control*), degradacja i `HTTP 429`

Jeśli na serwer z 4 slotami KV wpuścisz bez limitu 500 zapytań, klienci zaczną zrywać połączenia po timeoutach, a serwer będzie marnował moc GPU na generowanie odpowiedzi, których nikt już nie czyta — albo przekroczy limit pamięci procesów HTTP. Zjawisko to nazywamy **kaskadowym zapchaniem kolejki**: przepustowość użyteczna spada do zera, mimo że GPU pracuje na 100%.

Rozwiązaniem jest `BramaObciazenia` w Go postawiona bezpośrednio przed `llama-server`:

```mermaid
flowchart LR
    REQ["Żądanie HTTP"] --> Q{"wKolejce > limitKolejki?"}
    Q -->|"Tak"| R429["HTTP 429 + Retry-After"]
    Q -->|"Nie"| DEG{"wKolejce ≥ progDegradacji?"}
    DEG -->|"Tak"| D1["Nagłówek X-SLM-Degraded: 1<br/>(krótszy kontekst / mniejszy model)"]
    DEG -->|"Nie"| D0["Tryb pełny"]
    D1 --> SLOT["Semafor slotów KV (-np)"]
    D0 --> SLOT
    SLOT --> LLAMA["Lokalny llama-server"]
```

Brama działa na trzech prostych, atomowych parametrach dobranych do sprzętu:
- **`slotyKV` (`-np` w `llama-server`):** twardy semafor (kanał buforowany `chan struct{}` w Go) przepuszczający do sidecara maksymalnie tyle żądań naraz, ile slotów KV zarezerwowano w pamięci.
- **`progDegradacji`:** gdy liczba oczekujących przekracza ten próg (np. `8`), aplikacja przełącza się w **tryb kontrolowanej degradacji** (nagłówek `X-SLM-Degraded: 1`) — może skrócić kontekst RAG z 5 fragmentów do 2, obniżyć `max_tokens` albo skierować prostsze zapytania na szybszy model klasy **NEO**, aby szybciej rozładować zator.
- **`limitKolejki`:** po osiągnięciu twardego limitu (np. `16`) brama natychmiast odrzuca nadmiarowe żądania kodem **`HTTP 429 Too Many Requests`** z nagłówkiem `Retry-After` (w sekundach) i podbija licznik `slm_requests_rejected_429_total`.

## 3. Metryki Prometheus bez wycieku danych użytkownika

W środowiskach on-premise monitoring nigdy nie może logować treści promptów ani odpowiedzi modelu, bo zamieniłby serwer metryk (Prometheus/Grafana) w niekontrolowaną bazę danych osobowych. Nasza metoda `MetrykiPrometheus()` wystawia wyłącznie bezosobowe liczniki i wskaźniki (*gauges*) w czystym formacie tekstowym `text/plain; version=0.0.4`:
- `slm_queue_depth` — bieżąca liczba żądań w bramie (alarm, gdy utrzymuje się blisko `progDegradacji`),
- `slm_requests_accepted_total` — suma przyjętych żądań,
- `slm_requests_degraded_total` — ile żądań obsłużono w trybie zdegradowanym (sygnał, że firma potrzebuje większego sprzętu lub dodatkowego węzła),
- `slm_requests_rejected_429_total` — ile żądań odrzucono, chroniąc serwer przed OOM i timeoutami.

> **Pułapka:** Nie ustawiaj w `llama-server` flagi `-np 32` na komputerze z `8 GB` lub `16 GB` RAM w nadziei, że obsłuży 32 osoby naraz. Pamięć KV Cache rośnie proporcjonalnie do liczby slotów i długości kontekstu (`-c`). Lepiej uruchomić `4` stabilne sloty z przewidywalnym zużyciem RAM i kontrolować kolejkę po stronie aplikacji (w naszym przykładzie przez `BramaObciazenia`), niż doprowadzić do swapa na dysk SSD, który spowalnia wszystkich użytkowników dziesięciokrotnie.

> **W produkcji:** Zawsze wykonaj co najmniej jedno zapytanie rozgrzewkowe (*warmup*) przed rozpoczęciem właściwego pomiaru obciążeniowego, aby wyeliminować jednorazowy koszt kompilacji shaderów Metal i wczytania stron wag do pamięci fizycznej. W przeciwnym razie pierwszy pomiar zafałszuje `p99`.

## 4. Kompletny kod i weryfikacja

<details>
<summary>Pełny kod: <code>01-serwer-pod-ostrzalem/go.mod</code>, <code>main.go</code> i <code>main_test.go</code></summary>

```go
// plik: 01-serwer-pod-ostrzalem/go.mod
module serwer_pod_ostrzalem

go 1.24
```

```go
// plik: 01-serwer-pod-ostrzalem/main.go
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Percentyle przechowuje p50, p95 i p99 wyliczone z posortowanej probki.
type Percentyle struct {
	P50 float64
	P95 float64
	P99 float64
}

// PoliczPercentyle wyznacza p50, p95 i p99 metoda najblizszej rangi (bez ekstrapolacji).
func PoliczPercentyle(probki []float64) Percentyle {
	if len(probki) == 0 {
		return Percentyle{}
	}
	kopia := append([]float64(nil), probki...)
	sort.Float64s(kopia)
	at := func(p float64) float64 {
		idx := int(math.Ceil(p*float64(len(kopia)))) - 1
		if idx < 0 {
			idx = 0
		}
		if idx >= len(kopia) {
			idx = len(kopia) - 1
		}
		return kopia[idx]
	}
	return Percentyle{P50: at(0.50), P95: at(0.95), P99: at(0.99)}
}

// BramaObciazenia realizuje admission control, limit kolejki, degradacje kontekstu,
// kod HTTP 429 z Retry-After oraz metryki w formacie Prometheus (bez danych uzytkownika).
type BramaObciazenia struct {
	sloty          chan struct{}
	limitKolejki   int32
	wKolejce       atomic.Int32
	przyjete       atomic.Int64
	odrzucone429   atomic.Int64
	zdegradowane   atomic.Int64
	retryAfterSek  int
	progDegradacji int32
}

// NowaBramaObciazenia tworzy kontrole przyjec dla okreslonej liczby slotow KV i limitu kolejki.
func NowaBramaObciazenia(liczbaSlotow, limitKolejki, progDegradacji, retryAfterSek int) *BramaObciazenia {
	return &BramaObciazenia{
		sloty:          make(chan struct{}, liczbaSlotow),
		limitKolejki:   int32(limitKolejki),
		retryAfterSek:  retryAfterSek,
		progDegradacji: int32(progDegradacji),
	}
}

// Obsluz chroni backend przed przeciazeniem i OOM. Przy przekroczeniu limitu kolejki zwraca 429 + Retry-After.
// Gdy kolejka przekroczy progDegradacji, przekazuje w naglowku X-SLM-Degraded=1 sygnal do skrocenia kontekstu.
func (b *BramaObciazenia) Obsluz(praca func(ctx context.Context, zdegradowane bool) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		aktualna := b.wKolejce.Add(1)
		defer b.wKolejce.Add(-1)

		if aktualna > b.limitKolejki {
			b.odrzucone429.Add(1)
			w.Header().Set("Retry-After", fmt.Sprintf("%d", b.retryAfterSek))
			http.Error(w, "serwer przeciazony — sprobuj ponownie pozniej", http.StatusTooManyRequests)
			return
		}

		zdegradowane := aktualna >= b.progDegradacji
		if zdegradowane {
			b.zdegradowane.Add(1)
			w.Header().Set("X-SLM-Degraded", "1")
		}

		select {
		case b.sloty <- struct{}{}:
			defer func() { <-b.sloty }()
		case <-r.Context().Done():
			http.Error(w, "klient przerwal zapytanie", http.StatusRequestTimeout)
			return
		}

		b.przyjete.Add(1)
		if err := praca(r.Context(), zdegradowane); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}
}

// MetrykiPrometheus zwraca tekst w formacie Prometheus Exposition Format (zero PII!).
func (b *BramaObciazenia) MetrykiPrometheus() string {
	var sb strings.Builder
	sb.WriteString("# HELP slm_queue_depth Aktualna liczba zapytan oczekujacych w kolejce\n")
	sb.WriteString("# TYPE slm_queue_depth gauge\n")
	fmt.Fprintf(&sb, "slm_queue_depth %d\n", b.wKolejce.Load())
	sb.WriteString("# HELP slm_requests_accepted_total Liczba przyjetych zapytan\n")
	sb.WriteString("# TYPE slm_requests_accepted_total counter\n")
	fmt.Fprintf(&sb, "slm_requests_accepted_total %d\n", b.przyjete.Load())
	sb.WriteString("# HELP slm_requests_rejected_429_total Liczba odrzucen HTTP 429\n")
	sb.WriteString("# TYPE slm_requests_rejected_429_total counter\n")
	fmt.Fprintf(&sb, "slm_requests_rejected_429_total %d\n", b.odrzucone429.Load())
	sb.WriteString("# HELP slm_requests_degraded_total Liczba zapytan obsluzonych w trybie zdegradowanym\n")
	sb.WriteString("# TYPE slm_requests_degraded_total counter\n")
	fmt.Fprintf(&sb, "slm_requests_degraded_total %d\n", b.zdegradowane.Load())
	return sb.String()
}

// WynikProbySSE zawiera zmierzony czas TTFT (ms) oraz predkosc generowania (tok/s).
type WynikProbySSE struct {
	TTFTMs float64
	TokNaS float64
	Tokeny int
}

// ZmierzZapytanieSSE wysyla strumieniowe zapytanie do lokalnego llama-server i mierzy TTFT oraz tok/s.
func ZmierzZapytanieSSE(ctx context.Context, baseURL, model string, maxTokens int) (WynikProbySSE, error) {
	payload := map[string]any{
		"model":       model,
		"stream":      true,
		"temperature": 0.0,
		"seed":        42,
		"max_tokens":  maxTokens,
		"messages": []map[string]string{
			{"role": "system", "content": "Odpowiadaj zwiezle po polsku."},
			{"role": "user", "content": "/no_think\nWymien 3 zasady bezpieczenstwa hasel w firmie."},
		},
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return WynikProbySSE{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	start := time.Now()
	resp, err := (&http.Client{Timeout: 120 * time.Second}).Do(req)
	if err != nil {
		return WynikProbySSE{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return WynikProbySSE{}, fmt.Errorf("status %d", resp.StatusCode)
	}

	var pierwszyToken time.Time
	tokeny := 0
	skaner := bufio.NewScanner(resp.Body)
	for skaner.Scan() {
		linia := skaner.Text()
		if !strings.HasPrefix(linia, "data: ") {
			continue
		}
		dane := strings.TrimPrefix(linia, "data: ")
		if dane == "[DONE]" {
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if json.Unmarshal([]byte(dane), &chunk) == nil && len(chunk.Choices) > 0 && chunk.Choices[0].Delta.Content != "" {
			if pierwszyToken.IsZero() {
				pierwszyToken = time.Now()
			}
			tokeny++
		}
	}
	if pierwszyToken.IsZero() {
		pierwszyToken = time.Now()
	}
	koniec := time.Now()
	ttftMs := float64(pierwszyToken.Sub(start).Microseconds()) / 1000.0
	czasGen := koniec.Sub(pierwszyToken).Seconds()
	tokNaS := 0.0
	if czasGen > 0 && tokeny > 1 {
		tokNaS = float64(tokeny-1) / czasGen
	}
	return WynikProbySSE{TTFTMs: ttftMs, TokNaS: tokNaS, Tokeny: tokeny}, nil
}

func uruchomObciazenie(baseURL, model string, rownolegli, maxTokens int) {
	// Rozgrzewka: 1 zapytanie przed wlasciwym pomiarem.
	if _, err := ZmierzZapytanieSSE(context.Background(), baseURL, model, maxTokens); err != nil {
		fmt.Fprintf(os.Stderr, "Ostrzezenie: blad rozgrzewki SSE: %v\n", err)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	var ttft, tps []float64
	bledy := 0

	for i := 0; i < rownolegli; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w, err := ZmierzZapytanieSSE(context.Background(), baseURL, model, maxTokens)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				bledy++
				return
			}
			ttft = append(ttft, w.TTFTMs)
			tps = append(tps, w.TokNaS)
		}()
	}
	wg.Wait()

	pTTFT := PoliczPercentyle(ttft)
	pTPS := PoliczPercentyle(tps)
	fmt.Printf("Rownolegli=%2d | udane=%2d bledy=%d | TTFT(ms) p50=%.1f p95=%.1f p99=%.1f | tok/s p50=%.1f p95=%.1f\n",
		rownolegli, len(ttft), bledy, pTTFT.P50, pTTFT.P95, pTTFT.P99, pTPS.P50, pTPS.P95)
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
	urlFlag := flag.String("url", "", "Adres lokalnego llama-server (np. http://127.0.0.1:18083)")
	modelFlag := flag.String("model", domyslnyModelDualTier("Qwen3-4B-Q4_K_M.gguf", "Qwen3-14B-Q4_K_M.gguf"), "Nazwa modelu (SLM_PROFILE/SLM_MODEL)")
	poziomyFlag := flag.String("poziomy", "1,10,25", "Lista poziomow rownoleglosci po przecinku")
	maxTok := flag.Int("max-tokens", 32, "Limit tokenow odpowiedzi")
	flag.Parse()

	if *urlFlag == "" {
		b := NowaBramaObciazenia(4, 16, 8, 5)
		fmt.Print(b.MetrykiPrometheus())
		return
	}

	for _, czesc := range strings.Split(*poziomyFlag, ",") {
		var n int
		if _, err := fmt.Sscanf(strings.TrimSpace(czesc), "%d", &n); err == nil && n > 0 {
			uruchomObciazenie(*urlFlag, *modelFlag, n, *maxTok)
		}
	}
	_ = os.Stdout.Sync()
}
```

```go
// plik: 01-serwer-pod-ostrzalem/main_test.go
package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPoliczPercentyle(t *testing.T) {
	probki := []float64{10, 20, 30, 40, 50, 60, 70, 80, 90, 100}
	p := PoliczPercentyle(probki)
	if p.P50 != 50 || p.P95 != 100 || p.P99 != 100 {
		t.Fatalf("niepoprawne percentyle: %+v", p)
	}
}

func TestBramaObciazeniaZwraca429IRetryAfterPrzyWysyceniu(t *testing.T) {
	// 1 slot wykonawczy, limit kolejki 2, prog degradacji 2, Retry-After: 5 s.
	brama := NowaBramaObciazenia(1, 2, 2, 5)
	blokada := make(chan struct{})
	handler := brama.Obsluz(func(ctx context.Context, zdegradowane bool) error {
		<-blokada
		return nil
	})

	srv := httptest.NewServer(handler)
	defer srv.Close()

	// Wysylamy 6 rownoleglych zapytan: 2 wejda do kolejki/slotu, pozostale 4 musza dostac 429!
	var wg sync.WaitGroup
	var mu sync.Mutex
	kody := make(map[int]int)
	widzianoRetryAfter := false

	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := http.Get(srv.URL)
			if err != nil {
				return
			}
			defer resp.Body.Close()
			mu.Lock()
			kody[resp.StatusCode]++
			if resp.StatusCode == http.StatusTooManyRequests && resp.Header.Get("Retry-After") == "5" {
				widzianoRetryAfter = true
			}
			mu.Unlock()
		}()
	}

	// Dajemy chwile na wysycenie kolejki, po czym odblokowujemy pracujace sloty.
	time.Sleep(80 * time.Millisecond)
	close(blokada)
	wg.Wait()

	if kody[http.StatusTooManyRequests] == 0 {
		t.Fatalf("oczekiwano odrzucen HTTP 429 przy wysyceniu kolejki, kody=%v", kody)
	}
	if !widzianoRetryAfter {
		t.Fatal("odpowiedz 429 musi zawierac naglowek Retry-After")
	}

	metryki := brama.MetrykiPrometheus()
	if !strings.Contains(metryki, "slm_requests_rejected_429_total") {
		t.Fatalf("brak metryki odrzucen Prometheus: %s", metryki)
	}
}
```

</details>

## Ćwiczenia

1. **Test mutacyjny limitu kolejki:** Wyłącz warunek `if aktualna > b.limitKolejki` w `code/01-serwer-pod-ostrzalem/main.go` i uruchom `go test -v ./...`. Potwierdź, że `TestBramaObciazeniaZwraca429IRetryAfterPrzyWysyceniu` pada (wszystkie 6 zapytań dostaje `200` zamiast `429`), a następnie cofnij zmianę.
2. **Dobór limitu kolejki do SLO:** Na podstawie tabeli pomiarowej z sekcji 1 (gdzie przy `25` równoległych użytkownikach `TTFT p95` sięga `2681 ms`, a przy `10` wynosi `1323,5 ms`) jaki `limitKolejki` ustawisz dla SLO `p95 TTFT ≤ 1500 ms`?

<details>
<summary>Rozwiązania referencyjne</summary>

1. Po wyłączeniu warunku limitu wszystkie 6 równoległych zapytań czeka w kolejce i zwraca `HTTP 200`, co natychmiast wyłapuje test (`oczekiwano odrzucen HTTP 429 przy wysyceniu kolejki, kody=map[200:6]`).
2. Dla SLO `p95 TTFT ≤ 1500 ms` na tym sprzęcie (`4` sloty KV, `Qwen3-4B`) bezpieczny `limitKolejki` to **`10–12` zapytań** (przy `10` mamy `1323,5 ms`, a powyżej 12 ogon przekracza 1,5 s). Wszystko ponad ten próg powinno dostać `429 + Retry-After`, zamiast degradować jakość wszystkich 50 użytkowników naraz.

</details>

## Ściągawka

| Metryka / mechanizm | Co mierzy lub chroni | Próg / zasada |
|---|---|---|
| `TTFT p95 / p99` | Ogon czasu oczekiwania na 1. token | Zawsze mierz pod realną równoległością (`1/10/25/50`) |
| `BramaObciazenia` | Ochrona przed OOM i zamrożeniem | `HTTP 429` + `Retry-After` powyżej `limitKolejki` |
| `X-SLM-Degraded: 1` | Kontrolowana degradacja | Skrócenie kontekstu lub przełączenie na model NEO |
| `/metrics` (Prometheus) | Obserwowalność bez PII | Wyłącznie liczniki i głębokość kolejki, zero promptów |

## Podsumowanie

1. Na lokalnym `llama-server` (`-np 4`) zwiększenie równoległości z `1` do `50` użytkowników podnosi `TTFT p99` niemal **100-krotnie** (`63,6 ms → 6261,1 ms`) przy stabilnym `~48 tok/s`.
2. Brama *admission control* z twardym limitem kolejki i kodem `429 + Retry-After` chroni serwer przed kaskadowymi timeoutami i OOM.
3. Metryki Prometheus bez treści promptów pozwalają monitorować serwer on-premise bez naruszania prywatności danych klienta.

---

**Poprzednia lekcja:** [Moduł 14, Lekcja 3: Bezpieczeństwo formatów, Red-Teaming, Push-Based Air-Gap i Dioda Danych](../14-supply-chain-i-governance-modeli/03-bezpieczenstwo-formatow-redteam-push-airgap-i-dioda-danych.md) · **Następna lekcja:** [2. Awarie zasobowe, backup i odtwarzanie indeksu, runbook oraz SLO](02-awarie-backup-monitoring-i-slo.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
