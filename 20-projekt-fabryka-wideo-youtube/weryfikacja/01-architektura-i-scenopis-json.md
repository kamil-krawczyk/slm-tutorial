# Log weryfikacji — Moduł 20, Lekcja 1 (`01-architektura-i-scenopis-json.md`)

- **Data weryfikacji:** 2026-12-28
- **Środowisko:** Apple M4 Pro (48 GiB), macOS 27.3.1, `go 1.27.4`, `llama-cpp 1.1.1`, `Qwen/Qwen3-4B-GGUF:Q4_K_M` (Apache 2.0)
- **Kod:** `20-projekt-fabryka-wideo-youtube/code/01-scenopis-json/`

## 1. Audyt licencji stosu Modułu 20 (HF API & PyPI)

- `Qwen/Qwen3-4B-GGUF` — `apache-2.0`
- `black-forest-labs/FLUX.2-klein-4B` (SHA `e7b7dc27`, `gated=False`) — `apache-2.0`
- `mflux 0.25.0` (PyPI) — `MIT`
- `manim 0.22.1` (PyPI) — `MIT`
- `whisper-cpp 1.9.5` + `ggml-large-v3-turbo-q5_0.bin` — `MIT`
- `ffmpeg 9.0.2`: potwierdzono obecność wszystkich potrzebnych filtrów: `loudnorm`, `sidechaincompress`, `xfade`, `zoompan`, `subtitles`, `ass`, `drawtext`.

## 2. Testy jednostkowe, mutacyjny i uruchomienie na żywo (`Qwen3-4B`)

- `go test -v ./...`: **2/2 PASS** (`0.331s`).
- **Test mutacyjny:** zamiana `!dozwTyp[sc.VisualType]` na `false` w `WalidujScenopis` została natychmiast wykryta (`MUTATION KILLED OK`), po czym mutację cofnięto i potwierdzono PASS.
- **Uruchomienie na żywo (`go run . -wyjscie /tmp/m14_studio/scenopis.json`):**
  - Wygenerowano poprawny 3-scenowy JSON (`s01`, `s02`, `s03`) w `17 s` (wliczając start `llama-server`), przeszedł `WalidujScenopis` bez błędów.
  - Uczciwie odnotowano drobną niedoskonałość językową małego modelu 4B w jednym punkcie slajdu (co uzasadnia etap redakcji *human-in-the-loop* w Lekcji 5).
