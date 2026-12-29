# Log weryfikacji — Moduł 20, Lekcja 2 (`02-scenariusz-lektor-lufs-srt.md`)

- **Data weryfikacji:** 2026-12-28
- **Środowisko:** Apple M4 Pro (48 GiB), macOS 27.3.1, `go 1.27.4`, `ffmpeg 9.0.2`, `whisper-cpp 1.9.5`, `mlx-audio 0.6.13`
- **Modele:** `mlx-community/Qwen3-TTS-12Hz-0.6B-CustomVoice-8bit` (Apache 2.0) + `ggml-large-v3-turbo-q5_0.bin` (MIT)
- **Kod:** `20-projekt-fabryka-wideo-youtube/code/02-fabryka-wideo-go/`

## Rzeczywiste wyniki uruchomienia na żywo

1. **Synteza TTS przez serwer Go z Modułu 19 + `ffprobe`:**
   - `s01`: `6.32 s`, `s02`: `7.76 s`, `s03`: `9.36 s`.
2. **Normalizacja głośności (`loudnorm=I=-14:TP=-1.5:LRA=11` + pomiar `ebur128`):**
   - Zmierzono zintegrowany poziom końcowego miksu: **`-14.7 LUFS`** (zgodne ze standardem YouTube `-14 LUFS`).
3. **Lokalny Whisper (`whisper-cli -osrt -ml 42`):**
   - Wygenerowano `/tmp/m14_studio/render/napisy.srt` z dokładnymi znacznikami czasu (np. `00:00:00,000 --> 00:00:02,710: Small language models run completely`).
