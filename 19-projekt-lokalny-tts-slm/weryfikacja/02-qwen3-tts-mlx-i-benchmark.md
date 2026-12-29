# Log weryfikacji — Moduł 19, Lekcja 2 (`02-qwen3-tts-mlx-i-benchmark.md`)

- **Data weryfikacji:** 2026-12-28
- **Środowisko:** Apple M4 Pro (48 GiB), macOS 27.3.1, `Python 3.12.16` (`uv 0.13.10`), `mlx 0.33.0`, `mlx-audio 0.6.13` (MIT), `soundfile 0.14.0`, `ffmpeg 9.0.2`
- **Modele (Apache 2.0):**
  - `mlx-community/Qwen3-TTS-12Hz-0.6B-CustomVoice-8bit` (SHA `049ef77f`)
  - `mlx-community/Qwen3-TTS-12Hz-1.7B-CustomVoice-8bit` (SHA `41d3337e`)

## 1. Testy jednostkowe i test mutacyjny (`normalizer.py`)

- Wykryty i naprawiony błąd podczas pierwszego uruchomienia testów: regex `\b(\d{1,4})\b` zamieniał cyfry rozdzielone kropką (`99.13.2026`); poprawiono na `(?<![.\d])(\d{1,4})(?![.\d])`.
- `uv run python -m unittest -v test_normalizer.py`: **3/3 OK** (`0.000s`).
- **Test mutacyjny:** zmiana `tys == 1` na `tys == 99` w `normalizer.py` została natychmiast wykryta (`MUTATION KILLED OK`), po czym mutację cofnięto i potwierdzono 3/3 OK.

## 2. Rzeczywiste wyniki benchmarku (ciepły cache SSD → RAM, `stream=True`)

- **NEO (`0.6B-CustomVoice-8bit`):**
  - Ładowanie: `0.875 s`, **TTFA: `0.256 s`**, generacja: `1.745 s`, długość WAV: `7.04 s` (`24000 Hz`, mono, `pcm_s16le`, `337964 B`), **RTF: `0.248`**.
  - `volumedetect`: `mean_volume: -25.7 dB`, `max_volume: -7.9 dB` (potwierdzono sygnał niebędący ciszą).
- **PRO (`1.7B-CustomVoice-8bit`):**
  - Ładowanie: `0.893 s`, **TTFA: `0.340 s`**, generacja: `1.565 s`, długość WAV: `5.12 s` (`24000 Hz`, mono, `pcm_s16le`, `245804 B`), **RTF: `0.306`**.
  - `volumedetect`: `mean_volume: -22.6 dB`, `max_volume: -7.7 dB` (potwierdzono sygnał niebędący ciszą).

## 3. Weryfikacja odsłuchowa (potwierdzona przez użytkownika)

- Techniczną poprawność obu WAV potwierdzono (`ffprobe` + `volumedetect`).
- **2026-12-29 (odsłuch użytkownika `afplay /tmp/m13_warm_06b.wav`):** potwierdzono czystą, naturalną mowę bez trzasków i ucięć.

## 4. Rozszerzenie PL (`chatterbox-multilingual-v3`) + odmiana polska w `normalizer.py` (2026-12-29)

- **Model PL (MIT):** `mlx-community/chatterbox-multilingual-v3` (SHA `03565773`, fp16) + 2 natywne referencje CC0 (`~/.cache/slm_tutorial/glosy_pl/{meski,zenski}.wav`).
- **Poprawki odmiany polskiej w `normalizer.py` po odsłuchu użytkownika:**
  - Daty w dopełniaczu (`15.03.2026` → `piętnastego marca dwa tysiące dwudziestego szóstego`).
  - Miejscownik po przyimku `w` (`w 100%` → `w stu procentach`, `w 8 GB` → `w ośmiu gigabajtach`) oraz dopełniacz po `do` (`do 0 zł` → `do zera złotych`).
  - Krótkie pauzy w skrótowcach (`i MIT` → `i, Em, Aj, Ti`, `API` → `Ej, Pi, Aj`, `SLM` → `Es, El, Em`).
- **Testy i mutacja:** `uv run python -m unittest -v test_normalizer.py test_router_worker.py` → **7/7 OK** (`0.001s`); test mutacyjny miejscownika (`w 100%`) → `MUTATION KILLED OK`; `sprawdz_lekcje.py slm-tutorial` → `OK: sprawdzono plików: 95, 0 błędów.`.
- **Regeneracja i weryfikacja Whisper PL (M14):** pełny render `/tmp/m14_studio_pl/render/odcinek_16x9.mp4` (`16.08s`, `-15.3 LUFS`), napisy Whisper potwierdzają czyste `Apache 2.0 i M.I.T.`, `w 8 GB pamięci`, `do 0 zł na stałe`.
- **2026-12-29 (ponowny odsłuch użytkownika — M13 głosy PL męski/żeński + M14 film PL 16:9):** potwierdzono `ok` dla obu (poprawna odmiana daty, miejscownika i pauz w skrótowcu `MIT`).
