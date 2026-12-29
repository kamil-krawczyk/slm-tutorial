// plik: 03-serwer-tts-go/main_test.go
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

type atrapaSyntezatora struct {
	wywolania atomic.Int32
	opoznienie time.Duration
}

func (a *atrapaSyntezatora) SyntezujZdanie(ctx context.Context, req ZadanieMowy) (WynikSyntezy, error) {
	if a.opoznienie > 0 {
		select {
		case <-time.After(a.opoznienie):
		case <-ctx.Done():
			return WynikSyntezy{}, ctx.Err()
		}
	}
	a.wywolania.Add(1)
	// Zwracamy minimalny, poprawny bufor PCM 16-bit mono 24 kHz (480 bajtów = 10 ms ciszy).
	return WynikSyntezy{
		Wav:        zbudujWAV(24000, 1, 16, make([]byte, 480)),
		ModelUzyty: WybierzDomyslnyModelDlaJezyka(req.LangCode),
	}, nil
}

func TestPodzielNaZdaniaChroniSkroty(t *testing.T) {
	wej := "Uruchamiamy lokalny model, np. Qwen3-TTS 0.6B! Czy działa offline? Tak."
	zdania := PodzielNaZdania(wej)
	if len(zdania) != 3 {
		t.Fatalf("oczekiwano 3 zdań, otrzymano %d: %#v", len(zdania), zdania)
	}
	if zdania[0] != "Uruchamiamy lokalny model, np. Qwen3-TTS 0.6B!" {
		t.Errorf("skrót 'np.' przeciął pierwsze zdanie: %q", zdania[0])
	}
}

func TestPolaczWAVICacheOrazStreaming(t *testing.T) {
	atrapa := &atrapaSyntezatora{}
	srv, err := NowySerwerTTS(atrapa, t.TempDir(), 1)
	if err != nil {
		t.Fatalf("NowySerwerTTS: %v", err)
	}
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()

	cialo := `{"input":"Pierwsze zdanie. Drugie zdanie.","voice":"Ryan"}`

	// 1. Wywołanie OpenAI-compatible /v1/audio/speech (2 zdania -> 2 wywołania backendu, 1 sklejony WAV)
	resp, err := http.Post(ts.URL+"/v1/audio/speech", "application/json", bytes.NewBufferString(cialo))
	if err != nil {
		t.Fatalf("POST /v1/audio/speech: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("oczekiwano 200, otrzymano %d", resp.StatusCode)
	}
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(resp.Body); err != nil {
		t.Fatalf("odczyt WAV: %v", err)
	}
	sr, ch, bps, pcm, err := wyciagnijPCM(buf.Bytes())
	if err != nil {
		t.Fatalf("sklejony WAV jest niepoprawny: %v", err)
	}
	if sr != 24000 || ch != 1 || bps != 16 || len(pcm) != 960 {
		t.Fatalf("nieoczekiwane parametry sklejonego WAV: %dHz/%dch/%dbit len=%d", sr, ch, bps, len(pcm))
	}
	if got := atrapa.wywolania.Load(); got != 2 {
		t.Fatalf("oczekiwano 2 wywołań backendu przed cache, było %d", got)
	}

	// 2. Powtórne wywołanie przez /v1/audio/stream musi w 100% trafić w cache dyskowy (0 nowych wywołań!)
	resp2, err := http.Post(ts.URL+"/v1/audio/stream", "application/json", bytes.NewBufferString(cialo))
	if err != nil {
		t.Fatalf("POST /v1/audio/stream: %v", err)
	}
	defer resp2.Body.Close()
	skaner := bufio.NewScanner(resp2.Body)
	pakiety := 0
	for skaner.Scan() {
		var p PakietStrumienia
		if err := json.Unmarshal(skaner.Bytes(), &p); err != nil {
			t.Fatalf("błąd NDJSON: %v", err)
		}
		if !p.ZCache {
			t.Errorf("pakiet #%d powinien pochodzić z cache", p.Indeks)
		}
		pakiety++
	}
	if pakiety != 2 {
		t.Fatalf("oczekiwano 2 pakietów NDJSON, było %d", pakiety)
	}
	if got := atrapa.wywolania.Load(); got != 2 {
		t.Fatalf("cache nie zadziałał: liczba wywołań wzrosła do %d", got)
	}
}

func TestAnulowanieBargeInIRoutingJezykowy(t *testing.T) {
	if got := WybierzDomyslnyModelDlaJezyka("pl"); got != "chatterbox-v3-pl" {
		t.Errorf("dla 'pl' oczekiwano chatterbox-v3-pl, otrzymano %s", got)
	}
	if got := WybierzDomyslnyModelDlaJezyka("english"); got != "qwen3-tts-0.6b" {
		t.Errorf("dla 'english' oczekiwano qwen3-tts-0.6b, otrzymano %s", got)
	}
	if KluczCache("m", "meski", "", "pl", "", 1.0, "Ala") == KluczCache("m", "zenski", "", "pl", "", 1.0, "Ala") {
		t.Errorf("różne głosy (meski vs zenski) muszą dawać różne klucze cache")
	}

	atrapa := &atrapaSyntezatora{opoznienie: 200 * time.Millisecond}
	srv, err := NowySerwerTTS(atrapa, t.TempDir(), 1)
	if err != nil {
		t.Fatalf("NowySerwerTTS: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	_, _, _, err = srv.syntezujZCache(ctx, ZadanieMowy{Input: "Długie zdanie", Voice: "Ryan", LangCode: "pl"})
	if err == nil {
		t.Fatalf("oczekiwano przerwania przez context deadline (barge-in)")
	}
}
