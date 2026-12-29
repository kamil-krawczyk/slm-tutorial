---
id: "02"
title: "Lokalne Audio offline: STT (whisper.cpp), pipeline Voice-to-Action i przegląd TTS"
difficulty: "intermediate"
section: "07-multimodalnosc-vision-audio"
prerequisites:
  - "07-multimodalnosc-vision-audio/01-lokalny-vlm-ocr-do-json.md"
---

# 2. Lokalne Audio offline: STT (`whisper.cpp`), pipeline Voice-to-Action i przegląd TTS

## Informacje o module

- **Poziom trudności:** intermediate
- **Wymagania wstępne:** [1. Lokalne modele VLM i OCR do JSON](01-lokalny-vlm-ocr-do-json.md), `whisper-cpp` i `ffmpeg` (z `shell.nix`), pobrany model `ggml-large-v3-turbo-q5_0.bin` (`547 MiB`, MIT) oraz `Qwen3-4B-Q4_K_M` (`2,32 GiB`).
- **Profile sprzętowe:** oba (NEO 8 GB / PRO 48 GB).
- **Cele nauki:**
  1. Dobrać lokalny silnik rozpoznawania mowy (**STT — *Speech-to-Text***) dla języka polskiego (`whisper.cpp`, MLX Whisper) i świadomie weryfikować licencje alternatyw (np. `NVIDIA Parakeet TDT` jest na `CC-BY-4.0`, nie Apache 2.0!).
  2. Zbudować w Go kompletny pipeline **Voice-to-Action** działający w 100% offline: nagranie WAV → `whisper-cli` (pomiar **RTF**) → lokalny SLM ze **Structured Outputs** wyciągający streszczenie, decyzje i zadania (*action items*).
  3. Znać krajobraz lokalnych, w pełni komercyjnych silników **TTS (*Text-to-Speech*)** (`Piper`, `Kokoro-82M`, `Qwen3-TTS`, `Chatterbox Multilingual`), który rozwiniemy w pełny projekt aplikacji lektorskiej w **Module 13**.

---

## Problem: poufne spotkania zarządu, notatki lekarza i notatki głosowe w terenie

Transkrypcja spotkań i dyktowanie notatek to jedna z najszybciej rosnących nisz płatnego oprogramowania B2B — i jednocześnie obszar o najwyższej wrażliwości na prywatność. Nagrania ze spotkań zarządu, konsultacji medycznych czy rozmów z klientami kancelarii prawnej niemal nigdy nie mogą trafić na serwery zewnętrznego dostawcy chmurowego.

Dobra wiadomość jest taka, że lokalne rozpoznawanie mowy po polsku osiągnęło już poziom produkcyjny na zwykłym laptopie: **547-megabajtowy model `Whisper large-v3-turbo` (MIT)** w `whisper.cpp` transkrybuje polską mowę ponad **3× szybciej niż czas rzeczywisty** — a w połączeniu z naszym `Qwen3-4B` i JSON Schema zamienia surowe nagranie w gotową listę zadań do CRM lub kalendarza bez wysłania w sieć ani jednego bajtu.

## 1. Lokalne rozpoznawanie mowy (STT): `whisper.cpp`, MLX Whisper i Parakeet

W praktyce produkcyjnej po polsku masz dziś trzy główne opcje lokalnego STT:

| Silnik / model (zweryfikowane 2026-12-28) | Licencja | Rozmiar wag | Najlepsze środowisko | Jakość PL i uwagi praktyczne |
|---|---|---:|---|---|
| **`whisper.cpp` + `ggml-large-v3-turbo-q5_0.bin`** (`ggerganov/whisper.cpp`, SHA `5359861c`) | **MIT** | **547 MiB** (alternatywnie `small-q5_1`: `181 MiB`) | Wieloplatformowy (macOS Metal, Linux, Windows, mobile FFI) | Świetny polski z interpunkcją; jedna binarka `whisper-cli` / `whisper-server` bez Pythona (dostępna w naszym `shell.nix` w wersji `1.9.5`). |
| **MLX Whisper** (`mlx-audio` / `mlx-whisper` + wagi Whisper) | **MIT** | ~0,5–1,5 GiB | Wyłącznie Apple Silicon | Bardzo wysoka prędkość na Macach przez natywne kernele Metal; naturalny wybór, gdy aplikacja i tak działa w Pythonie/MLX. |
| **`nvidia/parakeet-tdt-0.6b-v3`** (SHA `541d1f99`) | **`CC-BY-4.0`** *(wymaga uznania autorstwa!)* | **680 MiB** (`q8_0.gguf`) | Serwery GPU / Apple Silicon (np. `parakeet-mlx`) | Błyskawiczna transkrypcja wielojęzyczna (w tym PL) w architekturze FastConformer-TDT. *(Uwaga licencyjna: w API Hugging Face ma licencję **`cc-by-4.0`**, nie Apache 2.0 — komercyjnie dozwolona, ale wymaga obowiązkowej noty atrybucyjnej w produkcie!)* |

### Kluczowa metryka audio: **RTF (*Real-Time Factor*)**

W przetwarzaniu audio (zarówno STT, jak i TTS) odpowiednikiem `tok/s` jest współczynnik czasu rzeczywistego **RTF**:

$$\text{RTF} = \frac{\text{czas obliczeń (s)}}{\text{długość nagrania (s)}}$$

- **$\text{RTF} < 1{,}0$** oznacza pracę **szybszą niż czas rzeczywisty** (np. $\text{RTF} = 0{,}286$ znaczy, że `60`-minutowe spotkanie transkrybuje się w ok. `17` minut — albo 15-sekundowa notatka głosowa w `4,2` sekundy!).
- **$\text{RTF} > 1{,}0$** oznacza, że sprzęt nie nadąża za mową na żywo — wówczas sięgasz po mniejszy wariant (np. `ggml-small-q5_1.bin`, `181 MiB` na profilu NEO).

> **Ważny detal `ffmpeg`:** modele Whisper oczekują na wejściu dźwięku **16 kHz, 1 kanał (mono), 16-bit PCM WAV**. Jeśli dostajesz od użytkownika plik `.mp3`, `.m4a` albo `.ogg`, w `whisper-cpp 1.9.5` albo przez szybki pre-processing `ffmpeg -i wejscie.m4a -ar 16000 -ac 1 -c:a pcm_s16le wyjscie.wav` normalizujesz strumień w ułamku sekundy.

## 2. Pipeline Voice-to-Action w Go (`02-audio-stt-notatki`)

Napiszmy kompletny program w Go, który spina trzy lokalne narzędzia w jeden proces:
1. Odczytuje dokładną długość nagrania przez `ffprobe` (`DlugoscAudioSek`).
2. Uruchamia lokalny `whisper-cli -m <model> -l pl -f <wav> --no-prints`, usuwa znaczniki czasowe (`WyczyscTranskrypcje`) i liczy **RTF**.
3. Wysyła polską transkrypcję do lokalnego `llama-server` (`Qwen3-4B`) ze sztywnym **JSON Schema** (`NotatkaZeSpotkania`: `streszczenie`, `decyzje`, `zadania[{osoba, zadanie, termin}]`).

```go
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
```

## 3. Uruchomienie i rzeczywiste wyniki (`whisper-cpp 1.9.5` + `Qwen3-4B`)

1. **Pobranie modelu Whisper (`547 MiB`, MIT)** do wspólnego cache (raz na komputer):
```console
mkdir -p ~/.cache/huggingface/whisper
curl -L -o ~/.cache/huggingface/whisper/ggml-large-v3-turbo-q5_0.bin \
  https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-large-v3-turbo-q5_0.bin
```

2. **Wygenerowanie powtarzalnej polskiej próbki nagrania (macOS `say` + `ffmpeg`):**
```console
mkdir -p /tmp/m7_test
say -v Zosia -o /tmp/m7_test/spotkanie.aiff "Podsumowanie spotkania zespołu. Podjęliśmy decyzję o przejściu na lokalny serwer modeli od pierwszego sierpnia. Anna przygotuje dokumentację wdrożeniową do piątku. Piotr zaktualizuje kopie zapasowe bazy danych najpóźniej w poniedziałek."
ffmpeg -y -i /tmp/m7_test/spotkanie.aiff -ar 16000 -ac 1 -c:a pcm_s16le /tmp/m7_test/spotkanie_testowe.wav
```

3. **Uruchomienie pipeline’u** z katalogu `07-multimodalnosc-vision-audio/code/02-audio-stt-notatki/` (przy działającym `llama-server` z `Qwen3-4B-Q4_K_M` na `:8080`):
```console
go test -v ./... && go run . \
  -audio /tmp/m7_test/spotkanie_testowe.wav \
  -whisper-model ~/.cache/huggingface/whisper/ggml-large-v3-turbo-q5_0.bin
```

Rzeczywiste wyjście na Apple M4 Pro:

```text
=== 1. Transkrypcja offline (whisper.cpp) ===
Długość nagrania: 14.84 s | Czas STT: 4.242s | RTF: 0.286 (3.5x szybciej niż czas rzeczywisty)
Tekst: Podsumowanie spotkania zespołu. Podjęliśmy decyzję o przejściu na lokalny serwer modeli od 1 sierpnia. Anna przygotuje dokumentację wdrożeniową do piątku. Piotr zaktualizizuje kopie zapasowe bazy danych najpóźniej w poniedziałek.

=== 2. Action Items (SLM JSON Schema) ===
{
  "decyzje": [
    "Przejście na lokalny serwer modeli z dnia 1 sierpnia."
  ],
  "streszczenie": "Zespół podjął decyzję o przeniesieniu modeli na lokalny serwer z dnia 1 sierpnia. Przygotowywanie dokumentacji wdrożeniowej oraz aktualizacja kopii zapasowych bazy danych zostało przypisane odpowiednim osobom z określonymi terminami.",
  "zadania": [
    {
      "osoba": "Anna",
      "termin": "piątek",
      "zadanie": "Przygotowanie dokumentacji wdrożeniowej"
    },
    {
      "osoba": "Piotr",
      "termin": "poniedziałek",
      "zadanie": "Zaktualizowanie kopii zapasowych bazy danych"
    }
  ]
}
Wyodrębniono decyzji: 1 | zadań: 2
```

Zwróć uwagę na płynność tego łańcucha: `14,84 s` polskiej mowy zostało zamienione w tekst w **`4,24 s` (`RTF = 0,286`)** z poprawną odmianą i datą (`1 sierpnia`), a następnie `Qwen3-4B` bezbłędnie wyodrębnił decyzję i oba zadania z osobami i terminami do struktury gotowej do wysłania do Jiry, Linear albo kalendarza!

## 4. Przegląd lokalnych silników TTS (Commercial-Safe)

Druga strona interfejsu głosowego to **TTS (*Text-to-Speech*)** — zamiana tekstu z powrotem na naturalną mowę w 100% offline. W projektach komercyjnych unikamy modeli o licencjach niekomercyjnych (jak XTTS-v2/CPML) i korzystamy z czterech filarów Commercial-Safe, którym poświęcimy cały **Moduł 19**:

| Rodzina TTS | Licencja | Architektura | Profil i rola w projektach |
|---|---|---|---|
| **Piper** (`rhasspy/piper`) | **MIT** (+ głosy MIT / CC0 / Apache) | Klasyczny VITS (ONNX) | Ultraszybki fallback na CPU (RTF `< 0,05`), natywny język polski (`pl_PL-gosia`, `pl_PL-darkman`), minimalny RAM (`< 100 MiB`). |
| **Kokoro-82M** | **Apache 2.0** | Lekka sieć 82M (StyleTTS2) | Zaskakująco naturalna jakość angielska i wielojęzyczna przy mikroskopijnym rozmiarze (`~300 MiB`), błyskawiczny na NEO. |
| **Qwen3-TTS** (`0.6B` / `1.7B`) | **Apache 2.0** | **LLM-based TTS** (kodek `12Hz`) | Nowa generacja: sterowanie emocjami (`CustomVoice`), projektowanie głosu opisem (`VoiceDesign`), klonowanie głosu (`Base`) i fine-tuning LoRA pod język polski w MLX (Moduł 19!). |
| **Chatterbox Multilingual** | **MIT** | Neural TTS + zero-shot cloning | Gotowa, naturalna polska wymowa i klonowanie głosu z krótkiej próbki od razu z pudełka, bez osobnego treningu (Moduły 19 i 14). |

## Ćwiczenia

1. **Eksport napisów `.srt` z `whisper-cli`.** Uruchom `whisper-cli -m ~/.cache/huggingface/whisper/ggml-large-v3-turbo-q5_0.bin -l pl -osrt -of /tmp/m7_test/spotkanie -f /tmp/m7_test/spotkanie_testowe.wav` i podejrzyj `/tmp/m7_test/spotkanie.srt`. Dokładnie ten mechanizm wykorzystasz w **Module 14 (Fabryka Wideo YouTube)** do automatycznych napisów!
2. **Obsługa długich nagrań (30–60 minut).** Nasz `WyodrebnijNotatke` przekazuje całą transkrypcję w jednym prompcie. Co się stanie na Profilu NEO (8 GB, okno `4 096` tok), jeśli 45-minutowe spotkanie wygeneruje `~7 000` słów (`~10 000` tokenów)? Zaproponuj dwuetapową strategię *Map-Reduce* z użyciem chunkera z Modułu 6.
3. **Porównanie szybkości `ggml-small-q5_1` vs `ggml-large-v3-turbo-q5_0`.** Zastanów się, jak zmienia się `RTF` i użycie RAM między wariantem `small-q5_1` (`181 MiB`) a `large-v3-turbo-q5_0` (`547 MiB`) na 8-gigabajtowym laptopie i kiedy warto zaoferować użytkownikowi wybór „Tryb szybki vs Tryb dokładny”.

<details><summary>Rozwiązania referencyjne</summary>

1. **Plik `.srt`:** flaga `-osrt` zapisuje gotowy plik napisów SubRip z dokładnymi znacznikami czasu `00:00:00,000 --> 00:00:04,500`, gotowy do wtopienia w wideo przez `ffmpeg` lub dodania jako ścieżka napisów na YouTube.
2. **Strategia *Map-Reduce* dla długich spotkań:** dzielisz transkrypcję na kawałki po ok. `1 500` tokenów (z 10% zakładką), z każdego kawałka osobno wyciągasz lokalną listę decyzji i zadań przez `WyodrebnijNotatke` (faza *Map*), a na końcu łączysz zebrane JSON-y i robisz jedno krótkie wywołanie deduplikacji i końcowego streszczenia (faza *Reduce*). Dzięki temu nawet 2-godzinne spotkanie zmieści się bezpiecznie w oknie `4 096` tokenów.
3. **Wybór wariantu Whisper:** `small-q5_1` (`181 MiB`) uruchamia się natychmiast i zużywa 3× mniej RAM, co ma znaczenie np. na telefonach (Moduł 10) i w trybie dyktowania na żywo; `large-v3-turbo-q5_0` (`547 MiB`) znacznie lepiej radzi sobie ze specjalistycznym słownictwem branżowym, nazwiskami i szumem tła na laptopach NEO/PRO.

</details>

## Ściągawka

| Zadanie Audio (offline) | Narzędzie / model | Licencja | Metryka / format |
|---|---|---|---|
| Normalizacja audio | `ffmpeg -ar 16000 -ac 1 -c:a pcm_s16le` | LGPL/GPL (narzędzie CLI) | 16 kHz mono WAV |
| Transkrypcja PL (STT) | `whisper-cli` + `ggml-large-v3-turbo-q5_0.bin` (`547 MiB`) | **MIT** | `RTF = 0,286` (3,5× szybciej niż real-time) |
| Ekstrakcja `action items` | `Qwen3-4B` + `response_format: json_schema` | **Apache 2.0** | `streszczenie`, `decyzje`, `zadania[]` |
| Synteza mowy (TTS) | `Piper` / `Kokoro-82M` / `Qwen3-TTS` / `Chatterbox` | **MIT / Apache 2.0** | Szczegóły i budowa w Module 13 |

## Podsumowanie

1. Lokalny **`whisper.cpp 1.9.5`** z modelem `ggml-large-v3-turbo-q5_0.bin` (`547 MiB`, MIT) rozpoznał polskie nagranie spotkania ze 100% poprawnością przy **`RTF = 0,286`** (3,5× szybciej niż czas rzeczywisty).
2. Połączenie lokalnego STT z `Qwen3-4B` i **JSON Schema** zamieniło 15-sekundowe nagranie w gotową, w pełni prywatną notatkę ze spotkania z przypisanymi zadaniami i terminami.
3. Zawsze weryfikuj licencje również w świecie audio (np. `NVIDIA Parakeet TDT` ma `CC-BY-4.0`, wymagające atrybucji, podczas gdy `Whisper` ma czyste `MIT`, a `Qwen3-TTS` i `Kokoro-82M` mają `Apache 2.0`).
4. W **Module 8 (Fine-tuning i destylacja PRO → NEO)** przejdziemy do kolejnego poziomu: nauczysz mały model jednej wyspecjalizowanej umiejętności przez **LoRA w MLX** na profilu PRO i uruchomisz wynik na profilu NEO!

<!-- nawigacja -->

---

**Poprzednia lekcja:** [1. Lokalne modele VLM i OCR do JSON](01-lokalny-vlm-ocr-do-json.md) · **Następny moduł:** [Moduł 8: Fine-tuning i destylacja (PRO → NEO)](../08-finetuning-i-destylacja/README.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
