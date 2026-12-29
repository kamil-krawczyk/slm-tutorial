// plik: 03-serwer-tts-go/main.go
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ZadanieMowy odpowiada kontraktowi OpenAI POST /v1/audio/speech (z opcjonalnym stylem, językiem i próbką głosu).
type ZadanieMowy struct {
	Model        string  `json:"model"`
	Input        string  `json:"input"`
	Voice        string  `json:"voice"`
	Instructions string  `json:"instructions,omitempty"`
	LangCode     string  `json:"lang_code,omitempty"`
	RefAudio     string  `json:"ref_audio,omitempty"`
	Speed        float64 `json:"speed,omitempty"`
	NormalizePL  bool    `json:"normalize_pl,omitempty"`
}

// PakietStrumienia to jeden rekord NDJSON zwracany przez POST /v1/audio/stream (zdanie po zdaniu).
type PakietStrumienia struct {
	Indeks     int    `json:"indeks"`
	Liczba     int    `json:"liczba"`
	Zdanie     string `json:"zdanie"`
	ModelUzyty string `json:"model_uzyty"`
	WavBase64  string `json:"wav_base64"`
	ZCache     bool   `json:"z_cache"`
	CzasMs     int64  `json:"czas_ms"`
}

// WynikSyntezy przenosi wygenerowane bajty WAV oraz nazwę modelu wybranego przez router językowy.
type WynikSyntezy struct {
	Wav        []byte
	ModelUzyty string
}

// Syntezator definiuje backend generujący pojedyncze zdanie do PCM 16-bit WAV.
type Syntezator interface {
	SyntezujZdanie(ctx context.Context, req ZadanieMowy) (WynikSyntezy, error)
}

// KlientMLXWorker łączy się z lokalnym procesem tts_worker.py (MLX-Audio na 127.0.0.1:8091).
type KlientMLXWorker struct {
	BaseURL string
	Klient  *http.Client
}

func (k *KlientMLXWorker) SyntezujZdanie(ctx context.Context, req ZadanieMowy) (WynikSyntezy, error) {
	cialo, err := json.Marshal(map[string]any{
		"text":         req.Input,
		"voice":        req.Voice,
		"instruct":     req.Instructions,
		"lang_code":    req.LangCode,
		"ref_audio":    req.RefAudio,
		"speed":        req.Speed,
		"normalize_pl": req.NormalizePL,
	})
	if err != nil {
		return WynikSyntezy{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(k.BaseURL, "/")+"/synthesize", bytes.NewReader(cialo))
	if err != nil {
		return WynikSyntezy{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := k.Klient.Do(httpReq)
	if err != nil {
		return WynikSyntezy{}, err
	}
	defer resp.Body.Close()
	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return WynikSyntezy{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return WynikSyntezy{}, fmt.Errorf("worker status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}
	model := resp.Header.Get("X-Active-Model")
	if model == "" {
		model = req.Model
	}
	return WynikSyntezy{Wav: dane, ModelUzyty: model}, nil
}

// PodzielNaZdania dzieli akapit na krótkie, naturalne zdania pod streaming (chroniąc typowe polskie skróty).
func PodzielNaZdania(tekst string) []string {
	oczyszczony := strings.Join(strings.Fields(strings.TrimSpace(tekst)), " ")
	if oczyszczony == "" {
		return nil
	}
	skroty := []string{"np.", "tj.", "tzw.", "m.in.", "dr.", "prof.", "ul."}
	var wynik []string
	var buf strings.Builder

	slowa := strings.Split(oczyszczony, " ")
	for _, s := range slowa {
		if buf.Len() > 0 {
			buf.WriteByte(' ')
		}
		buf.WriteString(s)

		koniecZdania := strings.HasSuffix(s, ".") || strings.HasSuffix(s, "!") || strings.HasSuffix(s, "?")
		if koniecZdania {
			jestSkrotem := false
			male := strings.ToLower(s)
			for _, sk := range skroty {
				if male == sk {
					jestSkrotem = true
					break
				}
			}
			if !jestSkrotem {
				wynik = append(wynik, strings.TrimSpace(buf.String()))
				buf.Reset()
			}
		}
	}
	if reszta := strings.TrimSpace(buf.String()); reszta != "" {
		wynik = append(wynik, reszta)
	}
	return wynik
}

// KluczCache zwraca deterministyczny klucz SHA-256 dla pojedynczej frazy i parametrów głosu.
func KluczCache(model, glos, styl, jezyk, refAudio string, speed float64, zdanie string) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%s|%s|%.2f|%s", model, glos, styl, jezyk, refAudio, speed, zdanie)))
	return hex.EncodeToString(h[:])
}

// PolaczWAV skleja kilka poprawnych buforów WAV (PCM 16-bit) o tym samym formacie w jeden plik WAV.
func PolaczWAV(fragmenty [][]byte) ([]byte, error) {
	if len(fragmenty) == 0 {
		return nil, errors.New("brak fragmentów WAV do połączenia")
	}
	var sampleRate uint32
	var channels uint16
	var bitsPerSample uint16
	var pcm bytes.Buffer

	for i, frag := range fragmenty {
		sr, ch, bps, dane, err := wyciagnijPCM(frag)
		if err != nil {
			return nil, fmt.Errorf("fragment #%d: %w", i, err)
		}
		if i == 0 {
			sampleRate, channels, bitsPerSample = sr, ch, bps
		} else if sr != sampleRate || ch != channels || bps != bitsPerSample {
			return nil, fmt.Errorf("niezgodny format WAV w fragmencie #%d (%dHz/%dch/%dbit != %dHz/%dch/%dbit)",
				i, sr, ch, bps, sampleRate, channels, bitsPerSample)
		}
		pcm.Write(dane)
	}
	return zbudujWAV(sampleRate, channels, bitsPerSample, pcm.Bytes()), nil
}

func wyciagnijPCM(wav []byte) (uint32, uint16, uint16, []byte, error) {
	if len(wav) < 44 || string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return 0, 0, 0, nil, errors.New("niepoprawny nagłówek RIFF/WAVE")
	}
	var sr uint32
	var ch, bps uint16
	znalezionoFmt := false
	pos := 12
	for pos+8 <= len(wav) {
		id := string(wav[pos : pos+4])
		rozmiar := int(binary.LittleEndian.Uint32(wav[pos+4 : pos+8]))
		start := pos + 8
		koniec := start + rozmiar
		if koniec > len(wav) {
			return 0, 0, 0, nil, errors.New("ucięty blok WAV")
		}
		switch id {
		case "fmt ":
			if rozmiar < 16 {
				return 0, 0, 0, nil, errors.New("za krótki blok fmt")
			}
			ch = binary.LittleEndian.Uint16(wav[start+2 : start+4])
			sr = binary.LittleEndian.Uint32(wav[start+4 : start+8])
			bps = binary.LittleEndian.Uint16(wav[start+14 : start+16])
			znalezionoFmt = true
		case "data":
			if !znalezionoFmt {
				return 0, 0, 0, nil, errors.New("blok data przed fmt")
			}
			return sr, ch, bps, wav[start:koniec], nil
		}
		pos = koniec
		if rozmiar%2 == 1 {
			pos++
		}
	}
	return 0, 0, 0, nil, errors.New("brak bloku data w WAV")
}

func zbudujWAV(sampleRate uint32, channels, bitsPerSample uint16, pcm []byte) []byte {
	byteRate := sampleRate * uint32(channels) * uint32(bitsPerSample/8)
	blockAlign := channels * (bitsPerSample / 8)
	dataSize := uint32(len(pcm))
	out := make([]byte, 44+len(pcm))
	copy(out[0:4], "RIFF")
	binary.LittleEndian.PutUint32(out[4:8], 36+dataSize)
	copy(out[8:16], "WAVEfmt ")
	binary.LittleEndian.PutUint32(out[16:20], 16)
	binary.LittleEndian.PutUint16(out[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(out[22:24], channels)
	binary.LittleEndian.PutUint32(out[24:28], sampleRate)
	binary.LittleEndian.PutUint32(out[28:32], byteRate)
	binary.LittleEndian.PutUint16(out[32:34], blockAlign)
	binary.LittleEndian.PutUint16(out[34:36], bitsPerSample)
	copy(out[36:40], "data")
	binary.LittleEndian.PutUint32(out[40:44], dataSize)
	copy(out[44:], pcm)
	return out
}

// SerwerTTS koordynuje dzielenie na zdania, kolejkę (semafor), cancel przez Context oraz cache na dysku.
type SerwerTTS struct {
	Backend  Syntezator
	Katalog  string
	Semafor  chan struct{}
}

func NowySerwerTTS(backend Syntezator, katalogCache string, maxRownolegle int) (*SerwerTTS, error) {
	if maxRownolegle < 1 {
		maxRownolegle = 1
	}
	if katalogCache != "" {
		if err := os.MkdirAll(katalogCache, 0o755); err != nil {
			return nil, err
		}
	}
	return &SerwerTTS{
		Backend: backend,
		Katalog: katalogCache,
		Semafor: make(chan struct{}, maxRownolegle),
	}, nil
}

func (s *SerwerTTS) syntezujZCache(ctx context.Context, req ZadanieMowy) ([]byte, string, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", false, err
	}
	klucz := KluczCache(req.Model, req.Voice, req.Instructions, req.LangCode, req.RefAudio, req.Speed, req.Input)
	sciezka := ""
	if s.Katalog != "" {
		sciezka = filepath.Join(s.Katalog, klucz+".wav")
		if dane, err := os.ReadFile(sciezka); err == nil && len(dane) >= 44 {
			return dane, req.Model, true, nil
		}
	}

	// Kolejkowanie z obsługą natychmiastowego anulowania (barge-in / cancel przez ctx).
	select {
	case s.Semafor <- struct{}{}:
		defer func() { <-s.Semafor }()
	case <-ctx.Done():
		return nil, "", false, ctx.Err()
	}

	wynik, err := s.Backend.SyntezujZdanie(ctx, req)
	if err != nil {
		return nil, "", false, err
	}
	if sciezka != "" {
		if errZapis := os.WriteFile(sciezka, wynik.Wav, 0o644); errZapis != nil {
			return nil, "", false, fmt.Errorf("zapis cache %s: %w", sciezka, errZapis)
		}
	}
	return wynik.Wav, wynik.ModelUzyty, false, nil
}

// WybierzDomyslnyModelDlaJezyka mapuje język na logiczny model routingu (PL -> Chatterbox v3, EN -> Qwen3-TTS).
func WybierzDomyslnyModelDlaJezyka(langCode string) string {
	switch strings.ToLower(strings.TrimSpace(langCode)) {
	case "pl", "pol", "polish", "polski":
		return "chatterbox-v3-pl"
	default:
		return "qwen3-tts-0.6b"
	}
}

func (s *SerwerTTS) parsujZadanie(r *http.Request) (ZadanieMowy, error) {
	var req ZadanieMowy
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		return req, err
	}
	req.Input = strings.TrimSpace(req.Input)
	if req.Input == "" {
		return req, errors.New("puste pole input")
	}
	if req.LangCode == "" {
		req.LangCode = "pl"
	}
	if strings.EqualFold(req.LangCode, "pl") || strings.EqualFold(req.LangCode, "polish") {
		req.LangCode = "pl"
		req.NormalizePL = true
	}
	if req.Model == "" {
		req.Model = WybierzDomyslnyModelDlaJezyka(req.LangCode)
	}
	if req.Voice == "" {
		if req.LangCode == "pl" {
			req.Voice = "meski"
		} else {
			req.Voice = "Ryan"
		}
	}
	if req.Speed <= 0 {
		req.Speed = 1.0
	}
	return req, nil
}

func (s *SerwerTTS) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(`{"status":"ok"}`)); err != nil {
			fmt.Fprintf(os.Stderr, "health write: %v\n", err)
		}
	})

	// Endpoint 1: Kompatybilny z OpenAI POST /v1/audio/speech (zwraca kompletny plik audio/wav)
	mux.HandleFunc("/v1/audio/speech", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "wymagany POST", http.StatusMethodNotAllowed)
			return
		}
		req, err := s.parsujZadanie(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		zdania := PodzielNaZdania(req.Input)
		fragmenty := make([][]byte, 0, len(zdania))
		for _, z := range zdania {
			sub := req
			sub.Input = z
			wav, _, _, err := s.syntezujZCache(r.Context(), sub)
			if err != nil {
				http.Error(w, err.Error(), http.StatusServiceUnavailable)
				return
			}
			fragmenty = append(fragmenty, wav)
		}
		calosc, err := PolaczWAV(fragmenty)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		w.Header().Set("X-Sentences-Count", fmt.Sprintf("%d", len(zdania)))
		if _, err := w.Write(calosc); err != nil {
			fmt.Fprintf(os.Stderr, "speech write: %v\n", err)
		}
	})

	// Endpoint 2: Streaming zdanie-po-zdaniu (NDJSON + natychmiastowe przerywanie przez r.Context())
	mux.HandleFunc("/v1/audio/stream", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "wymagany POST", http.StatusMethodNotAllowed)
			return
		}
		req, err := s.parsujZadanie(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "brak obsługi streamingu HTTP", http.StatusInternalServerError)
			return
		}
		zdania := PodzielNaZdania(req.Input)
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.Header().Set("Cache-Control", "no-cache")
		enc := json.NewEncoder(w)

		for i, z := range zdania {
			start := time.Now()
			sub := req
			sub.Input = z
			wav, modelUzyty, zCache, err := s.syntezujZCache(r.Context(), sub)
			if err != nil {
				// Klient rozłączył się (barge-in / Stop) lub worker zgłosił błąd — przerywamy pętlę.
				return
			}
			pakiet := PakietStrumienia{
				Indeks:     i,
				Liczba:     len(zdania),
				Zdanie:     z,
				ModelUzyty: modelUzyty,
				WavBase64:  base64.StdEncoding.EncodeToString(wav),
				ZCache:     zCache,
				CzasMs:     time.Since(start).Milliseconds(),
			}
			if err := enc.Encode(pakiet); err != nil {
				return
			}
			flusher.Flush()
		}
	})
	return mux
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8090", "adres nasłuchu serwera TTS w Go")
	workerURL := flag.String("worker-url", "http://127.0.0.1:8091", "adres lokalnego workera MLX-Audio")
	cacheDir := flag.String("cache-dir", "/tmp/m13_tts_cache", "katalog dyskowego cache fraz WAV")
	flag.Parse()

	backend := &KlientMLXWorker{
		BaseURL: *workerURL,
		Klient:  &http.Client{Timeout: 120 * time.Second},
	}
	serwer, err := NowySerwerTTS(backend, *cacheDir, 1)
	if err != nil {
		fmt.Fprintf(os.Stderr, "inicjalizacja serwera: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Serwer TTS Go nasłuchuje na http://%s (worker=%s, cache=%s)\n", *addr, *workerURL, *cacheDir)
	srv := &http.Server{
		Addr:              *addr,
		Handler:           serwer.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if err := srv.ListenAndServe(); err != nil {
		fmt.Fprintf(os.Stderr, "błąd serwera HTTP: %v\n", err)
		os.Exit(1)
	}
}
