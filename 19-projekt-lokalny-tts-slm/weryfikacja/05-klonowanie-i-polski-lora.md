# Log weryfikacji — Moduł 19, Lekcja 5 (`05-klonowanie-i-polski-lora.md`)

- **Data weryfikacji:** 2026-12-28
- **Środowisko:** Apple M4 Pro (48 GiB), macOS 27.3.1, `Python 3.12.16`, `mlx 0.33.0`, `mlx-audio 0.6.13`, `ffmpeg 9.0.2`
- **Model (Apache 2.0):** `mlx-community/Qwen3-TTS-12Hz-0.6B-Base-8bit` (SHA `50f45ef0`)
- **Kod:** `19-projekt-lokalny-tts-slm/code/05-klonowanie-i-polski-lora/`

## 1. Zero-shot voice cloning na żywo (`klonuj_glos.py`)

- Próbka referencyjna: `/tmp/m13_warm_06b.wav` (`7.04 s`, `24 kHz`, mono).
- Wynik: `/tmp/m13_klon_06b.wav`:
  - Generacja: `3.055 s`, długość audio: `6.16 s`, **RTF: `0.496`** (2× szybciej niż czas rzeczywisty).
  - `ffprobe`: `pcm_s16le`, `24000 Hz`, `1 ch`, `295724 B`.
  - `volumedetect`: `mean_volume: -27.0 dB`, `max_volume: -10.9 dB` (poprawne, niebędące ciszą audio).

## 2. Testy jednostkowe korpusu (`przygotuj_korpus_pl.py`)

- `python3 -m unittest -v test_korpus.py`: **1/1 OK** (`0.002s`) — potwierdzono odrzucanie błędnego próbkowania (`16 kHz`) i zbyt krótkich nagrań (`0.4 s`), normalizację polskiego tekstu (`8 GB -> osiem gigabajtów`) oraz zapis `train.jsonl` i `valid.jsonl`.
- Uczciwe zastrzeżenie: pełny wielogodzinny trening LoRA polskiego głosu wymaga zewnętrznego wielogodzinnego korpusu audio (nie pobierano wielogigabajtowych korpusów głosowych w tej sesji); zweryfikowano na żywo zero-shot cloning `Qwen3-TTS-0.6B-Base-8bit` oraz walidację korpusu + licencje `ResembleAI/chatterbox` (MIT) i `onnx-community/chatterbox-multilingual-ONNX` (MIT).

## 3. Weryfikacja na żywo polskiego silnika `mlx-community/chatterbox-4bit` (2026-12-29)

- Repozytorium: `mlx-community/chatterbox-4bit` (SHA `f1d7b969`, `apache-2.0`, `multilingual: True`, pochodna MIT `ResembleAI/chatterbox`).
- Pomiary (ciepły cache, `normalizuj_tekst_pl`): ładowanie **`0.864 s`**, TTFA **`2.156 s`**, generacja **`4.129 s`** dla **`8.000 s`** polskiej mowy (`24000 Hz`, mono, `mean_volume -17.6 dB`), **RTF `0.516`**.
- Weryfikacja zwrotna `whisper-cli -l pl`: *"Dnia 15 marca 2026 uruchamiamy lokalnego rektora na laptopie 8 GB RAM. Koszt to 0 złotych i 100% prywatności."*
- Zostawiono plik `/tmp/m13_chatterbox_pl.wav` do odsłuchu użytkownika (`afplay`).

## 4. Weryfikacja odsłuchowa (potwierdzona przez użytkownika)

- **2026-12-29 (odsłuch użytkownika `afplay /tmp/m13_klon_06b.wav`):** potwierdzono czystą mowę oraz wyraźne zachowanie barwy głosu z próbki referencyjnej.

## 5. Dwuetapowe projektowanie własnej barwy polskiego lektora SIP (`zaprojektuj_glos_pl.py`, 2026-12-29)

- **Modele (100% Commercial-Safe):**
  - Etap 1: `mlx-community/Qwen3-TTS-12Hz-1.7B-VoiceDesign-8bit` (SHA `f90d6177`, `license:apache-2.0`).
  - Etap 2: `mlx-community/chatterbox-multilingual-v3` (SHA `03565773`, `license:mit`, `lang_code="pl"`, `cfg_weight=0.25`, `exaggeration=0.25`).
- **Testy jednostkowe i mutacja (wykryty i naprawiony realny błąd):** test `test_obsuguje_wlasny_slownik_operatora` wykrył, że regex `(?![.\d])` w `normalizer.py` blokował zamianę liczby przed kropką kończącą zdanie (`peron 2.`); poprawiono na `(?!\.\d|\d)` oraz dodano obsługę form porządkowych `peron 1..9` / `tor 1..9`. Pełny pakiet: **11/11 OK** (`0.003s`), test mutacyjny usunięcia reguły `\bONZ\b` → **`MUTATION KILLED OK (SIP ONZ rule)`**.
- **Rzeczywiste wyniki na żywo (Apple M4 Pro, `mlx 0.33.0`, `mlx-audio 0.6.13`, `ffmpeg 9.0.2`):**
  - Etap 1 (`VoiceDesign` → `~/.cache/slm_tutorial/glosy_pl/lektor_sip.wav`): `10.48 s` audio w `3.082 s` (**RTF `0.294`**), `pcm_s16le`, `24000 Hz`, mono, `503 084 B`, `mean_volume: -24.0 dB`, `max_volume: -3.9 dB`.
  - Etap 2 (`Chatterbox v3 PL`, hybryda `Conditionals(t3=conds_pl.t3, gen=conds_barwa.gen)`, `temperature=0.45`, `cfg_weight=0.50`, `exaggeration=0.25`): `9.48 s` audio w `4.884 s` (**RTF `0.515`**).
  - Etap 3 (Mastering SIP `ffmpeg`: `highpass=f=85,equalizer=f=3200:t=q:w=1.2:g=4,acompressor=threshold=-20dB:ratio=3:attack=4:release=50,loudnorm=I=-14:TP=-1.5:LRA=7` → `/tmp/m13_lektor_sip_pl.wav`): `9.48 s`, `pcm_s16le`, `24000 Hz`, mono, `455 118 B`, `mean_volume: -17.2 dB`, `max_volume: -1.5 dB`.
  - **Weryfikacja zwrotna `whisper-cli` (`ggml-large-v3-turbo-q5_0.bin`, `-l pl`):** *„Następna stacja, Rondo ONZ, przesiadka na linię M2 oraz pociągi SKM. Prosimy zachować ostrożność przy wysiadaniu.”* (100% zgodności słowo w słowo, `fallbacks = 0`).
- **2026-12-29 (odsłuch porównawczy A/B/C/D użytkownika):** pierwsza wersja (EN `ref_audio` + przecinki w `ONZ`/`SKM`) miała angielski akcent (*„poszimy”*) i zbyt długie pauzy w skrótowcach; w teście A/B/C/D użytkownik wybrał **Wariant D** (hybryda `t3=PL` + `gen=VoiceDesign`, `temperature=0.45`, `cfg_weight=0.50`, skrótowce rozdzielane spacjami, EQ `3.2 kHz +4 dB`) jako zdecydowanie najlepszy — utrwalono jako domyślny tryb w `zaprojektuj_glos_pl.py` i Lekcji 5.
