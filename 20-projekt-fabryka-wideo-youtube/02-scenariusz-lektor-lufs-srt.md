---
id: 14-02-scenariusz-lektor-lufs-srt
title: "Scenariusz, ścieżka lektorska (-14 LUFS) i napisy Whisper SRT"
difficulty: zaawansowany
section: "Moduł 20: Projekt praktyczny — Lokalna Fabryka Wideo na YouTube (100% Free & Commercial-Safe)"
prerequisites:
  - "Moduł 7 (Lokalne Audio STT — whisper.cpp)"
  - "Moduł 19 (Serwer streamingowy TTS w Go)"
  - "Moduł 20, Lekcja 1 (Architektura i Scenopis JSON)"
---

## Informacje o module

- **Poziom:** Zaawansowany
- **Cel:** Przeprowadzić w **Go** automatyczną zamianę pliku `scenopis.json` na zsynchronizowaną ścieżkę lektorską: osobny plik `.wav` na każdą scenę z lokalnego serwera TTS (Moduł 19), odczyt dokładnego czasu trwania przez **`ffprobe`**, wyrównanie głośności do standardu YouTube (**`-14 LUFS`** przez `ffmpeg loudnorm` + weryfikacja `ebur128`) oraz wygenerowanie dokładnych napisów **`.srt`** przez lokalnego **`whisper-cli` (MIT)**.
- **Wymagany profil sprzętowy:**
  - **NEO (8 GB):** `Qwen3-TTS-12Hz-0.6B` (lub `Chatterbox` / `Piper`) + `whisper-cli` (`ggml-large-v3-turbo-q5_0.bin`, 548 MiB, MIT) + `ffmpeg`.
  - **PRO (48 GB):** jak wyżej + opcjonalny `Qwen3-TTS-12Hz-1.7B` dla najwyższej ekspresji lektora.
- **Czas realizacji:** ~40 minut.

## Dlaczego audio dyktuje długość każdej sceny wideo (a nie odwrotnie)

Najczęstsza pułapka przy automatycznym montażu filmów brzmi: *„zróbmy każdy slajd równo po 6 sekund, a potem dograjmy lektora”*. Efekt jest katastrofalny — jedno zdanie trwa 4,2 s (zostaje niezręczna cisza), a następne 7,8 s (slajd przeskakuje w połowie myśli!).

W profesjonalnej fabryce wideo obowiązuje zasada **Audio-First Timing**:

```
scenopis.json (scena s01..s0N)
       │
       ▼  POST /v1/audio/speech (serwer TTS Go z Modułu 19)
  scena_raw.wav  (24 kHz PCM)
       │
       ▼  ffmpeg -af loudnorm=I=-14:TP=-1.5:LRA=11 -ar 48000
  scena_lufs14.wav  (48 kHz, standard głośności YouTube -14 LUFS)
       │
       ▼  ffprobe -show_entries format=duration
  czas_sceny = 6.32 s  ──► przekazywany do generatora wideo (Lekcja 3)!
       │
       ▼  połączenie ścieżek + whisper-cli (-osrt -ml 42)
  napisy.srt  (dokładne znaczniki czasu pod wypalenie napisów i synchronizację!)
```

### Co dokładnie oznacza `-14 LUFS` i dlaczego YouTube ścina nieunormowane nagrania?

**LUFS (*Loudness Units relative to Full Scale*)** to znormalizowana norma EBU R128 mierząca **odczuwalną głośność mowy**, a nie tylko szczytowy pik amplitudy. YouTube normalizuje wszystkie filmy do poziomu docelowego **`-14 LUFS`** (z bezpiecznym sufitem *True Peak* **`-1,5 dBTP`**):
- Jeśli wrzucisz ciche nagranie (np. `-26 LUFS`, jak surowy plik z TTS — pamiętasz nasze `-25,7 dB` z Modułu 19?), YouTube **nie podgłośni go** automatycznie, przez co twój film będzie brzmiał ciszej niż filmy konkurencji.
- Jeśli wrzucisz przesterowane nagranie (`-8 LUFS`), YouTube gwałtownie je ściszy.
- Przepuszczając każdą scenę (a potem końcowy miks) przez filtr `ffmpeg loudnorm=I=-14:TP=-1.5:LRA=11` z resamplingiem do **`48 000 Hz`** (natywna częstotliwość wideo/YouTube), uzyskujesz stabilny, radiowy poziom głosu identyczny na każdej scenie!

### Dlaczego generujemy napisy `.srt` przez Whispera z gotowego audio, zamiast liczyć czasy z tekstu?

Możesz się zastanawiać: skoro w `scenopis.json` mamy już dokładny tekst narracji, to po co przepuszczać wygenerowany plik `.wav` przez lokalnego `whisper-cli` (MIT)? Powód jest czysto praktyczny: **tempo mówienia lektora TTS nie jest liniowe**. Krótka pauza po dwukropku, wolniejsze przeczytanie nazwy własnej (`Q4_K_M`, `LUFS`) albo szybsza końcówka zdania sprawiają, że równomierne podzielenie czasu trwania sceny przez liczbę znaków daje napisy rozjechane o `0,8–1,5 sekundy`.

Lokalny `whisper-cli` z flagami `-osrt -ml 42` analizuje dokładnie wyrenderowaną falę dźwiękową i wyznacza realne znaczniki czasowe dla każdego krótkiego segmentu (maksymalnie 42 znaki w linii, żeby napisy były czytelne zarówno na monitorze 16:9, jak i na wąskim ekranie smartfona w YouTube Shorts). Dodatkowo jest to darmowy **test jakości dykcji TTS**: jeśli Whisper zniekształcił jakieś słowo z nagrania, to znak, że lektor TTS wymówił je niewyraźnie i warto dodać je do polskiego normalizatora tekstu z Modułu 19.

> **Pułapka:** Nie normalizuj w `ffmpeg` krótkich, jednosylabowych wstawek osobno filtrem `loudnorm` w trybie jednoprzebiegowym bez sprawdzenia ciszy (`silencedetect`). Bardzo krótkie pliki (< 1,5 s) potrafią wprowadzić filtr `loudnorm` w agresywne podbicie szumu tła. W naszym pipeline każda scena ma minimum kilka zdań narracji (pilnowane przez `WalidujScenopis` z Lekcji 1), a po normalizacji weryfikujemy realny czas trwania przez `ffprobe`.

> **W produkcji:** Zawsze wymuszaj stałą częstotliwość próbkowania **`48 000 Hz`** i format mono/stereo na etapie normalizacji każdej sceny. Modele TTS często zwracają `22 050 Hz` (Piper) lub `24 000 Hz` (Qwen3-TTS / Chatterbox). Próba późniejszego połączenia w `ffmpeg` ścieżki lektorskiej `24 kHz` z podkładem muzycznym `44,1 kHz` i kontenerem MP4 bez ujednolicenia próbkowania prowadzi do desynchronizacji dźwięku pod koniec długich filmów.

## Implementacja etapu Audio: TTS → `-14 LUFS` → Whisper `.srt`

Cały kod orkiestratora mieszka w `20-projekt-fabryka-wideo-youtube/code/02-fabryka-wideo-go/main.go` (pełny listing zobaczysz w Lekcji 4). Przyjrzyjmy się teraz czterem funkcjom odpowiadającym za etap audio i napisy:

### 1. Wywołanie lokalnego serwera TTS z Modułu 19 + normalizacja `-14 LUFS`

```go
func syntezujAudioSceny(ctx context.Context, ttsURL, ttsVoice, ttsLang, tekst, plikSurowyWav string) error {
	cialo, err := json.Marshal(map[string]any{
		"input":     tekst,
		"voice":     ttsVoice,
		"lang_code": ttsLang,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(ttsURL, "/")+"/v1/audio/speech", bytes.NewReader(cialo))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	klient := &http.Client{Timeout: 120 * time.Second}
	resp, err := klient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("serwer TTS HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}
	return os.WriteFile(plikSurowyWav, dane, 0o644)
}

func normalizujAudioDo14LUFS(ctx context.Context, wejscieWav, wyjscieWav string) error {
	_, err := uruchomPolecenie(ctx, "ffmpeg",
		"-y", "-i", wejscieWav,
		"-af", "silenceremove=start_periods=1:start_threshold=-45dB:detection=peak,loudnorm=I=-14:TP=-1.5:LRA=11",
		"-ar", "48000", "-ac", "1", "-c:a", "pcm_s16le",
		wyjscieWav,
	)
	return err
}
```

> [!TIP]
> **Realna pułapka autoregresywnych modeli LLM-TTS (i automatyczna bramka obronna):** podczas ludzkiego odsłuchu testowego wyłapaliśmy autentyczny artefakt mniejszego modelu `Qwen3-TTS-0.6B` — na jednej z wygenerowanych scen model przed pierwszym słowem dodał krótkie chrząknięcie i pauzę, przez co 14-słowne zdanie urosło aż do `13,20 s` (`1,06` słowa/s zamiast normalnych `~2,0–2,5` słowa/s). Dlatego w `02-fabryka-wideo-go/main.go` dodaliśmy dwie linie obrony:
> 1. Filtr `silenceremove=start_periods=1:start_threshold=-45dB:detection=peak` przed `loudnorm`, który usuwa pusty wstęp,
> 2. Deterministyczną bramkę `CzyTempoMowyPoprawne(tekst, czasS)` (wymagającą tempa `1,3–4,5` słowa/s) — jeśli wynik wypada poza zakresem, Go automatycznie ponawia syntezę sceny (maks. 3 próby z inną wskazówką stylu, omijając uszkodzony wpis cache)!

### 2. Odczyt czasu sceny (`ffprobe`) i pomiar głośności (`ebur128`)

```go
func zmierzCzasFFprobe(ctx context.Context, plik string) (float64, error) {
	out, err := uruchomPolecenie(ctx, "ffprobe",
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "csv=p=0",
		plik,
	)
	if err != nil {
		return 0, err
	}
	return strconv.ParseFloat(strings.TrimSpace(out), 64)
}

func zmierzZintegrowaneLUFS(ctx context.Context, plikAudio string) (string, error) {
	out, err := uruchomPolecenie(ctx, "ffmpeg", "-i", plikAudio, "-af", "ebur128=framelog=quiet", "-f", "null", "-")
	if err != nil {
		return "", err
	}
	re := regexp.MustCompile(`I:\s+(-?\d+\.\d+\s+LUFS)`)
	m := re.FindStringSubmatch(out)
	if len(m) < 2 {
		return "nieznany", nil
	}
	return m[1], nil
}
```

### 3. Automatyczne napisy `.srt` z lokalnego `whisper-cli` (MIT)

Zwróć uwagę na flagę **`-ml 42`** przekazywaną do `whisper-cli` (`ggml-large-v3-turbo-q5_0.bin`, już pobrany w Module 7!): wymusza maksymalnie **42 znaki w jednym bloku napisów**, dzięki czemu napisy mieszczą się idealnie zarówno na szerokim ekranie 16:9, jak i na wąskim ekranie telefonu w **YouTube Shorts 9:16** (bez łamania na 4 nieczytelne linie!):

```go
func generujNapisyWhisperSRT(ctx context.Context, whisperModel, audioWav, prefiksWyjscia string) (string, error) {
	wav16k := prefiksWyjscia + "_16k.wav"
	if _, err := uruchomPolecenie(ctx, "ffmpeg", "-y", "-i", audioWav, "-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le", wav16k); err != nil {
		return "", err
	}
	if _, err := uruchomPolecenie(ctx, "whisper-cli",
		"-m", whisperModel,
		"-f", wav16k,
		"-l", "auto",
		"-osrt",
		"-ml", "42",
		"-of", prefiksWyjscia,
	); err != nil {
		return "", err
	}
	return prefiksWyjscia + ".srt", nil
}
```

*(Jeśli potrzebujesz znaczników na poziomie pojedynczego słowa — tzw. dynamicznych napisów typu karaoke słowo po słowie — przekaż do `whisper-cli` flagę `-ml 1 -sow` lub `-ojf` [pełny JSON z czasem start/koniec każdego tokenu]!)*

## Rzeczywiste wyniki na żywo (Qwen3-TTS + `loudnorm` + Whisper)

W pełnym przebiegu `02-fabryka-wideo-go` przeciwko naszemu lokalnemu serwerowi TTS z Modułu 19 (`Qwen3-TTS-12Hz-0.6B-CustomVoice-8bit`, Apache 2.0) oraz `whisper-cli 1.9.5` (`ggml-large-v3-turbo-q5_0.bin`, MIT) otrzymaliśmy dokładnie:

- **Długości 3 scen zmierzone przez `ffprobe`:** `s01 = 6.32 s`, `s02 = 7.76 s`, `s03 = 9.36 s` (łącznie ~`22,67 s` po crossfade `0,4 s`).
- **Zmierzony poziom końcowego miksu (`ffmpeg ebur128`):** **`-14.7 LUFS`** (idealnie w oknie standardu YouTube `-14 LUFS ± 1 LU`!).
- **Rzeczywisty fragment wygenerowanego pliku `napisy.srt` (Whisper MIT):**

```srt
1
00:00:00,000 --> 00:00:02,710
 Small language models run completely

2
00:00:02,710 --> 00:00:05,080
 offline on your laptop with zero cloud

3
00:00:05,080 --> 00:00:06,660
 data leaks.

4
00:00:06,660 --> 00:00:10,120
 4-bit quantization shrinks a 4 billion
```

## Ćwiczenia

1. **Dwupzebiegowa normalizacja `loudnorm` (Two-Pass EBU R128).** Jednoprzebiegowe `loudnorm=I=-14` dało nam `-14.7 LUFS` (bardzo dobrze), ale dwupzebiegowe `loudnorm` (1. przebieg `print_format=json`, 2. przebieg z `linear=true:measured_I=...`) trafia w `-14.0 LUFS` z dokładnością do `0,1 LU`. Sprawdź na jednym pliku `.wav` poleceniem `ffmpeg -i wej.wav -af loudnorm=I=-14:TP=-1.5:LRA=11:print_format=json -f null -` jakie 4 parametry zwraca pomiar 1. przebiegu.
2. **Napisy słowo po słowie pod YouTube Shorts (`-ojf`).** Uruchom `whisper-cli` na `/tmp/m14_studio/render/napisy_16k.wav` z flagą `-ojf` (zamiast `-osrt`) i obejrzyj strukturę JSON z czasami `t0`/`t1` każdego pojedynczego słowa.
3. **Przełączenie na język polski z `Chatterbox Multilingual` (MIT).** Które dwie flagi programu `02-fabryka-wideo-go` zmieniasz, gdy pod serwerem TTS w Go uruchomisz polski model `Chatterbox Multilingual` i podasz polski `scenopis.json` z Lekcji 1?

<details><summary>Rozwiązania referencyjne</summary>

1. **Two-Pass `loudnorm`:** 1. przebieg wypisuje JSON z polami `input_i`, `input_tp`, `input_lra`, `input_thresh` (oraz `target_offset`), które następnie przekazujesz w 2. przebiegu jako `loudnorm=I=-14:TP=-1.5:LRA=11:measured_I=...:measured_TP=...:measured_LRA=...:measured_thresh=...:linear=true`.
2. **Word-level JSON z Whispera:** `whisper-cli -m ~/.cache/huggingface/whisper/ggml-large-v3-turbo-q5_0.bin -f napisy_16k.wav -ojf -of slowa` zapisuje `slowa.json` z tablicą `transcription[].tokens[].offsets.{from,to}` w milisekundach — idealne do animowania podświetlanego słowa w Shorts!
3. **Polski lektor:** zmieniasz `-scenopis /tmp/m14_studio/scenopis.json` oraz `-lang pl` (a w `whisper-cli` `-l auto` samo wykryje język polski lub możesz podać wprost `-l pl`).

</details>

## Ściągawka

| Krok etapu Audio | Narzędzie / Flagi | Cel |
|---|---|---|
| Synteza sceny | `POST /v1/audio/speech` (Go TTS z Modułu 19) | Osobny `.wav` dla każdej sceny |
| Wyrównanie głośności | `ffmpeg -af loudnorm=I=-14:TP=-1.5:LRA=11 -ar 48000` | Standard YouTube `-14 LUFS`, 48 kHz |
| Pomiar czasu sceny | `ffprobe -show_entries format=duration -of csv=p=0` | Exact Audio-First Timing pod wideo |
| Weryfikacja głośności | `ffmpeg -af ebur128=framelog=quiet -f null -` | Potwierdzenie `-14.7 LUFS` |
| Napisy `.srt` | `whisper-cli -m ggml-large-v3-turbo-q5_0.bin -osrt -ml 42` | Dokładne napisy 100% offline (MIT) |

## Podsumowanie

1. Zastosowałeś zasadę **Audio-First Timing**: każda scena ma własny plik `.wav` wyrównany do standardu YouTube (**`-14,7 LUFS`**), a jej zmierzony czas z `ffprobe` steruje dokładnie czasem trwania klipu wideo.
2. Lokalny **`whisper-cli 1.9.5` (MIT)** wygenerował z zsyntetyzowanego lektora precyzyjny plik `napisy.srt` z limitem 42 znaków na linię (`-ml 42`).
3. W **Lekcji 3** wygenerujesz do tych czasów spójną wizualnie grafikę i animacje: **Ścieżkę A** (100% wektor/kod z pętlą samonaprawczą — działa błyskawicznie na NEO 8 GB) oraz **Ścieżkę B** (ilustracje lokalne z **FLUX.2 [klein] 4B** w `mflux` + ruch kamery Ken Burns)!

<!-- nawigacja -->

---

**Poprzednia lekcja:** [1. Architektura Fabryki Wideo i Scenopis JSON](01-architektura-i-scenopis-json.md) · **Następna lekcja:** [3. Grafika, animacje z kodu i pętla samonaprawcza](03-grafika-animacje-i-samonaprawa.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
