# plik: 02-silnik-qwen3-tts-mlx/tts_worker.py
"""Lokalny worker MLX-Audio z dynamicznym routingiem modeli po języku (PL <-> EN),
wyborem głosu PL (męski / żeński / własny ref_audio) i trybem RAM: lazy (NEO) / preload (PRO)."""

from __future__ import annotations

import argparse
import gc
import io
import json
import os
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from typing import Any, Callable

import mlx.core as mx
import numpy as np
import soundfile as sf
from mlx_audio.tts.utils import load_model

from normalizer import normalizuj_tekst_pl

DOMYSLNY_KATALOG_GLOSOW_PL = Path.home() / ".cache" / "slm_tutorial" / "glosy_pl"


def normalizuj_kod_jezyka(lang_code: str | None) -> str:
    """Standaryzuje kod języka na 'pl' lub docelowy kod modelu wielojęzycznego."""
    kod = (lang_code or "pl").strip().lower()
    if kod in ("pl", "pol", "polish", "polski"):
        return "pl"
    if kod in ("en", "eng", "english", "angielski"):
        return "english"
    return kod


def wybierz_ref_audio_pl(
    glos: str | None,
    ref_audio_uzytkownika: str | None,
    ref_meski: str,
    ref_zenski: str,
) -> str:
    """Dobiera ścieżkę polskiej próbki referencyjnej: własny plik > żeński > męski."""
    if ref_audio_uzytkownika and ref_audio_uzytkownika.strip():
        return ref_audio_uzytkownika.strip()
    g = (glos or "meski").strip().lower()
    if g in ("zenski", "żeński", "gosia", "female", "kobieta"):
        return ref_zenski
    return ref_meski


class RouterModeliMLX:
    """Zarządza dynamicznym wyborem modelu TTS w zależności od języka i budżetu RAM.

    - 'pl' -> Chatterbox Multilingual v3 (MIT, fp16, natywny polski + klonowanie z ref_audio CC0)
    - pozostałe (np. 'english', 'german') -> Qwen3-TTS 12Hz (Apache 2.0, CustomVoice + instruct)
    - ram_mode='lazy' (NEO 8 GB): trzyma w pamięci tylko 1 aktywny model naraz.
    - ram_mode='preload' (PRO 48 GB): trzyma oba modele gorące w RAM (0 ms przełączenia).
    """

    def __init__(
        self,
        model_en: str,
        model_pl: str,
        ram_mode: str = "lazy",
        ref_pl_meski: str = "",
        ref_pl_zenski: str = "",
        loader: Callable[[str], Any] = load_model,
        czysciciel_pamieci: Callable[[], None] | None = None,
    ) -> None:
        self.model_en = model_en
        self.model_pl = model_pl
        self.ram_mode = ram_mode
        self.ref_pl_meski = ref_pl_meski or str(DOMYSLNY_KATALOG_GLOSOW_PL / "meski.wav")
        self.ref_pl_zenski = ref_pl_zenski or str(DOMYSLNY_KATALOG_GLOSOW_PL / "zenski.wav")
        self._loader = loader
        self._czysciciel = czysciciel_pamieci or self._wyczysc_metal
        self._zaladowane: dict[str, Any] = {}

    @staticmethod
    def _wyczysc_metal() -> None:
        gc.collect()
        mx.clear_cache()

    def wybierz_id_modelu(self, lang_code: str | None) -> tuple[str, str]:
        """Zwraca parę (klucz_jezyka, repozytorium_modelu) dla żądanego języka."""
        kod = normalizuj_kod_jezyka(lang_code)
        if kod == "pl":
            return "pl", self.model_pl
        return kod, self.model_en

    def zaladuj_wstepnie(self) -> None:
        """W trybie PRO ('preload') ładuje oba modele od razu przy starcie workera."""
        if self.ram_mode == "preload":
            self.pobierz_model("english")
            self.pobierz_model("pl")
        else:
            self.pobierz_model("pl")

    def pobierz_model(self, lang_code: str | None) -> tuple[str, str, Any]:
        kod, model_id = self.wybierz_id_modelu(lang_code)
        if model_id in self._zaladowane:
            return kod, model_id, self._zaladowane[model_id]

        # Profil NEO (8 GB): przed załadowaniem drugiego modelu zwalniamy poprzedni z Unified Memory!
        if self.ram_mode == "lazy" and self._zaladowane:
            self._zaladowane.clear()
            self._czysciciel()

        print(f"[RouterModeliMLX] Ładowanie ({self.ram_mode}): {model_id} dla lang={kod}...", flush=True)
        model = self._loader(model_id)
        self._zaladowane[model_id] = model
        return kod, model_id, model

    def stan(self) -> dict[str, Any]:
        return {
            "status": "ok",
            "ram_mode": self.ram_mode,
            "model_en": self.model_en,
            "model_pl": self.model_pl,
            "ref_pl_meski": self.ref_pl_meski,
            "ref_pl_zenski": self.ref_pl_zenski,
            "loaded_models": list(self._zaladowane.keys()),
        }


def zbuduj_handler(router: RouterModeliMLX) -> type[BaseHTTPRequestHandler]:
    class WorkerHandler(BaseHTTPRequestHandler):
        def log_message(self, format: str, *args: Any) -> None:
            return

        def do_GET(self) -> None:
            if self.path != "/health":
                self.send_error(404)
                return
            payload = json.dumps(router.stan()).encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(payload)))
            self.end_headers()
            self.wfile.write(payload)

        def do_POST(self) -> None:
            if self.path != "/synthesize":
                self.send_error(404)
                return
            dlugosc = int(self.headers.get("Content-Length", "0"))
            surowe = self.rfile.read(dlugosc)
            try:
                req = json.loads(surowe.decode("utf-8"))
                tekst = str(req.get("text", "")).strip()
                if not tekst:
                    raise ValueError("puste pole text")

                kod_jezyka, model_id, model = router.pobierz_model(req.get("lang_code"))
                if kod_jezyka == "pl" or req.get("normalize_pl"):
                    tekst = normalizuj_tekst_pl(tekst)

                speed = float(req.get("speed") or 1.0)
                if kod_jezyka == "pl":
                    ref_sciezka = wybierz_ref_audio_pl(
                        req.get("voice"),
                        req.get("ref_audio"),
                        router.ref_pl_meski,
                        router.ref_pl_zenski,
                    )
                    if not Path(ref_sciezka).exists():
                        raise FileNotFoundError(
                            f"Brak polskiej próbki referencyjnej: {ref_sciezka} "
                            "(uruchom najpierw ./przygotuj_glosy_pl.sh)"
                        )
                    kwargs: dict[str, Any] = {
                        "text": tekst,
                        "lang_code": "pl",
                        "ref_audio": ref_sciezka,
                        "cfg_weight": 0.35,
                        "exaggeration": 0.40,
                        "speed": speed,
                        "verbose": False,
                    }
                else:
                    kwargs = {
                        "text": tekst,
                        "voice": str(req.get("voice") or "Ryan"),
                        "lang_code": kod_jezyka,
                        "speed": speed,
                    }
                    if req.get("instruct"):
                        kwargs["instruct"] = str(req["instruct"])

                probki: list[np.ndarray] = []
                sr = int(getattr(model, "sample_rate", 24000))
                for wynik in model.generate(**kwargs):
                    arr = np.asarray(wynik.audio, dtype=np.float32).reshape(-1)
                    if arr.size > 0:
                        probki.append(arr)
                    if getattr(wynik, "sample_rate", None):
                        sr = int(wynik.sample_rate)

                if not probki:
                    raise RuntimeError(f"model {model_id} nie zwrócił próbek audio")

                buf = io.BytesIO()
                sf.write(buf, np.concatenate(probki), sr, format="WAV", subtype="PCM_16")
                wav_bytes = buf.getvalue()

                self.send_response(200)
                self.send_header("Content-Type", "audio/wav")
                self.send_header("X-Active-Model", model_id)
                self.send_header("Content-Length", str(len(wav_bytes)))
                self.end_headers()
                self.wfile.write(wav_bytes)
            except Exception as exc:
                err = json.dumps({"error": str(exc)}).encode("utf-8")
                self.send_response(400)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(err)))
                self.end_headers()
                self.wfile.write(err)

    return WorkerHandler


def main() -> None:
    profil = os.environ.get("SLM_PROFILE", "neo").strip().lower()
    domyslny_ram_mode = "preload" if profil == "pro" else "lazy"
    domyslny_model_en = os.environ.get(
        "SLM_MODEL",
        "mlx-community/Qwen3-TTS-12Hz-1.7B-CustomVoice-8bit" if profil == "pro" else "mlx-community/Qwen3-TTS-12Hz-0.6B-CustomVoice-8bit",
    )
    parser = argparse.ArgumentParser(description="Lokalny worker MLX-Audio z routingiem PL (męski/żeński) <-> EN")
    parser.add_argument("--model", default="", help="Alias dla --model-en (kompatybilność wsteczna)")
    parser.add_argument("--model-en", default=domyslny_model_en)
    parser.add_argument("--model-pl", default="mlx-community/chatterbox-multilingual-v3")
    parser.add_argument("--ref-pl-meski", default=str(DOMYSLNY_KATALOG_GLOSOW_PL / "meski.wav"))
    parser.add_argument("--ref-pl-zenski", default=str(DOMYSLNY_KATALOG_GLOSOW_PL / "zenski.wav"))
    parser.add_argument("--ram-mode", choices=["lazy", "preload"], default=domyslny_ram_mode,
                        help="lazy = 1 model w RAM (NEO 8 GB), preload = oba gorące (PRO 48 GB; domyślnie z SLM_PROFILE)")
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, default=8091)
    args = parser.parse_args()

    os.environ.setdefault("TOKENIZERS_PARALLELISM", "false")
    model_en = args.model or args.model_en
    router = RouterModeliMLX(
        model_en=model_en,
        model_pl=args.model_pl,
        ram_mode=args.ram_mode,
        ref_pl_meski=args.ref_pl_meski,
        ref_pl_zenski=args.ref_pl_zenski,
    )
    router.zaladuj_wstepnie()
    srv = HTTPServer((args.host, args.port), zbuduj_handler(router))
    print(f"Worker MLX-Audio gotowy: http://{args.host}:{args.port} (ram_mode={args.ram_mode}, PL={args.model_pl}, EN={model_en})", flush=True)
    srv.serve_forever()


if __name__ == "__main__":
    main()
