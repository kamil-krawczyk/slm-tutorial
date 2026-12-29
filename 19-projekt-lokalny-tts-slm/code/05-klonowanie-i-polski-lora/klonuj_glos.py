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
