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
