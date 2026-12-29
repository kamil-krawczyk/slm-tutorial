---
id: 13-02-qwen3-tts-mlx-i-benchmark
title: "Silnik Qwen3-TTS w MLX: normalizator tekstu, emocje i benchmark RTF / TTFA"
difficulty: zaawansowany
section: "Moduł 19: Projekt praktyczny — Lokalny TTS oparty na SLM i Aplikacja Lektorska"
prerequisites:
  - "Moduł 2 (Format MLX na Apple Silicon i kwantyzacja)"
  - "Moduł 19, Lekcja 1 (Teoria LLM-TTS i kodeki audio)"
---

## Informacje o module

- **Poziom:** Zaawansowany
- **Cel:** Uruchomić lokalny silnik **Qwen3-TTS** (Apache 2.0) natywnie na Apple Silicon przez **`mlx-audio` (MIT)**, zbudować przetestowany **normalizator polskiego tekstu** (daty, procenty, skróty, liczby) oraz zmierzyć rzeczywiste metryki **RTF (*Real-Time Factor*)** i **TTFA (*Time To First Audio*)** dla modeli **`0.6B` (NEO 8 GB)** oraz **`1.7B` (PRO 48 GB)**.
- **Wymagany profil sprzętowy:**
  - **NEO (8 GB):** `mlx-community/Qwen3-TTS-12Hz-0.6B-CustomVoice-8bit` (~1,97 GB na dysku, ładowanie w `0,88 s`).
  - **PRO (48 GB):** `mlx-community/Qwen3-TTS-12Hz-1.7B-CustomVoice-8bit` (~2,40 GB na dysku, ładowanie w `0,89 s`) oraz `1.7B-VoiceDesign-8bit`.
- **Czas realizacji:** ~45 minut.

## Dlaczego w lokalnym TTS normalizacja tekstu jest równie ważna jak sam model?

Gdy podasz surowy tekst biznesowy wprost do modelu LLM-TTS:

> *„Dnia 15.03.2026 faktura wzrosła o 23%, tj. 1200 PLN (np. 8 GB RAM).”*

nawet dobry model mowy zaczyna zgadywać, jak odczytać skróty i cyfry: może powiedzieć *„piętnastego kropka zero trzy”*, *„t-j”*, *„P-L-N”* albo wpaść w angielską wymowę liczb. Z kolei poprawny numer wersji czy kod systemowy (`Kod 99.13.2026`) nie powinien rozpaść się na błędną datę!

Dlatego każdy poważny pipeline produkcyjny TTS zaczyna od **deterministycznego normalizatora tekstu** napisanego w zwykłym kodzie i pokrytego testami jednostkowymi:

```
Surowy tekst ──► Normalizator (daty, %, skróty, liczby) ──► Qwen3-TTS (MLX 12Hz) ──► Dekoder kodeka ──► WAV (24 kHz PCM)
```

W naszej lekcji realizujemy cały ten łańcuch w katalogu `19-projekt-lokalny-tts-slm/code/02-silnik-qwen3-tts-mlx/` przy użyciu izolowanego środowiska `uv` (`Python 3.12`, `mlx 0.33.0`, `mlx-audio 0.6.13` [MIT], `soundfile 0.14.0`).

### Przygotowanie środowiska (`uv sync`)

Wejdź do katalogu projektu w środowisku modułu (`nix-shell`) i zainstaluj zależności:

```console
# katalog: 19-projekt-lokalny-tts-slm/code/02-silnik-qwen3-tts-mlx
uv sync --python 3.12
```

*(Dlaczego `mlx-audio` zamiast PyTorch na Macu? `mlx-audio` uruchamia zarówno Transformer Qwen3-TTS, jak i dekoder kodeka 12Hz bezpośrednio w Unified Memory przez Apple Metal — bez kopiowania tensorów CPU ↔ GPU, co na Apple Silicon daje 3–4× szybciej niż czas rzeczywisty przy ładowaniu poniżej 1 sekundy. Na serwerach Linux/NVIDIA alternatywą jest PyTorch z CUDA na tych samych oficjalnych wagach `Qwen/Qwen3-TTS-12Hz-*`.)*

## Implementacja normalizatora tekstu i benchmarku RTF / TTFA

### 1. Normalizator polskiego tekstu (`normalizer.py`)

Zwróć uwagę na bardzo praktyczny szczegół w kroku 5 (zamiana samodzielnych liczb całkowitych): używamy asercji `(?<![.\d])(\d{1,4})(?!\.\d|\d)` zamiast zwykłego `\b(\d{1,4})\b`. Podczas pisania naszych testów jednostkowych zwykłe `\b` błędnie rozbiło kod `99.13.2026`, a zbyt restrykcyjne `(?![.\d])` zablokowało liczbę przed kropką kończącą zdanie (`Stanowisko numer 5.`) — testy wyłapały obie pułapki!

```python
# plik: 02-silnik-qwen3-tts-mlx/normalizer.py
"""Normalizator polskiego tekstu przed syntezą mowy (daty w dopełniaczu, miejscownik po 'w', skróty z pauzami)."""

from __future__ import annotations

import re

_JEDNOSCI = [
    "", "jeden", "dwa", "trzy", "cztery", "pięć",
    "sześć", "siedem", "osiem", "dziewięć",
]
_NASTKI = [
    "dziesięć", "jedenaście", "dwanaście", "trzynaście", "czternaście",
    "piętnaście", "szesnaście", "siedemnaście", "osiemnaście", "dziewiętnaście",
]
_DZIESIATKI = [
    "", "", "dwadzieścia", "trzydzieści", "czterdzieści", "pięćdziesiąt",
    "sześćdziesiąt", "siedemdziesiąt", "osiemdziesiąt", "dziewięćdziesiąt",
]
_SETKI = [
    "", "sto", "dwieście", "trzysta", "czterysta", "pięćset",
    "sześćset", "siedemset", "osiemset", "dziewięćset",
]
_MIESIACE = {
    1: "stycznia", 2: "lutego", 3: "marca", 4: "kwietnia",
    5: "maja", 6: "czerwca", 7: "lipca", 8: "sierpnia",
    9: "września", 10: "października", 11: "listopada", 12: "grudnia",
}
_PORZADKOWE_DOP_JED = {
    1: "pierwszego", 2: "drugiego", 3: "trzeciego", 4: "czwartego", 5: "piątego",
    6: "szóstego", 7: "siódmego", 8: "ósmego", 9: "dziewiątego",
}
_PORZADKOWE_DOP_NASTKI = {
    10: "dziesiątego", 11: "jedenastego", 12: "dwunastego", 13: "trzynastego",
    14: "czternastego", 15: "piętnastego", 16: "szesnastego", 17: "siedemnastego",
    18: "osiemnastego", 19: "dziewiętnastego",
}
_PORZADKOWE_DOP_DZ = {
    20: "dwudziestego", 30: "trzydziestego",
}
_MIEJSCOWNIK_JED = {
    1: "jednym", 2: "dwóch", 3: "trzech", 4: "czterech", 5: "pięciu",
    6: "sześciu", 7: "siedmiu", 8: "ośmiu", 9: "dziewięciu",
}
_MIEJSCOWNIK_NASTKI = {
    10: "dziesięciu", 11: "jedenastu", 12: "dwunastu", 13: "trzynastu",
    14: "czternastu", 15: "piętnastu", 16: "szesnastu", 17: "siedemnastu",
    18: "osiemnastu", 19: "dziewiętnastu",
}
_MIEJSCOWNIK_DZ = {
    20: "dwudziestu", 30: "trzydziestu", 40: "czterdziestu", 50: "pięćdziesięciu",
    60: "sześćdziesięciu", 70: "siedemdziesięciu", 80: "osiemdziesięciu", 90: "dziewięćdziesięciu",
}
_SKROTY = {
    r"\bnp\.": "na przykład",
    r"\btj\.": "to jest",
    r"\btzw\.": "tak zwany",
    r"\bm\.in\.": "między innymi",
    r"\bdr\b": "doktor",
    r"\bprof\.": "profesor",
    r"\bul\.": "ulica",
    r"\bPLN\b": "złotych",
    r"\bzł\b": "złotych",
    r"\bGB\b": "gigabajtów",
    r"\bGiB\b": "gibibajtów",
    r"\bms\b": "milisekund",
    r"\bApache\s+2\.0\b": "Apacz dwa zero",
    r"\bi\s+MIT\b": "i, Em, Aj, Ti",
    r"\bMIT\b": "Em, Aj, Ti",
    r"\bAPI\b": "Ej, Pi, Aj",
    r"\bSLM\b": "Es, El, Em",
}


def liczba_slownie(n: int) -> str:
    """Zamienia liczbę całkowitą z zakresu 0..9999 na polski zapis słowny (mianownik)."""
    if n < 0:
        return "minus " + liczba_slownie(-n)
    if n == 0:
        return "zero"
    if n >= 10000:
        return str(n)

    czesci: list[str] = []
    tys = n // 1000
    if tys == 1:
        czesci.append("tysiąc")
    elif 2 <= tys <= 4:
        czesci.append(f"{_JEDNOSCI[tys]} tysiące")
    elif tys >= 5:
        czesci.append(f"{_JEDNOSCI[tys]} tysięcy")

    reszta = n % 1000
    setki = reszta // 100
    if setki:
        czesci.append(_SETKI[setki])

    d = reszta % 100
    if 10 <= d <= 19:
        czesci.append(_NASTKI[d - 10])
    else:
        dz = d // 10
        j = d % 10
        if dz:
            czesci.append(_DZIESIATKI[dz])
        if j:
            czesci.append(_JEDNOSCI[j])
    return " ".join(czesci)


def dzien_w_dopelniaczu(dzien: int) -> str:
    """Zamienia dzień miesiąca (1..31) na naturalną polską formę dopełniacza (np. 15 -> piętnastego)."""
    if dzien in _PORZADKOWE_DOP_JED:
        return _PORZADKOWE_DOP_JED[dzien]
    if dzien in _PORZADKOWE_DOP_NASTKI:
        return _PORZADKOWE_DOP_NASTKI[dzien]
    dz = (dzien // 10) * 10
    j = dzien % 10
    if dz in _PORZADKOWE_DOP_DZ:
        if j == 0:
            return _PORZADKOWE_DOP_DZ[dz]
        return f"{_PORZADKOWE_DOP_DZ[dz]} {_PORZADKOWE_DOP_JED[j]}"
    return liczba_slownie(dzien)


def rok_w_dopelniaczu(rok: int) -> str:
    """Zamienia rok w dacie na naturalną polską formę (np. 2026 -> dwa tysiące dwudziestego szóstego)."""
    if 2001 <= rok <= 2039:
        koncowka = rok - 2000
        return f"dwa tysiące {dzien_w_dopelniaczu(koncowka)}"
    return liczba_slownie(rok)


def liczba_w_miejscowniku(n: int) -> str:
    """Zamienia liczbę 1..100 na polski miejscownik po przyimku 'w' (np. 8 -> ośmiu, 100 -> stu)."""
    if n == 100:
        return "stu"
    if n in _MIEJSCOWNIK_JED:
        return _MIEJSCOWNIK_JED[n]
    if n in _MIEJSCOWNIK_NASTKI:
        return _MIEJSCOWNIK_NASTKI[n]
    dz = (n // 10) * 10
    j = n % 10
    if dz in _MIEJSCOWNIK_DZ:
        if j == 0:
            return _MIEJSCOWNIK_DZ[dz]
        return f"{_MIEJSCOWNIK_DZ[dz]} {_MIEJSCOWNIK_JED[j]}"
    return liczba_slownie(n)


def normalizuj_tekst_pl(tekst: str) -> str:
    """Rozwija daty (w dopełniaczu), zwroty po 'w' (w miejscowniku), procenty, skróty i liczby."""
    wynik = tekst.strip()

    # 1. Daty w formacie DD.MM.RRRR (np. 15.03.2026 -> piętnastego marca dwa tysiące dwudziestego szóstego)
    def _zamien_date(m: re.Match[str]) -> str:
        dzien, mies, rok = int(m.group(1)), int(m.group(2)), int(m.group(3))
        if mies not in _MIESIACE or not (1 <= dzien <= 31):
            return m.group(0)
        return f"{dzien_w_dopelniaczu(dzien)} {_MIESIACE[mies]} {rok_w_dopelniaczu(rok)}"

    wynik = re.sub(r"\b(\d{1,2})\.(\d{1,2})\.(\d{4})\b", _zamien_date, wynik)

    # 2. Polska odmiana w miejscowniku po przyimku 'w' (np. 'w 100%' -> 'w stu procentach', 'w 8 GB' -> 'w ośmiu gigabajtach')
    wynik = re.sub(
        r"\b([Ww])\s+(\d{1,3})%",
        lambda m: f"{m.group(1)} {liczba_w_miejscowniku(int(m.group(2)))} procentach",
        wynik,
    )
    wynik = re.sub(
        r"\b([Ww])\s+(\d{1,3})\s*GB\b",
        lambda m: f"{m.group(1)} {liczba_w_miejscowniku(int(m.group(2)))} gigabajtach",
        wynik,
    )
    wynik = re.sub(
        r"\b([Ww])\s+(\d{1,3})\s*GiB\b",
        lambda m: f"{m.group(1)} {liczba_w_miejscowniku(int(m.group(2)))} gibibajtach",
        wynik,
    )
    wynik = re.sub(r"\b([Dd]o)\s+0\s*(?:PLN|zł)\b", r"\1 zera złotych", wynik)

    # 3. Pozostałe procenty (np. 23% -> dwadzieścia trzy procent)
    wynik = re.sub(
        r"\b(\d{1,4})%",
        lambda m: f"{liczba_slownie(int(m.group(1)))} procent",
        wynik,
    )

    # 4. Skróty domenowe i techniczne (z krótkimi pauzami między literami dla TTS)
    for wzorzec, rozw in _SKROTY.items():
        wynik = re.sub(wzorzec, rozw, wynik)

    # 5. Pozostałe samodzielne liczby całkowite 0..9999 (bez numerów wersji/kodów z kropką typu 2.0 lub 99.13.2026)
    wynik = re.sub(
        r"(?<![.\d])(\d{1,4})(?!\.\d|\d)",
        lambda m: liczba_slownie(int(m.group(1))),
        wynik,
    )

    # Normalizacja wielokrotnych spacji
    return re.sub(r"\s+", " ", wynik).strip()
```

> [!TIP]
> **Polska deklinacja w TTS (7 przypadków!):** deterministyczny `normalizer.py` załatwia najczęstsze konstrukcje w 0 ms (daty w dopełniaczu `piętnastego marca`, miejscownik po `w` jak `w stu procentach` / `w ośmiu gigabajtach`, mikro-pauzy w literowcach `i, Em, Aj, Ti`). Jeśli w produkcji czytasz zupełnie dowolne polskie zdania (np. *„z 14 fakturami”*, *„przed 3 klientami”*), najlepszym wzorcem komercyjnym jest **hybryda SLM → TTS**: przepuszczenie zdania najpierw przez lekki lokalny SLM (`Bielik-1.5B-v3` lub `Qwen3-4B`, ~80 ms) z krótkim promptem *„Zapisz wszystkie liczby, daty i skróty słownie w poprawnej polskiej odmianie pod lektora”*!

Testy jednostkowe normalizatora:

```python
# plik: 02-silnik-qwen3-tts-mlx/test_normalizer.py
"""Testy jednostkowe normalizatora polskiego tekstu pod TTS."""

import unittest

from normalizer import liczba_slownie, normalizuj_tekst_pl


class TestNormalizerPL(unittest.TestCase):
    def test_liczby_graniczne(self) -> None:
        self.assertEqual(liczba_slownie(0), "zero")
        self.assertEqual(liczba_slownie(14), "czternaście")
        self.assertEqual(liczba_slownie(2026), "dwa tysiące dwadzieścia sześć")
        self.assertEqual(liczba_slownie(1500), "tysiąc pięćset")
        self.assertEqual(liczba_slownie(-14), "minus czternaście")

    def test_daty_w_dopelniaczu_i_skroty(self) -> None:
        wej = "Dnia 15.03.2026 faktura wzrosła o 23%, tj. 1200 PLN (np. 8 GB RAM)."
        wyj = normalizuj_tekst_pl(wej)
        self.assertIn("piętnastego marca dwa tysiące dwudziestego szóstego", wyj)
        self.assertIn("dwadzieścia trzy procent", wyj)
        self.assertIn("to jest", wyj)
        self.assertIn("tysiąc dwieście złotych", wyj)
        self.assertIn("na przykład osiem gigabajtów RAM", wyj)

    def test_miejscownik_po_w_oraz_pauzy_w_skrotach(self) -> None:
        wyj = normalizuj_tekst_pl(
            "Działa w 100% offline i mieści się w 8 GB pamięci. Licencje Apache 2.0 i MIT, koszt do 0 PLN, zero API."
        )
        self.assertIn("w stu procentach offline", wyj)
        self.assertIn("w ośmiu gigabajtach pamięci", wyj)
        self.assertIn("Apacz dwa zero i, Em, Aj, Ti", wyj)
        self.assertIn("do zera złotych", wyj)
        self.assertIn("Ej, Pi, Aj", wyj)

    def test_bledny_miesiac_nie_psuje_tekstu(self) -> None:
        self.assertIn("99.13.2026", normalizuj_tekst_pl("Kod 99.13.2026"))
        self.assertEqual(normalizuj_tekst_pl("Stanowisko numer 5."), "Stanowisko numer pięć.")


if __name__ == "__main__":
    unittest.main()
```

### 2. Benchmark strumieniowy Qwen3-TTS w MLX (`bench_tts.py`)

Skrypt `bench_tts.py` uruchamia `model.generate(..., stream=True, streaming_interval=1.0)` z parametrem `instruct` (sterowanie emocją i barwą głosu `CustomVoice`), mierzy czas do pierwszego odtwarzalnego bloku próbek (**TTFA**), całkowity czas generacji, długość wynikowego audio i **RTF**, a na końcu zapisuje poprawny plik `PCM_16` WAV (`24 kHz`, mono):

```python
# plik: 02-silnik-qwen3-tts-mlx/bench_tts.py
"""Benchmark lokalnego silnika Qwen3-TTS (MLX-Audio): RTF, TTFA i zapis WAV."""

from __future__ import annotations

import argparse
import os
import time
from pathlib import Path

import numpy as np
import soundfile as sf
from mlx_audio.tts.utils import load_model

from normalizer import normalizuj_tekst_pl


def syntezuj_i_zmierz(
    model_id: str,
    tekst: str,
    glos: str,
    jezyk: str,
    instrukcja: str | None,
    wyjscie_wav: Path,
    normalizuj_pl: bool = False,
) -> dict[str, float | int | str]:
    """Ładuje model Qwen3-TTS w MLX, mierzy TTFA i RTF (tryb strumieniowy) i zapisuje WAV."""
    wejscie = normalizuj_tekst_pl(tekst) if normalizuj_pl else tekst

    t_load0 = time.perf_counter()
    model = load_model(model_id)
    czas_ladowania_s = time.perf_counter() - t_load0

    kwargs: dict[str, object] = {
        "text": wejscie,
        "voice": glos,
        "lang_code": jezyk,
        "stream": True,
        "streaming_interval": 1.0,
    }
    if instrukcja:
        kwargs["instruct"] = instrukcja

    t_gen0 = time.perf_counter()
    ttfa_s: float | None = None
    probki: list[np.ndarray] = []
    sr = getattr(model, "sample_rate", 24000)

    for wynik in model.generate(**kwargs):
        if ttfa_s is None:
            ttfa_s = time.perf_counter() - t_gen0
        audio_np = np.asarray(wynik.audio, dtype=np.float32).reshape(-1)
        if audio_np.size > 0:
            probki.append(audio_np)
        if getattr(wynik, "sample_rate", None):
            sr = int(wynik.sample_rate)

    czas_gen_s = time.perf_counter() - t_gen0
    if not probki:
        raise RuntimeError(f"Model {model_id} nie wygenerował żadnych próbek audio.")

    calosc = np.concatenate(probki)
    dlugosc_audio_s = float(calosc.size) / float(sr)
    rtf = czas_gen_s / dlugosc_audio_s if dlugosc_audio_s > 0 else float("inf")

    wyjscie_wav.parent.mkdir(parents=True, exist_ok=True)
    sf.write(str(wyjscie_wav), calosc, sr, subtype="PCM_16")

    return {
        "model": model_id,
        "czas_ladowania_s": round(czas_ladowania_s, 3),
        "ttfa_s": round(ttfa_s if ttfa_s is not None else czas_gen_s, 3),
        "czas_gen_s": round(czas_gen_s, 3),
        "dlugosc_audio_s": round(dlugosc_audio_s, 3),
        "rtf": round(rtf, 3),
        "sample_rate": sr,
        "plik": str(wyjscie_wav),
    }


def main() -> None:
    parser = argparse.ArgumentParser(description="Benchmark Qwen3-TTS w MLX (TTFA i RTF)")
    parser.add_argument(
        "--model",
        default="mlx-community/Qwen3-TTS-12Hz-0.6B-CustomVoice-8bit",
        help="Repozytorium Hugging Face (np. 0.6B dla NEO lub 1.7B dla PRO)",
    )
    parser.add_argument(
        "--tekst",
        default="Local small language models run privately on your laptop with zero cloud latency.",
        help="Tekst do syntezy mowy",
    )
    parser.add_argument("--glos", default="Ryan", help="Wbudowany głos CustomVoice (np. Ryan, Aiden, Vivian)")
    parser.add_argument("--jezyk", default="english", help="Kod języka Qwen3-TTS (np. english, german, auto)")
    parser.add_argument("--instrukcja", default="Warm, clear documentary narrator voice.", help="Styl / emocja głosu")
    parser.add_argument("--wyjscie", default="/tmp/m13_qwen3_tts.wav", help="Ścieżka pliku wyjściowego WAV")
    parser.add_argument("--normalizuj-pl", action="store_true", help="Uruchom polski normalizator liczb i skrótów")
    args = parser.parse_args()

    os.environ.setdefault("TOKENIZERS_PARALLELISM", "false")
    wynik = syntezuj_i_zmierz(
        model_id=args.model,
        tekst=args.tekst,
        glos=args.glos,
        jezyk=args.jezyk,
        instrukcja=args.instrukcja,
        wyjscie_wav=Path(args.wyjscie),
        normalizuj_pl=args.normalizuj_pl,
    )
    print(f"Model:          {wynik['model']}")
    print(f"Ładowanie:      {wynik['czas_ladowania_s']} s")
    print(f"TTFA (1. blok): {wynik['ttfa_s']} s")
    print(f"Czas generacji: {wynik['czas_gen_s']} s")
    print(f"Długość audio:  {wynik['dlugosc_audio_s']} s ({wynik['sample_rate']} Hz)")
    print(f"RTF:            {wynik['rtf']} (< 1.0 = szybciej niż czas rzeczywisty)")
    print(f"Zapisano WAV:   {wynik['plik']}")


if __name__ == "__main__":
    main()
```

## Rzeczywiste pomiary: `0.6B` (klasa NEO) kontra `1.7B` (klasa PRO)

Uruchomienie testów normalizatora, benchmarku obu modeli (po pierwszym pobraniu wag do cache Hugging Face) oraz techniczna weryfikacja wygenerowanych plików WAV (`ffprobe` + `ffmpeg -af volumedetect` sprawdzający, że dźwięk nie jest ciszą):

```console
# katalog: 19-projekt-lokalny-tts-slm/code/02-silnik-qwen3-tts-mlx
uv run python -m unittest -v test_normalizer.py

uv run python bench_tts.py \
  --model mlx-community/Qwen3-TTS-12Hz-0.6B-CustomVoice-8bit \
  --glos Ryan --jezyk english \
  --instrukcja "Warm, clear documentary narrator voice." \
  --wyjscie /tmp/m13_warm_06b.wav

uv run python bench_tts.py \
  --model mlx-community/Qwen3-TTS-12Hz-1.7B-CustomVoice-8bit \
  --glos Ryan --jezyk english \
  --instrukcja "Warm, clear documentary narrator voice." \
  --wyjscie /tmp/m13_warm_17b.wav
```

Oto **rzeczywiste wyniki** zmierzone na Apple M4 Pro (48 GiB RAM, `mlx 0.33.0`, `mlx-audio 0.6.13`, `stream=True`, ciepły cache dyskowy):

| Model (Apache 2.0, MLX 8-bit) | Ładowanie z SSD | **TTFA** (1. blok audio) | Czas generacji | Długość WAV (`24 kHz`) | **RTF** (prędkość) | Głośność (`volumedetect`) |
|---|---:|---:|---:|---:|---:|---|
| **`Qwen3-TTS-12Hz-0.6B-CustomVoice-8bit`** (klasa NEO) | `0,875 s` | **`0,256 s`** | `1,745 s` | `7,04 s` | **`0,248`** (**4,0× real-time**) | `mean -25,7 dB`, `max -7,9 dB` |
| **`Qwen3-TTS-12Hz-1.7B-CustomVoice-8bit`** (klasa PRO, EN) | `0,893 s` | **`0,340 s`** | `1,565 s` | `5,12 s` | **`0,306`** (**3,3× real-time**) | `mean -22,6 dB`, `max -7,7 dB` |
| **`mlx-community/chatterbox-4bit`** (NEO & PRO, **natywny PL!**) | `0,864 s` | **`2,156 s`** | `4,129 s` | `8,00 s` | **`0,516`** (**1,9× real-time**) | `mean -17,6 dB`, `max -0,1 dB` |

*(Uczciwa uwaga sprzętowa: oba modele zmierzyliśmy na maszynie PRO M4 Pro 48 GiB. Na fizycznym laptopie klasy NEO 8 GB z mniejszą przepustowością pamięci spodziewaj się wyższego RTF — ok. 0,4–0,8 dla `0.6B` — ale nadal szybciej niż czas rzeczywisty, co pozwala na płynny odsłuch na żywo!)*

Sprawdziliśmy też bezpośrednio metodami `model.get_supported_speakers()` i `model.get_supported_languages()` listę wbudowanych zasobów `CustomVoice`:
- **Głosy (`9`):** `serena`, `vivian`, `uncle_fu`, `ryan`, `aiden`, `ono_anna`, `sohee`, `eric`, `dylan`.
- **Języki (`10` + `auto`):** `chinese`, `english`, `german`, `italian`, `portuguese`, `spanish`, `japanese`, `korean`, `french`, `russian`. *(Języka polskiego celowo brak na tej oficjalnej liście — dlatego w Lekcji 5 przygotujemy korpus i fine-tuning LoRA pod polski oraz pokażemy gotowy polski silnik `Chatterbox Multilingual` [MIT]!)*

## Ćwiczenia

1. **Test sterowania emocją (`--instrukcja`) oraz porównanie odsłuchowe.** Wygeneruj dwa pliki WAV dla tego samego zdania z dwoma skrajnymi instrukcjami: `"Whisper softly and slowly as if telling a secret."` oraz `"Speak enthusiastically like a sports commentator."` i porównaj długości plików (`ffprobe`) oraz odsłuchaj oba nagrania (`afplay`).
2. **Rozszerzenie normalizatora o kwoty dziesiętne (`12,50 zł`).** Dodaj do `normalizer.py` obsługę polskich kwot z groszami (np. `12,50 zł` → `dwanaście złotych pięćdziesiąt groszy`) oraz dopisz odpowiedni test w `test_normalizer.py`.
3. **Eksperyment z `VoiceDesign` (PRO 48 GB).** Uruchom `bench_tts.py` z repozytorium `mlx-community/Qwen3-TTS-12Hz-1.7B-VoiceDesign-8bit` (Apache 2.0, SHA `f90d6177`), przekazując własny opis głosu w `--instrukcja` (bez wyboru gotowego lektora) — sprawdź, jak `TTFA` i `RTF` porównują się z wariantem `CustomVoice`.

<details><summary>Rozwiązania referencyjne</summary>

1. **Test emocji:**
   ```console
   uv run python bench_tts.py --instrukcja "Whisper softly and slowly as if telling a secret." --wyjscie /tmp/szept.wav
   uv run python bench_tts.py --instrukcja "Speak enthusiastically like a sports commentator." --wyjscie /tmp/komentator.wav
   afplay /tmp/szept.wav && afplay /tmp/komentator.wav
   ```
   Szept daje wyraźnie dłuższe audio i niższą wartość `mean_volume` w `volumedetect` niż energiczny komentator.
2. **Kwoty z groszami w `normalizer.py`:** przed regułą skrótów dodaj:
   ```python
   wynik = re.sub(
       r"\b(\d{1,4}),(\d{2})\s*(?:zł|PLN)\b",
       lambda m: f"{liczba_slownie(int(m.group(1)))} złotych {liczba_slownie(int(m.group(2)))} groszy",
       wynik,
   )
   ```
3. **`VoiceDesign`:** w `bench_tts.py` wariant `VoiceDesign` wywołuje `model.generate_voice_design(text=..., instruct=..., language=...)` (zamiast `voice=...`) — zachowuje zbliżony RTF (`~0,31`) na M4 Pro 48 GiB, ale pozwala wykreować dowolną barwę głosu tekstem.

</details>

## Ściągawka

| Metryka / Narzędzie | Wartość referencyjna (M4 Pro 48 GiB, MLX 8-bit) |
|---|---|
| `Qwen3-TTS-12Hz-0.6B-CustomVoice-8bit` | Ładowanie `0,88 s` · **TTFA `0,256 s`** · **RTF `0,248`** (4,0× real-time) |
| `Qwen3-TTS-12Hz-1.7B-CustomVoice-8bit` | Ładowanie `0,89 s` · **TTFA `0,340 s`** · **RTF `0,306`** (3,3× real-time) |
| Format wyjściowy WAV | `pcm_s16le`, `24 000 Hz`, mono (`1 ch`), ~384 kb/s |
| Weryfikacja techniczna audio | `ffprobe` (czas/kodek) + `ffmpeg -af volumedetect` (`mean_volume > -50 dB`) |

## Podsumowanie

1. Uruchomiłeś lokalnie dwa w pełni komercyjne (Apache 2.0) modele **Qwen3-TTS** w **`mlx-audio 0.6.13` (MIT)**, osiągając **TTFA 256 ms** i **RTF 0,248** na `0.6B` oraz **TTFA 340 ms** i **RTF 0,306** na `1.7B` (ponad 3–4× szybciej niż czas rzeczywisty!).
2. Zbudowałeś i przetestowałeś (w tym mutacyjnie) polski normalizator tekstu `normalizer.py`, wyłapując rzeczywisty błąd regexa na numerach z kropkami (`99.13.2026`).
3. W **Lekcji 3** zamkniesz ten silnik w trwałym workerze i zbudujesz w **Go** produkcyjny serwer streamingowy TTS z endpointem kompatybilnym z OpenAI (`/v1/audio/speech`), streamingiem NDJSON (`/v1/audio/stream`), kolejką, natychmiastowym przerywaniem (*barge-in*) oraz dyskowym cache'em SHA-256!

<!-- nawigacja -->

---

**Poprzednia lekcja:** [1. Teoria LLM-TTS i kodeki audio](01-teoria-llm-tts-i-kodeki.md) · **Następna lekcja:** [3. Streaming audio i serwer TTS w Go](03-serwer-tts-streaming-go.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
