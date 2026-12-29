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
