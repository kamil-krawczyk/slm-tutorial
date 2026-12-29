# Log weryfikacji — Moduł 20, Lekcja 4 (`04-montaz-ffmpeg-16-9-i-shorts.md`)

- **Data weryfikacji:** 2026-12-28
- **Środowisko:** Apple M4 Pro (48 GiB), macOS 27.3.1, `go 1.27.4`, `ffmpeg 9.0.2`, `whisper-cpp 1.9.5`, `mlx-audio 0.6.13`
- **Kod:** `20-projekt-fabryka-wideo-youtube/code/02-fabryka-wideo-go/main.go`

## 1. Weryfikacja techniczna wygenerowanych plików MP4 (`ffprobe`)

- Pełny zimny przebieg 3 scen: **`15.39 s`** (TTS + `-14 LUFS` + audio ducking + Whisper `.srt` + montaż 16:9 + montaż 9:16 + metadane).
- `/tmp/m14_studio/render/odcinek_16x9.mp4`:
  - `stream`: `codec_name=h264`, `width=1920`, `height=1080`
  - `stream`: `codec_name=aac`, `sample_rate=48000`
  - `format`: `duration=22.666667`, `size=1012946` (~1.0 MiB)
- `/tmp/m14_studio/render/shorts_9x16.mp4`:
  - `stream`: `codec_name=h264`, `width=1080`, `height=1920`
  - `stream`: `codec_name=aac`, `sample_rate=48000`
  - `format`: `duration=22.666667`, `size=1123849` (~1.1 MiB)
- Głośność końcowego miksu z *audio ducking* (`sidechaincompress` + `loudnorm`): **`-14.7 LUFS`**.
- `youtube_metadane.txt`: potwierdzono wygenerowanie rozdziałów `00:00 100% Offline Privacy`, `00:05 Q4_K_M Quantization`, `00:13 Zero API Cost Forever`.

## 2. Weryfikacja wizualno-odsłuchowa (potwierdzona przez użytkownika + poprawka)

- **2026-12-29 (przegląd użytkownika obu MP4):** obraz, układ 16:9/9:16, napisy, przejścia `xfade` i *audio ducking* oceniono pozytywnie; wykryto jednak artefakt chrząknięcia/pauzy przed startem edytowanej sceny `s02` (`13.20 s` dla 14 słów).
- **Wprowadzona poprawka (`02-fabryka-wideo-go/main.go` + `main_test.go`):** dodano `silenceremove` przed `loudnorm` oraz bramkę tempa mowy `CzyTempoMowyPoprawne` (`1,3..4,5` słowa/s) z automatycznym ponawianiem syntezy TTS (4/4 testy PASS + test mutacyjny `MUTATION KILLED OK`).
- **Ponowny render `s02`:** czas sceny `s02` spadł z `13.20 s` do **`6.52 s`** (`2,15` słowa/s), a cały film `odcinek_16x9.mp4` (`21.43 s`, `-14.7 LUFS`) i `shorts_9x16.mp4` zostały odświeżone.

## 3. Weryfikacja pełnego polskiego przebiegu `-lang pl` (`Chatterbox Multilingual 4-bit`, 2026-12-29)

- Zmontowano 3-scenowy polski odcinek (`/tmp/m14_studio_pl/render/`) w **`9.44 s`**:
  - Głośność (`ebur128`): **`-14.2 LUFS`**.
  - `odcinek_16x9.mp4`: `1920×1080`, `h264`/`aac 48000 Hz`, `13.90 s`, `797 KiB`.
  - `shorts_9x16.mp4`: `1080×1920`, `h264`/`aac 48000 Hz`, `13.90 s`, `886 KiB`.
  - Polskie rozdziały (`00:00 Prywatność w 100% offline`, `00:04 Kwantyzacja Q4_K_M`, `00:09 Zero opłat za API`) i napisy `whisper-cli -l pl`.
  - Po wykryciu anglicyzmów (`Apache 2.0`, `MIT`) w transkrypcji `s03` dodano reguły fonetyczne do `normalizer.py` i odświeżono scenę `s03`.
