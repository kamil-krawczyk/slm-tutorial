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
