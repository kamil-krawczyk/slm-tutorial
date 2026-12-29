// plik: 02-audio-stt-notatki/main.go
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
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ZadanieSpotkania reprezentuje pojedynczy action item wyodrębniony z transkrypcji spotkania.
type ZadanieSpotkania struct {
	Osoba   string `json:"osoba"`
	Zadanie string `json:"zadanie"`
	Termin  string `json:"termin"`
}

// NotatkaZeSpotkania to ustrukturyzowany wynik pipeline'u: Audio -> Whisper -> SLM JSON.
type NotatkaZeSpotkania struct {
	Streszczenie string             `json:"streszczenie"`
	Decyzje      []string           `json:"decyzje"`
	Zadania      []ZadanieSpotkania `json:"zadania"`
}

var wzorTimestamp = regexp.MustCompile(`^\[\d{2}:\d{2}:\d{2}\.\d{3}\s*-->\s*\d{2}:\d{2}:\d{2}\.\d{3}\]\s*`)

// WyczyscTranskrypcje usuwa znaczniki czasowe whisper-cli i łączy linie w czysty akapit.
func WyczyscTranskrypcje(surowe string) string {
	var linie []string
	for _, l := range strings.Split(surowe, "\n") {
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		t = wzorTimestamp.ReplaceAllString(t, "")
		t = strings.TrimSpace(t)
		if t != "" {
			linie = append(linie, t)
		}
	}
	return strings.Join(linie, " ")
}

// DlugoscAudioSek odczytuje czas trwania pliku audio w sekundach za pomocą ffprobe.
func DlugoscAudioSek(ctx context.Context, sciezka string) (float64, error) {
	cmd := exec.CommandContext(ctx, "ffprobe",
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		sciezka,
	)
	out, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("ffprobe dla %s: %w", sciezka, err)
	}
	return strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
}

// TranskrybujWhisper uruchamia lokalne narzędzie whisper-cli (MIT, offline) na pliku WAV.
func TranskrybujWhisper(ctx context.Context, modelWhisper, plikAudio, jezyk string) (string, time.Duration, error) {
	start := time.Now()
	cmd := exec.CommandContext(ctx, "whisper-cli",
		"-m", modelWhisper,
		"-l", jezyk,
		"-f", plikAudio,
		"--no-prints",
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", 0, fmt.Errorf("whisper-cli: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return WyczyscTranskrypcje(stdout.String()), time.Since(start), nil
}

// WyodrebnijNotatke wysyła transkrypcję do lokalnego SLM ze sztywnym schematem JSON.
func WyodrebnijNotatke(ctx context.Context, klient *http.Client, url, model, transkrypcja string) (NotatkaZeSpotkania, string, error) {
	schemat := map[string]any{
		"type": "json_schema",
		"json_schema": map[string]any{
			"name":   "notatka_spotkania",
			"strict": true,
			"schema": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"streszczenie", "decyzje", "zadania"},
				"properties": map[string]any{
					"streszczenie": map[string]any{"type": "string"},
					"decyzje":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"zadania": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type":                 "object",
							"additionalProperties": false,
							"required":             []string{"osoba", "zadanie", "termin"},
							"properties": map[string]any{
								"osoba":   map[string]any{"type": "string"},
								"zadanie": map[string]any{"type": "string"},
								"termin":  map[string]any{"type": "string"},
							},
						},
					},
				},
			},
		},
	}

	cialo, err := json.Marshal(map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": "Na podstawie transkrypcji spotkania po polsku utwórz zwięzłe streszczenie, listę decyzji oraz konkretne zadania (action items) z przypisaną osobą i terminem."},
			{"role": "user", "content": "Transkrypcja:\n" + transkrypcja},
		},
		"temperature":          0,
		"seed":                 42,
		"max_tokens":           384,
		"response_format":      schemat,
		"chat_template_kwargs": map[string]any{"enable_thinking": false},
	})
	if err != nil {
		return NotatkaZeSpotkania{}, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return NotatkaZeSpotkania{}, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := klient.Do(req)
	if err != nil {
		return NotatkaZeSpotkania{}, "", err
	}
	defer resp.Body.Close()
	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return NotatkaZeSpotkania{}, "", err
	}
	if resp.StatusCode != http.StatusOK {
		return NotatkaZeSpotkania{}, "", fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}
	var odp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(dane, &odp); err != nil {
		return NotatkaZeSpotkania{}, "", err
	}
	if len(odp.Choices) == 0 {
		return NotatkaZeSpotkania{}, "", fmt.Errorf("pusta lista choices")
	}
	surowy := strings.TrimSpace(odp.Choices[0].Message.Content)
	var n NotatkaZeSpotkania
	if err := json.Unmarshal([]byte(surowy), &n); err != nil {
		return NotatkaZeSpotkania{}, surowy, err
	}
	return n, surowy, nil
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
	audio := flag.String("audio", "", "ścieżka do pliku WAV/MP3 z nagraniem spotkania")
	whisperModel := flag.String("whisper-model", "", "ścieżka do pliku ggml-*.bin dla whisper-cli")
	llmURL := flag.String("url", "http://127.0.0.1:8080", "adres llama-server (SLM)")
	model := flag.String("model", domyslnyModelDualTier("Qwen/Qwen3-4B-GGUF:Q4_K_M", "Qwen/Qwen3-14B-GGUF:Q4_K_M"), "nazwa modelu SLM (SLM_PROFILE/SLM_MODEL)")
	flag.Parse()

	if *audio == "" || *whisperModel == "" {
		fmt.Fprintln(os.Stderr, "użycie: go run . -audio spotkanie.wav -whisper-model ~/.cache/huggingface/whisper/ggml-large-v3-turbo-q5_0.bin")
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	dlugoscS, err := DlugoscAudioSek(ctx, *audio)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ffprobe: %v\n", err)
		os.Exit(1)
	}

	tekst, czasSTT, err := TranskrybujWhisper(ctx, *whisperModel, *audio, "pl")
	if err != nil {
		fmt.Fprintf(os.Stderr, "błąd STT: %v\n", err)
		os.Exit(1)
	}
	rtf := czasSTT.Seconds() / dlugoscS
	fmt.Printf("=== 1. Transkrypcja offline (whisper.cpp) ===\n")
	fmt.Printf("Długość nagrania: %.2f s | Czas STT: %v | RTF: %.3f (%.1fx szybciej niż czas rzeczywisty)\n",
		dlugoscS, czasSTT.Round(time.Millisecond), rtf, 1.0/rtf)
	fmt.Printf("Tekst: %s\n\n", tekst)

	klient := &http.Client{Timeout: 60 * time.Second}
	notatka, surowyJSON, err := WyodrebnijNotatke(ctx, klient, *llmURL, *model, tekst)
	if err != nil {
		fmt.Fprintf(os.Stderr, "błąd ekstrakcji zadań: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("=== 2. Action Items (SLM JSON Schema) ===\n%s\n", surowyJSON)
	fmt.Printf("Wyodrębniono decyzji: %d | zadań: %d\n", len(notatka.Decyzje), len(notatka.Zadania))
}
