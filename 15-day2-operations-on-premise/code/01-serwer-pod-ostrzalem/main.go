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
