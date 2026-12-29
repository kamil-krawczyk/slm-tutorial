---
id: 13-05-klonowanie-i-polski-lora
title: "Klonowanie głosu (Zero-Shot) i język polski: LoRA (PRO → NEO) + Chatterbox Multilingual"
difficulty: zaawansowany
section: "Moduł 19: Projekt praktyczny — Lokalny TTS oparty na SLM i Aplikacja Lektorska"
prerequisites:
  - "Moduł 8 (Fine-tuning LoRA w MLX)"
  - "Moduł 19, Lekcja 2 (Silnik Qwen3-TTS w MLX)"
---

## Informacje o module

- **Poziom:** Zaawansowany
- **Cel:** Uruchomić **zero-shot voice cloning** na `Qwen3-TTS-12Hz-0.6B-Base-8bit` (Apache 2.0) z krótkiej próbki głosu (3–7 s), zbudować **pipeline przygotowania polskiego korpusu i fine-tuningu LoRA (PRO 48 GB → NEO 8 GB)**, uruchomić gotowy polski silnik **Chatterbox Multilingual v3 (MIT)** oraz **zaprojektować własną, unikalną barwę polskiego lektora z samego opisu tekstowego** (`Qwen3-TTS VoiceDesign` → `Chatterbox v3 PL` → mastering akustyczny SIP w `ffmpeg`).
- **Wymagany profil sprzętowy:**
  - **NEO (8 GB):** zero-shot voice cloning na `Qwen3-TTS-12Hz-0.6B-Base-8bit` (~1,31 GB), uruchamianie gotowego polskiego adaptera LoRA lub silnika `Chatterbox Multilingual v3` z własną próbką głosu (np. zaprojektowaną wcześniej w `VoiceDesign`).
  - **PRO (48 GB):** pełny trening adaptera **LoRA** na `Qwen3-TTS-12Hz-0.6B-Base` / `1.7B-Base` oraz projektowanie syntetycznych barw głosu w `Qwen3-TTS-12Hz-1.7B-VoiceDesign-8bit` (~3,08 GB, Apache 2.0).
- **Czas realizacji:** ~60 minut.

## Dwa problemy zamykające projekt „Lokalny Lektor SLM”

W Lekcjach 2–4 zbudowałeś działający, w pełni lokalny stos: `Qwen3-TTS` (MLX) → serwer streamingowy w Go → aplikacja desktopowa Flutter. Zostały dwa kluczowe wyzwania z realnych wdrożeń komercyjnych (w tym pod nasz finałowy Moduł 20 — Fabrykę Wideo YouTube):

1. **Własna barwa głosu marki (*Zero-Shot Voice Cloning*):** zamiast korzystać z jednego z 9 wbudowanych głosów `CustomVoice`, chcesz, żeby aplikacja (lub kanał YouTube) mówiła **twoim własnym głosem** — albo głosem aktora, od którego masz pisemną licencję na wykorzystanie barwy głosu.
2. **Naturalny język polski:** jak widzieliśmy w Lekcji 2 (`model.get_supported_languages()`), oficjalna lista 10 języków `Qwen3-TTS` nie obejmuje polskiego z pudełka (`chinese`, `english`, `german`, `italian`, `portuguese`, `spanish`, `japanese`, `korean`, `french`, `russian`). Pokażemy więc obie produkcyjne drogi:
   - **Droga 1 (Szybka, 0 godzin treningu):** integracja z **Chatterbox Multilingual (MIT)** (23 języki, w tym natywny polski `pl` + klonowanie głosu) lub zewnętrznym procesem **Piper** z głosami MIT (`rhasspy/piper-voices`).
   - **Droga 2 (Własna przewaga / *Moat*, PRO 48 GB → NEO 8 GB):** przygotowanie zwalidowanego polskiego korpusu WAV (`24 kHz`, mono) + znormalizowanych transkrypcji JSONL i dotrenowanie adaptera **LoRA** na `Qwen3-TTS-12Hz-0.6B-Base`, który następnie kwantyzujesz do 8-bit/4-bit pod laptopy NEO 8 GB.

> [!IMPORTANT]
> **Etyka i prawo przy klonowaniu głosu:** w Polsce i Unii Europejskiej (RODO + kodeks cywilny + AI Act) głos jest daną biometryczną i dobrem osobistym. Klonuj wyłącznie **swój własny głos** albo głos lektora na podstawie wyraźnej, pisemnej umowy licencyjnej określającej pola eksploatacji!

## 1. Zero-shot voice cloning na `Qwen3-TTS-12Hz-0.6B-Base-8bit`

Wariant **`Base`** (`mlx-community/Qwen3-TTS-12Hz-0.6B-Base-8bit`, Apache 2.0, SHA `50f45ef0`) działa w trybie **ICL (*In-Context Learning*)**: podajesz mu krótką, czystą próbkę głosu (`ref_audio`: 3–7 sekund, bez szumu tła i bez pogłosu) wraz z jej dokładną transkrypcją (`ref_text`). Enkoder kodeka `12Hz` zamienia twoją próbkę na prefiks tokenów audio, a mały Transformer `0.6B` kontynuuje mowę tym samym głosem, wypowiadając zupełnie nowe zdanie!

Oto kompletny skrypt `klonuj_glos.py` z katalogu `19-projekt-lokalny-tts-slm/code/05-klonowanie-i-polski-lora/`:

```python
# plik: 05-klonowanie-i-polski-lora/klonuj_glos.py
"""Zero-shot voice cloning w MLX na Qwen3-TTS-12Hz-0.6B-Base-8bit (Apache 2.0)."""

from __future__ import annotations

import argparse
import os
import time
from pathlib import Path

import numpy as np
import soundfile as sf
from mlx_audio.tts.utils import load_model


def klonuj_glos(
    model_id: str,
    ref_audio: Path,
    ref_text: str,
    docelowy_tekst: str,
    jezyk: str,
    wyjscie_wav: Path,
) -> dict[str, float | int | str]:
    """Klonuje barwę głosu z 3-5s próbki ref_audio (ICL / zero-shot) i zapisuje WAV."""
    if not ref_audio.exists():
        raise FileNotFoundError(f"Brak pliku referencyjnego: {ref_audio}")

    t0 = time.perf_counter()
    model = load_model(model_id)
    czas_load = time.perf_counter() - t0

    t1 = time.perf_counter()
    probki: list[np.ndarray] = []
    sr = int(getattr(model, "sample_rate", 24000))
    for wynik in model.generate(
        text=docelowy_tekst,
        ref_audio=str(ref_audio),
        ref_text=ref_text,
        lang_code=jezyk,
    ):
        arr = np.asarray(wynik.audio, dtype=np.float32).reshape(-1)
        if arr.size > 0:
            probki.append(arr)
        if getattr(wynik, "sample_rate", None):
            sr = int(wynik.sample_rate)

    czas_gen = time.perf_counter() - t1
    if not probki:
        raise RuntimeError("Klonowanie głosu nie wygenerowało próbek audio.")

    calosc = np.concatenate(probki)
    dlugosc_s = float(calosc.size) / float(sr)
    wyjscie_wav.parent.mkdir(parents=True, exist_ok=True)
    sf.write(str(wyjscie_wav), calosc, sr, subtype="PCM_16")
    return {
        "model": model_id,
        "czas_load_s": round(czas_load, 3),
        "czas_gen_s": round(czas_gen, 3),
        "dlugosc_s": round(dlugosc_s, 3),
        "rtf": round(czas_gen / dlugosc_s, 3),
        "plik": str(wyjscie_wav),
    }


def main() -> None:
    parser = argparse.ArgumentParser(description="Zero-shot voice cloning (Qwen3-TTS-12Hz-Base MLX)")
    parser.add_argument("--model", default="mlx-community/Qwen3-TTS-12Hz-0.6B-Base-8bit")
    parser.add_argument("--ref-audio", required=True, help="Ścieżka do próbki głosu (3-5 s, WAV 24 kHz)")
    parser.add_argument("--ref-text", required=True, help="Dokładna transkrypcja próbki referencyjnej")
    parser.add_argument("--tekst", required=True, help="Nowy tekst do wygłoszenia sklonowanym głosem")
    parser.add_argument("--jezyk", default="english", help="Kod języka (np. english, auto)")
    parser.add_argument("--wyjscie", default="/tmp/m13_klon.wav", help="Plik wyjściowy WAV")
    args = parser.parse_args()

    os.environ.setdefault("TOKENIZERS_PARALLELISM", "false")
    w = klonuj_glos(
        model_id=args.model,
        ref_audio=Path(args.ref_audio),
        ref_text=args.ref_text,
        docelowy_tekst=args.tekst,
        jezyk=args.jezyk,
        wyjscie_wav=Path(args.wyjscie),
    )
    print(f"Model:        {w['model']}")
    print(f"Generacja:    {w['czas_gen_s']} s | Długość: {w['dlugosc_s']} s | RTF: {w['rtf']}")
    print(f"Zapisano WAV: {w['plik']}")


if __name__ == "__main__":
    main()
```

### Uruchomienie na żywo i pomiary klonowania

Użyliśmy próbki referencyjnej wygenerowanej w Lekcji 2 (`/tmp/m13_warm_06b.wav`, `7,04 s`, `24 kHz`) i kazaliśmy modelowi `Qwen3-TTS-12Hz-0.6B-Base-8bit` wypowiedzieć zupełnie nowe zdanie w 100% offline:

```console
# katalog: 19-projekt-lokalny-tts-slm/code/02-silnik-qwen3-tts-mlx
uv run python ../05-klonowanie-i-polski-lora/klonuj_glos.py \
  --model mlx-community/Qwen3-TTS-12Hz-0.6B-Base-8bit \
  --ref-audio /tmp/m13_warm_06b.wav \
  --ref-text "Local small language models run privately on your laptop with zero cloud latency." \
  --tekst "This cloned voice speaks a brand new sentence completely offline on Apple Silicon." \
  --jezyk english \
  --wyjscie /tmp/m13_klon_06b.wav
```

Rzeczywisty wynik weryfikacji na M4 Pro (48 GiB, MLX 0.33.0):

```text
Model:        mlx-community/Qwen3-TTS-12Hz-0.6B-Base-8bit
Generacja:    3.055 s | Długość: 6.16 s | RTF: 0.496
Zapisano WAV: /tmp/m13_klon_06b.wav
stream|codec_name=pcm_s16le|sample_rate=24000|channels=1
format|duration=6.160000|size=295724|bit_rate=384057
mean_volume: -27.0 dB | max_volume: -10.9 dB
```

**RTF `0,496`** oznacza **2× szybciej niż czas rzeczywisty** nawet z pełnym kodowaniem próbki referencyjnej w locie!

## 2. Fine-tuning pod język polski (PRO 48 GB → NEO 8 GB)

Dokładnie tak jak w **Module 8 (Fine-tuning LoRA)**, 90% sukcesu dotrenowania modelu TTS na język polski zależy od **higieny korpusu audio + tekstu**, a nie od magicznych hiperparametrów. Jedno nagranie ze złym próbkowaniem (`16 kHz` zamiast `24 kHz`), stereo zamiast mono, puste albo z nieprzetłumaczonymi skrótami (`15.03.2026`, `23%`, `PLN`) potrafi zepsuć gradienty całej epoki treningu.

Dlatego pierwszym krokiem jest deterministyczny, przetestowany skrypt `przygotuj_korpus_pl.py`, który:
1. Odczytuje nagłówki każdego pliku `.wav` (wymaga dokładnie `24 000 Hz`, `mono`, długości `1,5–15,0 s`),
2. Normalizuje wszystkie polskie transkrypcje przez nasz `normalizuj_tekst_pl` z Lekcji 2,
3. Dzieli oczyszczony korpus na **`train.jsonl` (90%)** i **`valid.jsonl` (10%)** w ustandaryzowanym formacie JSONL (gotowym zarówno pod oficjalny skrypt LoRA `Qwen3-TTS`, jak i pod trening w MLX na PRO 48 GB).

```python
# plik: 05-klonowanie-i-polski-lora/przygotuj_korpus_pl.py
"""Przygotowanie i walidacja polskiego korpusu WAV + JSONL pod fine-tuning LoRA Qwen3-TTS."""

from __future__ import annotations

import json
import sys
import wave
from dataclasses import dataclass
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "02-silnik-qwen3-tts-mlx"))
from normalizer import normalizuj_tekst_pl  # noqa: E402


@dataclass(frozen=True)
class ProbkaKorpusu:
    audio_path: str
    text: str
    duration_s: float
    sample_rate: int
    language: str = "pl"


def zmierz_wav(sciezka: Path) -> tuple[float, int, int]:
    """Odczytuje czas trwania (s), częstotliwość próbkowania i liczbę kanałów pliku WAV."""
    with wave.open(str(sciezka), "rb") as wf:
        sr = wf.getframerate()
        ch = wf.getnchannels()
        frames = wf.getnframes()
    if sr <= 0:
        raise ValueError(f"Niepoprawne sample_rate w {sciezka}: {sr}")
    return float(frames) / float(sr), sr, ch


def zbuduj_korpus_jsonl(
    rekordy: list[tuple[Path, str]],
    katalog_wyj: Path,
    min_s: float = 1.5,
    max_s: float = 15.0,
    wymagany_sr: int = 24000,
) -> tuple[list[ProbkaKorpusu], list[str]]:
    """Waliduje nagrania WAV, normalizuje polski tekst i zapisuje train.jsonl / valid.jsonl."""
    poprawne: list[ProbkaKorpusu] = []
    odrzucone: list[str] = []

    for sciezka, surowy_tekst in rekordy:
        if not sciezka.exists():
            odrzucone.append(f"{sciezka.name}: brak pliku")
            continue
        czas_s, sr, ch = zmierz_wav(sciezka)
        if ch != 1:
            odrzucone.append(f"{sciezka.name}: wymagane mono (1 ch), jest {ch}")
            continue
        if sr != wymagany_sr:
            odrzucone.append(f"{sciezka.name}: wymagane {wymagany_sr} Hz, jest {sr} Hz")
            continue
        if not (min_s <= czas_s <= max_s):
            odrzucone.append(f"{sciezka.name}: czas {czas_s:.2f}s poza zakresem [{min_s}, {max_s}]")
            continue
        tekst = normalizuj_tekst_pl(surowy_tekst)
        if len(tekst) < 8:
            odrzucone.append(f"{sciezka.name}: za krótki tekst po normalizacji")
            continue
        poprawne.append(
            ProbkaKorpusu(
                audio_path=str(sciezka),
                text=tekst,
                duration_s=round(czas_s, 3),
                sample_rate=sr,
            )
        )

    katalog_wyj.mkdir(parents=True, exist_ok=True)
    # 90% train / 10% valid (minimum 1 próbka w valid, jeśli >= 2 poprawne)
    podzial = max(1, int(len(poprawne) * 0.9)) if len(poprawne) >= 2 else len(poprawne)
    train_set = poprawne[:podzial]
    valid_set = poprawne[podzial:]

    for nazwa, zbior in [("train.jsonl", train_set), ("valid.jsonl", valid_set)]:
        with (katalog_wyj / nazwa).open("w", encoding="utf-8") as f:
            for p in zbior:
                f.write(
                    json.dumps(
                        {
                            "audio": p.audio_path,
                            "text": p.text,
                            "duration_s": p.duration_s,
                            "language": p.language,
                        },
                        ensure_ascii=False,
                    )
                    + "\n"
                )
    return poprawne, odrzucone
```

Test jednostkowy walidatora korpusu:

```python
# plik: 05-klonowanie-i-polski-lora/test_korpus.py
"""Testy jednostkowe walidacji i podziału polskiego korpusu pod LoRA TTS."""

import tempfile
import unittest
import wave
from pathlib import Path

from przygotuj_korpus_pl import zbuduj_korpus_jsonl


def _utworz_wav(sciezka: Path, sekundy: float, sr: int = 24000, ch: int = 1) -> None:
    liczba_klatek = int(sekundy * sr)
    with wave.open(str(sciezka), "wb") as wf:
        wf.setnchannels(ch)
        wf.setsampwidth(2)
        wf.setframerate(sr)
        wf.writeframes(b"\x00\x00" * liczba_klatek * ch)


class TestKorpusPL(unittest.TestCase):
    def test_waliduje_i_dzieli_korpus(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            ok1 = root / "ok1.wav"
            ok2 = root / "ok2.wav"
            zly_sr = root / "zly_sr.wav"
            za_krotki = root / "krotki.wav"

            _utworz_wav(ok1, 3.0, sr=24000, ch=1)
            _utworz_wav(ok2, 4.5, sr=24000, ch=1)
            _utworz_wav(zly_sr, 3.0, sr=16000, ch=1)
            _utworz_wav(za_krotki, 0.4, sr=24000, ch=1)

            poprawne, odrzucone = zbuduj_korpus_jsonl(
                [
                    (ok1, "Dnia 15.03.2026 uruchamiamy model 8 GB."),
                    (ok2, "Lokalny lektor działa w 100% offline."),
                    (zly_sr, "Ten plik ma złe próbkowanie 16 kHz."),
                    (za_krotki, "Za krótkie nagranie."),
                ],
                root / "out",
            )
            self.assertEqual(len(poprawne), 2)
            self.assertEqual(len(odrzucone), 2)
            self.assertIn("osiem gigabajtów", poprawne[0].text)
            self.assertTrue((root / "out" / "train.jsonl").exists())
            self.assertTrue((root / "out" / "valid.jsonl").exists())


if __name__ == "__main__":
    unittest.main()
```

### Przepływ treningu LoRA (PRO 48 GB) → wdrożenie na NEO (8 GB)

Gdy zbierzesz **30–120 minut** czystych polskich nagrań jednego lektora (lub otwarty polski korpus na licencji CC0 / CC-BY, np. polskie zbiory OpenSLR / Common Voice po filtracji jakościowej i konwersji do `24 kHz mono` przez `ffmpeg -i wej.mp3 -ar 24000 -ac 1 -c:a pcm_s16le wyj.wav`):

1. **Przygotowanie danych:** przepuszczasz katalog nagrań przez `przygotuj_korpus_pl.py` → dostajesz `train.jsonl` i `valid.jsonl`.
2. **Ekstrakcja tokenów kodeka `12Hz`:** enkoder `Qwen3-TTS-Tokenizer-12Hz` zamienia każdy plik `.wav` na dyskretną sekwencję tokenów audio (robi się to raz przed treningiem — oszczędzasz 80% czasu GPU!).
3. **Trening LoRA na PRO (48 GB):** trenujesz wyłącznie warstwy projekcji uwagi (`q_proj`, `v_proj`, `k_proj`, `o_proj`, ranga `r=16`, `learning_rate=2e-5`, 3–5 epok) na bazie `Qwen/Qwen3-TTS-12Hz-0.6B-Base` (Apache 2.0) — wagi samego kodeka 12Hz pozostają **zamrożone**!
4. **Scalenie i kwantyzacja pod NEO (8 GB):** scalasz wytrenowane wagi LoRA z bazą `0.6B` i kwantyzujesz wynik do `8-bit` / `4-bit` w MLX — gotowy model zajmuje ~1,3 GiB (8-bit) lub ~0,8 GiB (4-bit) i wrzucasz jego ścieżkę bezpośrednio w `--model` do naszego `tts_worker.py` z Lekcji 3!

## 3. Gotowe polskie silniki bez treningu (Chatterbox Multilingual v3 [MIT] i Piper)

Nie musisz czekać na trening LoRA, żeby już dziś mieć naturalnego polskiego lektora w 100% offline i bezpiecznego komercyjnie — i to w tym samym środowisku `mlx-audio` oraz z dynamicznym routingiem `PL ⇄ EN` z Lekcji 3!

- **Chatterbox Multilingual v3 w MLX (`mlx-community/chatterbox-multilingual-v3`, SHA `03565773`, MIT, na bazie `ResembleAI/chatterbox`):** obsługuje **23 języki z pudełka, w tym natywny polski (`lang_code="pl"`)** oraz klonowanie dowolnej barwy głosu z krótkiej próbki WAV (`ref_audio`). W przeciwieństwie do starszych, 4-bitowych konwersji z zaszytym angielskim plikiem `conds.safetensors` (gdzie angielski akcent „przebijał” do polskiej mowy), pełnoprecyzyjny wariant `v3` nie ma wbudowanego angielskiego lektora i wymaga podania czystej referencji `ref_audio` — u nas są to dwa natywne polskie głosy CC0 (`meski.wav` i `zenski.wav` w `~/.cache/slm_tutorial/glosy_pl/`) albo dowolny własny plik WAV!
- **Piper (klasyczny VITS + głosy `rhasspy/piper-voices`, CC0/MIT):** polski głos `pl_PL-gosia-medium` lub `pl_PL-darkman-medium` działa 15–30× szybciej niż czas rzeczywisty na samym CPU (kluczowe na najtańszych maszynach bez GPU). Uruchamiamy go wyłącznie jako zewnętrzny, odizolowany proces CLI (zgodnie z zasadą licencyjną z Lekcji 1 — nie linkujemy biblioteki GPL `piper-tts` wewnątrz własnej aplikacji).
- **Wspólny kontrakt serwera Go:** nasz `RouterModeliMLX` z Lekcji 3 automatycznie kieruje `"lang_code": "pl"` na **`mlx-community/chatterbox-multilingual-v3`**, a `"lang_code": "english"` na **`Qwen3-TTS-12Hz`** — bez żadnych zmian po stronie aplikacji Flutter ani fabryki wideo z Modułu 20!

## 4. Projektowanie własnej barwy polskiego głosu z opisu (`VoiceDesign` → `Chatterbox v3 PL` → mastering SIP)

Wyobraź sobie realne zlecenie komercyjne: budujesz **System Informacji Pasażerskiej (SIP)** dla kolei lub komunikacji miejskiej (albo aplikację z unikalnym głosem marki) i potrzebujesz **chrapliwego, głębokiego, dojrzałego głosu męskiego lektora**, który czyta nazwy stacji po polsku — bez zatrudniania aktora głosowego i bez ryzyka praw do wizerunku/głosu realnej osoby.

Pojawia się jednak praktyczna bariera:
- **`Qwen3-TTS-12Hz-1.7B-VoiceDesign-8bit` (Apache 2.0, SHA `f90d6177`)** potrafi wykreować niemal dowolną barwę głosu z samego opisu tekstowego (*„dojrzały 55-letni baryton z lekką chropowatością, spokojny ton zapowiedzi dworcowych”*), ale nie obsługuje języka polskiego.
- **`Chatterbox Multilingual v3` (MIT)** świetnie mówi po polsku i wiernie przenosi barwę głosu z 5–10 sekundowej próbki `ref_audio`, ale nie potrafi wymyślić nowej barwy głosu z opisu.

Rozwiązaniem produkcyjnym jest **dwuetapowy pipeline z izolacją pamięci MLX** oraz **trzeci krok — mastering akustyczny pod głośniki SIP w `ffmpeg`**:

```mermaid
flowchart LR
    Opis["Opis barwy głosu (chrapliwy baryton 55+)"] --> VD["Etap 1: Qwen3-TTS VoiceDesign (Apache 2.0, MLX 8-bit)"]
    VD --> RefBarwa["Barwa S3Gen (lektor_sip.wav, 24 kHz)"]
    RefPL["Natywna fonetyka PL (T3: meski.wav lub własne 5 s PL)"] --> CB["Etap 2: Chatterbox v3 PL (hybryda t3=PL + gen=VoiceDesign, temp=0.45)"]
    RefBarwa --> CB
    Tekst["Komunikat PL + SLOWNIK_SIP_PL (O En Zet, Es Ka Em, perony)"] --> CB
    CB --> FF["Etap 3: Mastering SIP (ffmpeg: highpass 85 Hz, 3.2 kHz +4 dB, -14 LUFS)"]
    FF --> Out["Gotowy komunikat WAV (100% offline i Commercial-Safe)"]
```

Dlaczego te trzy szczegóły decydują o jakości efektu końcowego?

1. **Hybrydowe kondycjonowanie `Conditionals(t3=conds_pl.t3, gen=conds_barwa.gen)` + niskie `temperature=0.45`:** wewnątrz `Chatterbox` próbka referencyjna zasila **dwa niezależne moduły**: transformer `t3` (odpowiedzialny za fonetykę, akcent i rytm języka) oraz wokoder `s3gen` (`gen`, odpowiedzialny za barwę głosu, chrypkę i wiek). Jeśli podasz angielską próbkę `VoiceDesign` do obu modułów naraz, angielski akcent przenika do `t3` (miękkie `r`, np. *„poszimy”* zamiast wyraźnego *„prosimy”*), a wyzerowanie `cfg_weight=0.0` wprowadza przesłuchy. Rozdzielenie `t3` (z natywnej polskiej próbki `--probka-fonetyka-pl`) od `gen` (z zaprojektowanego `lektor_sip.wav`) w połączeniu z niskim `temperature=0.45` i `cfg_weight=0.50` zachowuje chrapliwy, głęboki baryton, a jednocześnie utwardza polską wymowę! *(Wskazówka produkcyjna: jeśli potrzebujesz jeszcze twardszego, radiowego `r` i kontrastu `rz/sz`, podmień domyślne syntetyczne `meski.wav` w `--probka-fonetyka-pl` na 5 sekund prawdziwego ludzkiego nagrania PL z wyraźnym `r` albo dotrenuj polski adapter LoRA z Sekcji 2).*
2. **Słownik domenowy stacji i przewoźników (`SLOWNIK_SIP_PL`) — spacje zamiast przecinków:** nazwy przystanków są pełne pułapek fonetycznych — *„pl. Wilsona”* w Warszawie czyta się *„plac Łilsona”*, a *„peron 2, tor 4”* w formie porządkowej (*„peron drugi, tor czwarty”*). Kluczowa pułapka przy skrótowcach (`ONZ`, `SKM`, `PKP`): **nie wstawiaj między literami przecinków** (`O, En, Zet`), bo TTS robi wtedy zbyt długą pauzę oddechową zdania (~400 ms). Zapis ze samymi spacjami (`O En Zet`, `Es Ka Em`, `Pe Ka Pe`) daje naturalne, krótkie oddzielenie liter bez nienaturalnych przerw.
3. **Mastering akustyczny SIP (`ffmpeg`) i ponowne użycie próbki:** zbyt chrapliwy głos bez korekcji traci w hałaśliwym pojeździe spółgłoski syczące (`s, sz, cz, ś`). Filtr górnoprzepustowy `highpass=f=85` (usuwa dudnienie głośników), podbicie prezencji `3,2 kHz` (`+4 dB`), lekki kompresor radiowy `3:1` oraz `loudnorm` do `-14 LUFS` sprawiają, że komunikaty są krystalicznie wyraźne i mają identyczną głośność na każdej stacji. A co najważniejsze — **Etap 1 (`VoiceDesign`) uruchamiasz tylko raz**, zapisując próbkę w `~/.cache/slm_tutorial/glosy_pl/lektor_sip.wav`. Kolejne 500 nazw stacji generujesz flagą `--uzyj-istniejacej-probki`!

Poniżej kompletny skrypt `zaprojektuj_glos_pl.py` oraz jego testy jednostkowe `test_zaprojektuj_glos.py` z katalogu `19-projekt-lokalny-tts-slm/code/05-klonowanie-i-polski-lora/`:

<details><summary>Pełny kod: <code>05-klonowanie-i-polski-lora/zaprojektuj_glos_pl.py</code></summary>

```python
# plik: 05-klonowanie-i-polski-lora/zaprojektuj_glos_pl.py
"""Dwuetapowy generator własnego polskiego głosu: VoiceDesign (barwa S3Gen) + natywna polska fonetyka (T3) + mastering SIP."""

from __future__ import annotations

import argparse
import gc
import os
import re
import shutil
import subprocess
import sys
import time
from pathlib import Path

import numpy as np
import soundfile as sf

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "02-silnik-qwen3-tts-mlx"))
from normalizer import normalizuj_tekst_pl  # noqa: E402

DOMYSLNY_MODEL_DESIGN = "mlx-community/Qwen3-TTS-12Hz-1.7B-VoiceDesign-8bit"
DOMYSLNY_MODEL_PL = "mlx-community/chatterbox-multilingual-v3"

DOMYSLNY_OPIS_GLOSU = (
    "Mature 55-year-old man, deep resonant baritone with a slight warm rasp and gravelly texture, "
    "calm authoritative railway station announcer tone, crisp articulation, slow steady pacing, studio quality."
)
DOMYSLNY_TEKST_BAZOWY_EN = (
    "Attention please. The next express train to the central station will depart from platform four "
    "in five minutes. Please stand clear of the closing doors and mind the gap."
)

# Skrótowce rozdzielamy spacjami (bez przecinków!), aby zachować naturalną, krótką pauzę między literami.
SLOWNIK_SIP_PL: dict[str, str] = {
    r"\b[Pp]l\.\s*Wilsona\b": "plac Łilsona",
    r"\b[Pp]l\.\s+": "plac ",
    r"\b[Aa]l\.\s+Jerozolimskie\b": "Aleje Jerozolimskie",
    r"\b[Aa]l\.\s+": "aleja ",
    r"\bONZ\b": "O En Zet",
    r"\bPKP\b": "Pe Ka Pe",
    r"\bSKM\b": "Es Ka Em",
    r"\bM1\b": "Em jeden",
    r"\bM2\b": "Em dwa",
}

_PORZADKOWE_PERON: dict[int, str] = {
    1: "pierwszy",
    2: "drugi",
    3: "trzeci",
    4: "czwarty",
    5: "piąty",
    6: "szósty",
    7: "siódmy",
    8: "ósmy",
    9: "dziewiąty",
}


def normalizuj_komunikat_sip(tekst: str, slownik_wlasny: dict[str, str] | None = None) -> str:
    """Przygotowuje polski komunikat pasażerski (nazwy stacji, skrótowce przewoźników, perony, tory)."""
    wynik = tekst.strip()
    reguly = dict(SLOWNIK_SIP_PL)
    if slownik_wlasny:
        reguly.update(slownik_wlasny)

    for wzorzec, zamiana in reguly.items():
        wynik = re.sub(wzorzec, zamiana, wynik)

    # Naturalna polska forma porządkowa dla peronów i torów (np. "peron 2" -> "peron drugi")
    wynik = re.sub(
        r"\b([Pp]eron|[Tt]or)\s+([1-9])\b",
        lambda m: f"{m.group(1)} {_PORZADKOWE_PERON[int(m.group(2))]}",
        wynik,
    )

    return normalizuj_tekst_pl(wynik)


def zbuduj_filtr_mastering_sip() -> str:
    """Zwraca łańcuch filtrów ffmpeg podbijający wyrazistość spółgłosek i wyrównujący głośność SIP (-14 LUFS)."""
    return (
        "highpass=f=85,"
        "equalizer=f=3200:t=q:w=1.2:g=4,"
        "acompressor=threshold=-20dB:ratio=3:attack=4:release=50,"
        "loudnorm=I=-14:TP=-1.5:LRA=7"
    )


def _zwolnij_pamiec_mlx() -> None:
    """Zwalnia pamięć zunifikowaną MLX między etapami, aby nie trzymać dwóch dużych modeli naraz."""
    gc.collect()
    try:
        import mlx.core as mx

        mx.clear_cache()
    except Exception:
        pass


def zaprojektuj_probke_bazowa(
    opis_glosu: str,
    wyjscie_ref_wav: Path,
    model_id: str = DOMYSLNY_MODEL_DESIGN,
    tekst_bazowy_en: str = DOMYSLNY_TEKST_BAZOWY_EN,
) -> dict[str, float | int | str]:
    """Etap 1: generuje syntetyczną próbkę barwy głosu WAV z samego opisu (Qwen3-TTS VoiceDesign)."""
    from mlx_audio.tts.utils import load_model

    t0 = time.perf_counter()
    model = load_model(model_id)
    czas_load = time.perf_counter() - t0

    t1 = time.perf_counter()
    probki: list[np.ndarray] = []
    sr = int(getattr(model, "sample_rate", 24000))
    for wynik in model.generate_voice_design(
        text=tekst_bazowy_en,
        instruct=opis_glosu,
        language="english",
    ):
        arr = np.asarray(wynik.audio, dtype=np.float32).reshape(-1)
        if arr.size > 0:
            probki.append(arr)
        if getattr(wynik, "sample_rate", None):
            sr = int(wynik.sample_rate)
    czas_gen = time.perf_counter() - t1

    del model
    _zwolnij_pamiec_mlx()

    if not probki:
        raise RuntimeError("VoiceDesign nie wygenerował próbek audio.")

    calosc = np.concatenate(probki)
    dlugosc_s = float(calosc.size) / float(sr)
    wyjscie_ref_wav.parent.mkdir(parents=True, exist_ok=True)
    sf.write(str(wyjscie_ref_wav), calosc, sr, subtype="PCM_16")
    return {
        "model": model_id,
        "czas_load_s": round(czas_load, 3),
        "czas_gen_s": round(czas_gen, 3),
        "dlugosc_s": round(dlugosc_s, 3),
        "rtf": round(czas_gen / dlugosc_s, 3),
        "plik": str(wyjscie_ref_wav),
    }


def syntezuj_po_polsku_z_referencja(
    tekst_pl: str,
    ref_barwa_wav: Path,
    wyjscie_wav: Path,
    ref_fonetyka_pl_wav: Path | None = None,
    model_id: str = DOMYSLNY_MODEL_PL,
    cfg_weight: float = 0.50,
    exaggeration: float = 0.25,
    temperature: float = 0.45,
    normalizuj_sip: bool = True,
) -> dict[str, float | int | str]:
    """Etap 2: syntezuje polski tekst w Chatterbox v3, rozdzielając polską fonetykę (T3) od zaprojektowanej barwy (S3Gen)."""
    if not ref_barwa_wav.exists():
        raise FileNotFoundError(f"Brak pliku referencyjnego barwy głosu: {ref_barwa_wav}")

    from mlx_audio.tts.models.chatterbox.chatterbox import Conditionals
    from mlx_audio.tts.utils import load_model

    tekst_wej = normalizuj_komunikat_sip(tekst_pl) if normalizuj_sip else tekst_pl.strip()

    t0 = time.perf_counter()
    model = load_model(model_id)
    czas_load = time.perf_counter() - t0
    sr = int(getattr(model, "sample_rate", 24000))

    # Hybrydowe kondycjonowanie: polski akcent T3 z ref_fonetyka_pl_wav + zaprojektowana barwa S3Gen z ref_barwa_wav
    tryb_hybrydowy = ref_fonetyka_pl_wav is not None and ref_fonetyka_pl_wav.exists()
    gen_kwargs: dict[str, object] = {
        "text": tekst_wej,
        "lang_code": "pl",
        "exaggeration": exaggeration,
        "temperature": temperature,
    }
    if tryb_hybrydowy:
        conds_pl = model.prepare_conditionals(str(ref_fonetyka_pl_wav), sr, exaggeration=exaggeration)
        conds_barwa = model.prepare_conditionals(str(ref_barwa_wav), sr, exaggeration=exaggeration)
        gen_kwargs["conds"] = Conditionals(t3=conds_pl.t3, gen=conds_barwa.gen)
        gen_kwargs["cfg_weight"] = cfg_weight
    else:
        gen_kwargs["ref_audio"] = str(ref_barwa_wav)
        gen_kwargs["cfg_weight"] = 0.0

    t1 = time.perf_counter()
    probki: list[np.ndarray] = []
    for wynik in model.generate(**gen_kwargs):
        arr = np.asarray(wynik.audio, dtype=np.float32).reshape(-1)
        if arr.size > 0:
            probki.append(arr)
        if getattr(wynik, "sample_rate", None):
            sr = int(wynik.sample_rate)
    czas_gen = time.perf_counter() - t1

    del model
    _zwolnij_pamiec_mlx()

    if not probki:
        raise RuntimeError("Chatterbox v3 PL nie wygenerował próbek audio.")

    calosc = np.concatenate(probki)
    dlugosc_s = float(calosc.size) / float(sr)
    wyjscie_wav.parent.mkdir(parents=True, exist_ok=True)
    sf.write(str(wyjscie_wav), calosc, sr, subtype="PCM_16")
    return {
        "model": model_id,
        "tryb": "hybryda(t3=PL, gen=VoiceDesign)" if tryb_hybrydowy else "cross-lingual(cfg=0.0)",
        "tekst_znormalizowany": tekst_wej,
        "czas_load_s": round(czas_load, 3),
        "czas_gen_s": round(czas_gen, 3),
        "dlugosc_s": round(dlugosc_s, 3),
        "rtf": round(czas_gen / dlugosc_s, 3),
        "plik": str(wyjscie_wav),
    }


def zastosuj_mastering_sip(wejscie_wav: Path, wyjscie_wav: Path) -> Path:
    """Etap 3 (opcjonalny): obróbka akustyczna ffmpeg pod głośniki informacji pasażerskiej (-14 LUFS)."""
    ffmpeg = shutil.which("ffmpeg")
    if not ffmpeg:
        raise RuntimeError("Nie znaleziono ffmpeg w PATH (uruchom w nix-shell).")
    wyjscie_wav.parent.mkdir(parents=True, exist_ok=True)
    cmd = [
        ffmpeg,
        "-y",
        "-i",
        str(wejscie_wav),
        "-af",
        zbuduj_filtr_mastering_sip(),
        "-ar",
        "24000",
        "-ac",
        "1",
        "-c:a",
        "pcm_s16le",
        str(wyjscie_wav),
    ]
    res = subprocess.run(cmd, capture_output=True, text=True)
    if res.returncode != 0:
        raise RuntimeError(f"Błąd ffmpeg podczas masteringu SIP: {res.stderr.strip()}")
    return wyjscie_wav


def main() -> None:
    parser = argparse.ArgumentParser(
        description="Projektowanie własnej barwy głosu z opisu (VoiceDesign -> hybryda Chatterbox v3 PL -> mastering SIP)"
    )
    parser.add_argument("--opis-glosu", default=DOMYSLNY_OPIS_GLOSU, help="Angielski opis barwy głosu dla VoiceDesign")
    parser.add_argument(
        "--probka-ref",
        default=str(Path.home() / ".cache" / "slm_tutorial" / "glosy_pl" / "lektor_sip.wav"),
        help="Ścieżka zapisu lub odczytu syntetycznej próbki barwy głosu (S3Gen)",
    )
    parser.add_argument(
        "--probka-fonetyka-pl",
        default=str(Path.home() / ".cache" / "slm_tutorial" / "glosy_pl" / "meski.wav"),
        help="Natywna polska próbka referencyjna dla fonetyki T3 (eliminuje obcy akcent z VoiceDesign)",
    )
    parser.add_argument(
        "--uzyj-istniejacej-probki",
        action="store_true",
        help="Pomiń Etap 1 (VoiceDesign) i użyj już zapisanej próbki z --probka-ref",
    )
    parser.add_argument(
        "--tekst-pl",
        default="Następna stacja: Rondo ONZ. Przesiadka na linię M2 oraz pociągi SKM. Prosimy zachować ostrożność przy wysiadaniu.",
        help="Polski komunikat do wygłoszenia zaprojektowanym głosem",
    )
    parser.add_argument("--cfg-weight", type=float, default=0.50, help="Waga CFG dla polskiego T3 (0.45-0.55 dla wyraźnej dykcji)")
    parser.add_argument("--exaggeration", type=float, default=0.25, help="Ekspresja emocji (0.20-0.30 dla spokojnego lektora SIP)")
    parser.add_argument("--temperature", type=float, default=0.45, help="Temperatura samplingu T3 (niższa = twardsze spółgłoski)")
    parser.add_argument("--wyjscie", default="/tmp/m13_lektor_sip_pl.wav", help="Docelowy plik WAV po polsku")
    parser.add_argument("--bez-masteringu", action="store_true", help="Pomiń Etap 3 (filtr akustyczny SIP w ffmpeg)")
    args = parser.parse_args()

    os.environ.setdefault("TOKENIZERS_PARALLELISM", "false")
    ref_path = Path(args.probka_ref)
    fonetyka_path = Path(args.probka_fonetyka_pl) if args.probka_fonetyka_pl else None
    out_path = Path(args.wyjscie)

    if not args.uzyj_istniejacej_probki or not ref_path.exists():
        print("[Etap 1/3] Projektowanie syntetycznej barwy głosu (Qwen3-TTS VoiceDesign)...")
        w1 = zaprojektuj_probke_bazowa(opis_glosu=args.opis_glosu, wyjscie_ref_wav=ref_path)
        print(
            f"  Referencja gotowa: {w1['plik']} "
            f"(długość={w1['dlugosc_s']}s, gen={w1['czas_gen_s']}s, RTF={w1['rtf']})"
        )
    else:
        print(f"[Etap 1/3] Pominięto — używam istniejącej próbki barwy: {ref_path}")

    surowy_pl = out_path if args.bez_masteringu else out_path.with_suffix(".raw.wav")
    print("[Etap 2/3] Synteza po polsku (Chatterbox Multilingual v3, MIT)...")
    w2 = syntezuj_po_polsku_z_referencja(
        tekst_pl=args.tekst_pl,
        ref_barwa_wav=ref_path,
        wyjscie_wav=surowy_pl,
        ref_fonetyka_pl_wav=fonetyka_path,
        cfg_weight=args.cfg_weight,
        exaggeration=args.exaggeration,
        temperature=args.temperature,
    )
    print(f"  Tryb kondycjonowania: {w2['tryb']}")
    print(f"  Tekst znormalizowany: {w2['tekst_znormalizowany']}")
    print(
        f"  Audio PL surowe:      {w2['plik']} "
        f"(długość={w2['dlugosc_s']}s, gen={w2['czas_gen_s']}s, RTF={w2['rtf']})"
    )

    if not args.bez_masteringu:
        print("[Etap 3/3] Mastering akustyczny SIP (ffmpeg highpass + 3.2 kHz + kompresor + -14 LUFS)...")
        zastosuj_mastering_sip(surowy_pl, out_path)
        surowy_pl.unlink(missing_ok=True)
        print(f"  Gotowy komunikat SIP: {out_path}")


if __name__ == "__main__":
    main()
```

</details>

Testy jednostkowe słownika SIP i filtrów masteringu:

```python
# plik: 05-klonowanie-i-polski-lora/test_zaprojektuj_glos.py
"""Testy jednostkowe słownika wymowy SIP oraz łańcucha masteringu z zaprojektuj_glos_pl.py."""

import unittest

from zaprojektuj_glos_pl import normalizuj_komunikat_sip, zbuduj_filtr_mastering_sip


class TestZaprojektujGlosSIP(unittest.TestCase):
    def test_normalizuje_nazwy_stacji_i_skroty_przewoznikow(self) -> None:
        wej = "Następna stacja: Rondo ONZ. Przesiadka na M2, SKM i PKP, kierunek pl. Wilsona oraz al. Jerozolimskie."
        wyj = normalizuj_komunikat_sip(wej)
        self.assertIn("O En Zet", wyj)
        self.assertIn("Em dwa", wyj)
        self.assertIn("Es Ka Em", wyj)
        self.assertIn("Pe Ka Pe", wyj)
        self.assertIn("plac Łilsona", wyj)
        self.assertIn("Aleje Jerozolimskie", wyj)

    def test_obsuguje_wlasny_slownik_operatora(self) -> None:
        wyj = normalizuj_komunikat_sip(
            "Następny przystanek: WKD Śródmieście, peron 2, tor 4.",
            slownik_wlasny={r"\bWKD\b": "Wu Ka De"},
        )
        self.assertIn("Wu Ka De Śródmieście", wyj)
        self.assertIn("peron drugi, tor czwarty.", wyj)

    def test_lancuch_masteringu_sip_zawiera_kluczowe_filtry(self) -> None:
        filtr = zbuduj_filtr_mastering_sip()
        self.assertIn("highpass=f=85", filtr)
        self.assertIn("equalizer=f=3200", filtr)
        self.assertIn("acompressor=", filtr)
        self.assertIn("loudnorm=I=-14", filtr)


if __name__ == "__main__":
    unittest.main()
```

### Uruchomienie na żywo i weryfikacja komunikatu SIP

Pierwsze uruchomienie pobiera model `Qwen3-TTS-12Hz-1.7B-VoiceDesign-8bit` (~3,08 GB, Apache 2.0) do wspólnego cache Hugging Face, generuje syntetycznego chrapliwego lektora w `~/.cache/slm_tutorial/glosy_pl/lektor_sip.wav`, a następnie syntezuje polski komunikat w trybie hybrydowym (`t3=PL`, `gen=VoiceDesign`, `temperature=0.45`, `cfg_weight=0.50`) i poddaje go masteringowi SIP:

```console
# katalog: 19-projekt-lokalny-tts-slm/code/02-silnik-qwen3-tts-mlx (wewnątrz nix-shell)
PYTHONPATH=../05-klonowanie-i-polski-lora uv run python -m unittest -v test_zaprojektuj_glos

uv run python ../05-klonowanie-i-polski-lora/zaprojektuj_glos_pl.py \
  --wyjscie /tmp/m13_lektor_sip_pl.wav

afplay /tmp/m13_lektor_sip_pl.wav
```

Rzeczywisty wynik weryfikacji na Apple M4 Pro (`mlx 0.33.0`, `mlx-audio 0.6.13`, `ffmpeg 9.0.2`):

```text
[Etap 1/3] Projektowanie syntetycznej barwy głosu (Qwen3-TTS VoiceDesign)...
  Referencja gotowa: ~/.cache/slm_tutorial/glosy_pl/lektor_sip.wav (długość=10.48s, gen=3.082s, RTF=0.294)
[Etap 2/3] Synteza po polsku (Chatterbox Multilingual v3, MIT)...
  Tryb kondycjonowania: hybryda(t3=PL, gen=VoiceDesign)
  Tekst znormalizowany: Następna stacja: Rondo O En Zet. Przesiadka na linię Em dwa oraz pociągi Es Ka Em. Prosimy zachować ostrożność przy wysiadaniu.
  Audio PL surowe:      /tmp/m13_lektor_sip_pl.raw.wav (długość=9.48s, gen=4.884s, RTF=0.515)
[Etap 3/3] Mastering akustyczny SIP (ffmpeg highpass + 3.2 kHz + kompresor + -14 LUFS)...
  Gotowy komunikat SIP: /tmp/m13_lektor_sip_pl.wav
ffprobe:      pcm_s16le, 24000 Hz, 1 ch, 9.48 s, 455 118 B
volumedetect: mean_volume: -17.2 dB | max_volume: -1.5 dB
whisper-cli (-l pl, large-v3-turbo):
  "Następna stacja, Rondo ONZ, przesiadka na linię M2 oraz pociągi SKM. Prosimy zachować ostrożność przy wysiadaniu."
```

Gdy barwa zapisana w `lektor_sip.wav` Ci się spodoba, kolejne komunikaty generujesz już w jednym kroku (bez ładowania `VoiceDesign`) flagą `--uzyj-istniejacej-probki`:

```console
uv run python ../05-klonowanie-i-polski-lora/zaprojektuj_glos_pl.py \
  --uzyj-istniejacej-probki \
  --tekst-pl "Uwaga! Pociąg ekspresowy do stacji Wrocław Główny wjeżdża na peron 2, tor 4." \
  --wyjscie /tmp/m13_wroclaw_sip.wav
```

## Ćwiczenia

1. **Klonowanie własnego głosu (5 sekund z mikrofonu).** Nagraj 5-sekundowe zdanie w cichym pokoju (np. w QuickTime → konwersja przez `ffmpeg -i moj_glos.m4a -ar 24000 -ac 1 -c:a pcm_s16le moj_glos.wav`) i uruchom `klonuj_glos.py` z dokładnie spisanym `--ref-text`. Odsłuchaj wynik (`afplay /tmp/m13_klon.wav`) i sprawdź różnicę między 3-sekundową a 7-sekundową próbką referencyjną.
2. **Konwersja wsadowa nagrań do formatu korpusu `24 kHz mono`.** Napisz 3-linijkową pętlę w `zsh`, która zamienia wszystkie pliki `.mp3` w katalogu `surowe/` na pliki `.wav` (`24 000 Hz`, mono, `pcm_s16le`, z usunięciem ciszy na początku i końcu filtrem `silenceremove`) gotowe dla `przygotuj_korpus_pl.py`.
3. **Weryfikacja zgodności kontraktu workera dla Chatterbox PL.** W `02-silnik-qwen3-tts-mlx/tts_worker.py` sprawdź, jakie 2 pola JSON trzeba przekazać z serwera Go, aby uruchomić syntezę w języku polskim z włączonym polskim normalizatorem liczb i skrótów.
4. **Własny lektor SIP w aplikacji Flutter.** Wygeneruj próbkę głosu o zupełnie innym charakterze (np. ciepły głos żeński informacji lotniskowej) poleceniem `zaprojektuj_glos_pl.py --opis-glosu "..." --probka-ref /tmp/lektor_lotnisko.wav`, a następnie wklej ścieżkę `/tmp/lektor_lotnisko.wav` w polu *„Własna próbka głosu”* w aplikacji Flutter z Lekcji 4 i porównaj brzmienie z domyślnym głosem `Męski (Darkman CC0)`.

<details><summary>Rozwiązania referencyjne</summary>

1. **Klonowanie własnego głosu:**
   ```console
   ffmpeg -y -i moj_glos.m4a -ar 24000 -ac 1 -c:a pcm_s16le moj_glos.wav
   uv run python ../05-klonowanie-i-polski-lora/klonuj_glos.py \
     --ref-audio moj_glos.wav \
     --ref-text "Twoja dokładna transkrypcja nagrania." \
     --tekst "Nowe zdanie wypowiedziane moim własnym głosem." \
     --wyjscie /tmp/moj_klon.wav
   ```
   Próbka ~5–7 s w cichym pokoju daje wyraźnie stabilniejszą barwę głosu niż 2-sekundowy wycinek.
2. **Wsadowa konwersja `ffmpeg`:**
   ```console
   mkdir -p gotowe_24k
   for f in surowe/*.mp3; do
     base=$(basename "$f" .mp3)
     ffmpeg -y -i "$f" -af "silenceremove=start_periods=1:start_threshold=-45dB" -ar 24000 -ac 1 -c:a pcm_s16le "gotowe_24k/${base}.wav"
   done
   ```
3. **Pola JSON dla polskiego workera:** `"lang_code": "pl"` oraz `"normalize_pl": true` — `tts_worker.py` automatycznie przepuści tekst przez `normalizuj_tekst_pl(...)` przed wywołaniem `model.generate(...)`.
4. **Własny lektor w aplikacji Flutter:** po zapisaniu pliku `.wav` przez `zaprojektuj_glos_pl.py` wystarczy wpisać jego pełną ścieżkę w polu *„Własna próbka głosu”* — serwer Go przekaże parametr `ref_audio` bezpośrednio do `Chatterbox Multilingual v3`, a cache SHA-256 odizoluje nagrania dla każdego nowego pliku referencyjnego.

</details>

## Ściągawka

| Scenariusz | Rekomendowany silnik / ścieżka | Licencja |
|---|---|---|
| Klonowanie głosu (3–7 s) bez treningu | `Qwen3-TTS-12Hz-0.6B-Base-8bit` (`klonuj_glos.py`, RTF `0,496`) | **Apache 2.0** |
| Gotowy język polski bez treningu (męski / żeński) | `Chatterbox Multilingual v3` (`lang_code="pl"`, `meski`/`zenski`) lub CLI `Piper` | **MIT / CC0** |
| **Własna syntetyczna barwa polskiego głosu z opisu (np. SIP)** | **`VoiceDesign-1.7B` → `Chatterbox v3 PL` (`cfg=0.25`) → mastering `ffmpeg` (`zaprojektuj_glos_pl.py`)** | **Apache 2.0 + MIT** |
| Najwyższa jakość polskiego głosu marki (*Moat*) | Korpus `24 kHz mono` (`przygotuj_korpus_pl.py`) → LoRA na PRO 48 GB → 8-bit na NEO | **Apache 2.0** |

## Podsumowanie

1. Uruchomiłeś na żywo **zero-shot voice cloning** na `Qwen3-TTS-12Hz-0.6B-Base-8bit` (Apache 2.0), uzyskując `6,16 s` sklonowanej mowy w `3,055 s` (**RTF `0,496`** — 2× szybciej niż czas rzeczywisty, `mean_volume -27,0 dB`).
2. Zbudowałeś i przetestowałeś walidator polskiego korpusu WAV + JSONL (`przygotuj_korpus_pl.py`) pod trening LoRA (PRO 48 GB → NEO 8 GB) oraz zestawiłeś go z gotowymi polskimi silnikami (**Chatterbox Multilingual v3 [MIT]** i **Piper**).
3. Zaprojektowałeś od zera **syntetyczną, chrapliwą barwę dojrzałego polskiego lektora SIP** (`zaprojektuj_glos_pl.py`: `Qwen3-TTS VoiceDesign` → `Chatterbox v3 PL` → mastering `ffmpeg -14 LUFS`), osiągając 100% poprawności w transkrypcji `whisper-cli` przy zerowym ryzyku praw do głosu realnej osoby!
4. **Ukończyłeś cały Moduł 19!** W finałowym **Module 14 (Lokalna Fabryka Wideo YouTube)** zaprzęgniesz ten lokalny silnik TTS razem z `Qwen3-4B`, `whisper-cli`, generatorem slajdów/animacji i `ffmpeg` do automatycznej produkcji gotowych filmów **16:9** i **Shorts 9:16**!

<!-- nawigacja -->

---

**Poprzednia lekcja:** [4. Aplikacja lektorska we Flutterze](04-aplikacja-lektorska-flutter.md) · **Następny moduł:** [Moduł 20: Projekt praktyczny — Lokalna Fabryka Wideo na YouTube (100% Free & Commercial-Safe)](../20-projekt-fabryka-wideo-youtube/README.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
