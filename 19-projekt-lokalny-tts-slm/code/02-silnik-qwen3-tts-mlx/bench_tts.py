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
