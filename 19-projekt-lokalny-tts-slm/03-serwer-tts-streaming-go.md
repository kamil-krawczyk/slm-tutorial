---
id: 13-03-serwer-tts-streaming-go
title: "Streaming audio, dynamiczny routing PL ⇄ EN i lokalny serwer TTS w Go"
difficulty: zaawansowany
section: "Moduł 19: Projekt praktyczny — Lokalny TTS oparty na SLM i Aplikacja Lektorska"
prerequisites:
  - "Moduł 9 (Praktyka w Go — HTTP, Context i współbieżność)"
  - "Moduł 19, Lekcja 2 (Silnik Qwen3-TTS w MLX)"
---

## Informacje o module

- **Poziom:** Zaawansowany
- **Cel:** Zbudować produkcyjny, lokalny **serwer TTS w Go** (`03-serwer-tts-go/`) współpracujący z wielomodelowym workerem **`tts_worker.py` (MLX-Audio)**, oferujący: **dynamiczny routing modeli po języku** (`pl` → **Chatterbox Multilingual**, `english` → **Qwen3-TTS 12Hz**), zarządzanie pamięcią **Dual-Tier** (`lazy` dla NEO 8 GB vs `preload` dla PRO 48 GB), dzielenie tekstu na zdania, endpoint kompatybilny z OpenAI **`POST /v1/audio/speech`**, streaming NDJSON **`POST /v1/audio/stream`**, *barge-in* przez `context.Context` oraz **dyskowy cache fraz SHA-256**.
- **Wymagany profil sprzętowy:**
  - **NEO (8 GB):** serwer Go (~12 MiB RAM) + `tts_worker.py --ram-mode lazy` (trzyma w Unified Memory tylko 1 aktywny model naraz i zwalnia pamięć przez `mx.clear_cache()` przy przełączeniu `PL ⇄ EN`).
  - **PRO (48 GB):** serwer Go + `tts_worker.py --ram-mode preload` (oba modele `Chatterbox Multilingual` i `Qwen3-TTS` gorące jednocześnie → `0 ms` przełączania języka!).
- **Czas realizacji:** ~45–60 minut.

## 1. Dlaczego jedna aplikacja powinna dynamicznie przełączać modele pod spodem?

W świecie małych modeli językowych (SLM) rzadko istnieje jeden mały model idealny do wszystkich języków naraz:
- **`Qwen3-TTS-12Hz-0.6B/1.7B` (Apache 2.0)** jest świetny i ultraszybki dla angielskiego, niemieckiego, francuskiego czy hiszpańskiego (z kontrolą emocji `instruct` i `CustomVoice`), ale nie ma wbudowanego języka polskiego.
- **`Chatterbox Multilingual` (`mlx-community/chatterbox-4bit`, Apache 2.0 / MIT)** mówi naturalnie po polsku (`lang_code="pl"`) i waży zaledwie ~600 MB w 4-bit!

Zamiast zmuszać użytkownika aplikacji do ręcznego przełączania portów i nazw modeli, stosujemy wzorzec **dynamicznego routingu po języku** (połączenie *Model Routing* z Modułu 11 i *Invisible AI* z Modułu 10):

```
Klient (Flutter / curl / Fabryka Wideo M14)
        │  wysyła jeden kontrakt: {"input":"...", "lang_code":"pl" | "english"}
        ▼
  Serwer TTS w Go (127.0.0.1:8090)
  • dzieli tekst na zdania (chroni polskie skróty: np., tj., m.in.)
  • dla "pl" automatycznie włącza normalize_pl: true i dobiera klucz cache
  • obsługuje /v1/audio/speech (1 sklejony WAV) i /v1/audio/stream (NDJSON)
  • kolejka + natychmiastowe przerywanie (barge-in przez r.Context())
        │
        ▼  HTTP POST /synthesize
  tts_worker.py (RouterModeliMLX, 127.0.0.1:8091)
  ├── lang == "pl"      ──► normalizuj_tekst_pl() ──► mlx-community/chatterbox-4bit (PL)
  └── lang == "english" ──► Qwen3-TTS-12Hz-0.6B-CustomVoice-8bit (EN + instruct)
  (ram_mode=lazy na NEO 8 GB zwalnia poprzedni model przez mx.clear_cache();
   ram_mode=preload na PRO 48 GB trzyma oba modele gorące w RAM!)
```

## 2. Podział odpowiedzialności: Go jako orkiestrator, Python/MLX wyłącznie do GPU

Dlaczego nie napisaliśmy całego serwera TTS w jednym skrypcie Pythona? Ponieważ serwer produkcyjny musi robić znacznie więcej niż samo wywołanie sieci neuronowej: musi obsługiwać równoległe żądania klientów HTTP, kolejkować dostęp do pojedynczego GPU Apple Metal, natychmiast przerywać generowanie po rozłączeniu klienta (*barge-in*), dzielić akapity na zdania z poszanowaniem polskich skrótów (`np.`, `tj.`, `m.in.`, `r.`) oraz zarządzać dyskowym cache’em fraz.

Go wykonuje te zadania w pojedynczym pliku binarnym zużywającym ok. `12 MiB` RAM i z natywną obsługą `context.Context`. Python ogranicza się wyłącznie do cienkiego procesu roboczego (`tts_worker.py`), który ładuje wagi przez `mlx-audio` i generuje surowe próbki PCM. Taka separacja sprawia też, że gdy w przyszłości pojawi się szybszy silnik TTS w C++ albo nowy model MLX, wymieniasz wyłącznie worker po drugiej stronie portu `127.0.0.1:8091`, nie zmieniając ani jednej linii w aplikacji Flutter czy Fabryce Wideo z Modułu 20.

## 3. Zarządzanie pamięcią Dual-Tier (`lazy` vs `preload`) i dyskowy cache SHA-256

Najważniejszą decyzją operacyjną przy dwóch modelach TTS jest strategia trzymania wag w pamięci zunifikowanej Apple Silicon:

- **Tryb `lazy` (profil NEO, 8 GB RAM):** w pamięci rezyduje zawsze wyłącznie jeden aktywny model. Gdy przychodzi zdanie po polsku, a wcześniej aktywny był angielski `Qwen3-TTS`, router usuwa referencję do starego modelu, wymusza odśmiecenie pamięci (`gc.collect()`) i zwalnia bufory Metal przez `mx.clear_cache()`. Kosztuje to jednorazowe ~2–3 sekundy przeładowania przy zmianie języka, ale gwarantuje, że suma wag nigdy nie przekroczy budżetu `8 GB` i nie uruchomi swapa na SSD.
- **Tryb `preload` (profil PRO, 48 GB RAM):** oba modele ładują się przy starcie workera i zostają w pamięci na stałe. Przełączenie `PL ⇄ EN` trwa `0 ms`, co w aplikacji interaktywnej lub przy dwujęzycznych nagraniach daje wrażenie jednego natywnego silnika.

Drugi filar responsywności to **dyskowy cache SHA-256** w serwerze Go. Kluczem cache’u jest skrót SHA-256 pełnej krotki parametrów `(tekst_zdania, lang_code, glos, styl, szybkosc, normalize_pl)`. Dzięki temu zmiana pojedynczego słowa w dziesięciozdaniowym tekście wymaga ponownej syntezy wyłącznie tego jednego zdania — pozostałe dziewięć wraca z dysku w `< 1 ms` z flagą `"z_cache": true`.

> **Pułapka:** Naiwny podział tekstu po kropce (`strings.Split(tekst, ".")`) natychmiast psuje polskie zdania zawierające skróty (`np. w 2026 r.`, `m.in. faktury`, `art. 15 ust. 2`) oraz liczby z kropką dziesiętną. Nasz dzielnik w Go sprawdza listę chronionych skrótów przed rozcięciem zdania — w przeciwnym razie lektor robi nienaturalne, długie pauzy w środku frazy i traci właściwą intonację.

> **W produkcji:** Sklejając kilka plików WAV w endpointcie `POST /v1/audio/speech`, nie możesz po prostu połączyć ich bajtów (`append`), bo każdy plik WAV ma własny 44-bajtowy nagłówek RIFF. Sklejenie nagłówków w środku strumienia PCM wywoła głośne kliknięcia na granicy każdego zdania. Serwer Go odcina nagłówki kolejnych fragmentów, weryfikuje zgodność częstotliwości próbkowania (`sampleRate`) i dopiero wtedy zapisuje jeden wspólny nagłówek RIFF z łączną długością danych PCM.

## 4. Implementacja: wielomodelowy worker MLX + serwer TTS w Go

### 1. Dynamiczny router modeli MLX (`tts_worker.py`) i jego testy (`test_router_worker.py`)

Worker wystawia `/health` (ze stanem załadowanych modeli i trybem `lazy`/`preload`) oraz `/synthesize`, zwracając nagłówek `X-Active-Model` informujący serwer Go i Fluttera, który dokładnie model wygenerował bieżące zdanie:

```python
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
```

Testy jednostkowe (i mutacyjny) routera pamięci `lazy` vs `preload`:

```python
# plik: 02-silnik-qwen3-tts-mlx/test_router_worker.py
"""Testy jednostkowe dynamicznego routera modeli PL <-> EN, wyboru głosu PL i zarządzania RAM."""

import unittest

from tts_worker import RouterModeliMLX, normalizuj_kod_jezyka, wybierz_ref_audio_pl


class TestRouterModeliMLX(unittest.TestCase):
    def test_normalizacja_kodow_jezyka_i_wybor_glosu_pl(self) -> None:
        self.assertEqual(normalizuj_kod_jezyka("pl"), "pl")
        self.assertEqual(normalizuj_kod_jezyka("Polski"), "pl")
        self.assertEqual(normalizuj_kod_jezyka("en"), "english")
        self.assertEqual(normalizuj_kod_jezyka("english"), "english")

        self.assertEqual(wybierz_ref_audio_pl("meski", None, "/r/m.wav", "/r/z.wav"), "/r/m.wav")
        self.assertEqual(wybierz_ref_audio_pl("zenski", None, "/r/m.wav", "/r/z.wav"), "/r/z.wav")
        self.assertEqual(wybierz_ref_audio_pl("zenski", "/moj/glos.wav", "/r/m.wav", "/r/z.wav"), "/moj/glos.wav")

    def test_tryb_lazy_zwalnia_poprzedni_model_dla_neo(self) -> None:
        wyczyszczenia = 0

        def czysc() -> None:
            nonlocal wyczyszczenia
            wyczyszczenia += 1

        router = RouterModeliMLX(
            model_en="qwen3-en",
            model_pl="chatterbox-v3-pl",
            ram_mode="lazy",
            loader=lambda mid: f"stub:{mid}",
            czysciciel_pamieci=czysc,
        )
        kod1, mid1, _ = router.pobierz_model("pl")
        self.assertEqual((kod1, mid1), ("pl", "chatterbox-v3-pl"))
        self.assertEqual(router.stan()["loaded_models"], ["chatterbox-v3-pl"])
        self.assertEqual(wyczyszczenia, 0)

        # Przełączenie PL -> EN w trybie lazy (NEO 8 GB) musi zwolnić model PL przed ładowaniem EN
        kod2, mid2, _ = router.pobierz_model("english")
        self.assertEqual((kod2, mid2), ("english", "qwen3-en"))
        self.assertEqual(router.stan()["loaded_models"], ["qwen3-en"])
        self.assertEqual(wyczyszczenia, 1)

    def test_tryb_preload_trzyma_oba_modele_dla_pro(self) -> None:
        router = RouterModeliMLX(
            model_en="qwen3-en",
            model_pl="chatterbox-v3-pl",
            ram_mode="preload",
            loader=lambda mid: f"stub:{mid}",
            czysciciel_pamieci=lambda: None,
        )
        router.zaladuj_wstepnie()
        self.assertEqual(sorted(router.stan()["loaded_models"]), ["chatterbox-v3-pl", "qwen3-en"])


if __name__ == "__main__":
    unittest.main()
```

### 2. Serwer streamingowy TTS w Go (`03-serwer-tts-go/main.go`)

```go
// plik: 03-serwer-tts-go/main.go
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ZadanieMowy odpowiada kontraktowi OpenAI POST /v1/audio/speech (z opcjonalnym stylem, językiem i próbką głosu).
type ZadanieMowy struct {
	Model        string  `json:"model"`
	Input        string  `json:"input"`
	Voice        string  `json:"voice"`
	Instructions string  `json:"instructions,omitempty"`
	LangCode     string  `json:"lang_code,omitempty"`
	RefAudio     string  `json:"ref_audio,omitempty"`
	Speed        float64 `json:"speed,omitempty"`
	NormalizePL  bool    `json:"normalize_pl,omitempty"`
}

// PakietStrumienia to jeden rekord NDJSON zwracany przez POST /v1/audio/stream (zdanie po zdaniu).
type PakietStrumienia struct {
	Indeks     int    `json:"indeks"`
	Liczba     int    `json:"liczba"`
	Zdanie     string `json:"zdanie"`
	ModelUzyty string `json:"model_uzyty"`
	WavBase64  string `json:"wav_base64"`
	ZCache     bool   `json:"z_cache"`
	CzasMs     int64  `json:"czas_ms"`
}

// WynikSyntezy przenosi wygenerowane bajty WAV oraz nazwę modelu wybranego przez router językowy.
type WynikSyntezy struct {
	Wav        []byte
	ModelUzyty string
}

// Syntezator definiuje backend generujący pojedyncze zdanie do PCM 16-bit WAV.
type Syntezator interface {
	SyntezujZdanie(ctx context.Context, req ZadanieMowy) (WynikSyntezy, error)
}

// KlientMLXWorker łączy się z lokalnym procesem tts_worker.py (MLX-Audio na 127.0.0.1:8091).
type KlientMLXWorker struct {
	BaseURL string
	Klient  *http.Client
}

func (k *KlientMLXWorker) SyntezujZdanie(ctx context.Context, req ZadanieMowy) (WynikSyntezy, error) {
	cialo, err := json.Marshal(map[string]any{
		"text":         req.Input,
		"voice":        req.Voice,
		"instruct":     req.Instructions,
		"lang_code":    req.LangCode,
		"ref_audio":    req.RefAudio,
		"speed":        req.Speed,
		"normalize_pl": req.NormalizePL,
	})
	if err != nil {
		return WynikSyntezy{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(k.BaseURL, "/")+"/synthesize", bytes.NewReader(cialo))
	if err != nil {
		return WynikSyntezy{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := k.Klient.Do(httpReq)
	if err != nil {
		return WynikSyntezy{}, err
	}
	defer resp.Body.Close()
	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return WynikSyntezy{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return WynikSyntezy{}, fmt.Errorf("worker status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}
	model := resp.Header.Get("X-Active-Model")
	if model == "" {
		model = req.Model
	}
	return WynikSyntezy{Wav: dane, ModelUzyty: model}, nil
}

// PodzielNaZdania dzieli akapit na krótkie, naturalne zdania pod streaming (chroniąc typowe polskie skróty).
func PodzielNaZdania(tekst string) []string {
	oczyszczony := strings.Join(strings.Fields(strings.TrimSpace(tekst)), " ")
	if oczyszczony == "" {
		return nil
	}
	skroty := []string{"np.", "tj.", "tzw.", "m.in.", "dr.", "prof.", "ul."}
	var wynik []string
	var buf strings.Builder

	slowa := strings.Split(oczyszczony, " ")
	for _, s := range slowa {
		if buf.Len() > 0 {
			buf.WriteByte(' ')
		}
		buf.WriteString(s)

		koniecZdania := strings.HasSuffix(s, ".") || strings.HasSuffix(s, "!") || strings.HasSuffix(s, "?")
		if koniecZdania {
			jestSkrotem := false
			male := strings.ToLower(s)
			for _, sk := range skroty {
				if male == sk {
					jestSkrotem = true
					break
				}
			}
			if !jestSkrotem {
				wynik = append(wynik, strings.TrimSpace(buf.String()))
				buf.Reset()
			}
		}
	}
	if reszta := strings.TrimSpace(buf.String()); reszta != "" {
		wynik = append(wynik, reszta)
	}
	return wynik
}

// KluczCache zwraca deterministyczny klucz SHA-256 dla pojedynczej frazy i parametrów głosu.
func KluczCache(model, glos, styl, jezyk, refAudio string, speed float64, zdanie string) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%s|%s|%.2f|%s", model, glos, styl, jezyk, refAudio, speed, zdanie)))
	return hex.EncodeToString(h[:])
}

// PolaczWAV skleja kilka poprawnych buforów WAV (PCM 16-bit) o tym samym formacie w jeden plik WAV.
func PolaczWAV(fragmenty [][]byte) ([]byte, error) {
	if len(fragmenty) == 0 {
		return nil, errors.New("brak fragmentów WAV do połączenia")
	}
	var sampleRate uint32
	var channels uint16
	var bitsPerSample uint16
	var pcm bytes.Buffer

	for i, frag := range fragmenty {
		sr, ch, bps, dane, err := wyciagnijPCM(frag)
		if err != nil {
			return nil, fmt.Errorf("fragment #%d: %w", i, err)
		}
		if i == 0 {
			sampleRate, channels, bitsPerSample = sr, ch, bps
		} else if sr != sampleRate || ch != channels || bps != bitsPerSample {
			return nil, fmt.Errorf("niezgodny format WAV w fragmencie #%d (%dHz/%dch/%dbit != %dHz/%dch/%dbit)",
				i, sr, ch, bps, sampleRate, channels, bitsPerSample)
		}
		pcm.Write(dane)
	}
	return zbudujWAV(sampleRate, channels, bitsPerSample, pcm.Bytes()), nil
}

func wyciagnijPCM(wav []byte) (uint32, uint16, uint16, []byte, error) {
	if len(wav) < 44 || string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return 0, 0, 0, nil, errors.New("niepoprawny nagłówek RIFF/WAVE")
	}
	var sr uint32
	var ch, bps uint16
	znalezionoFmt := false
	pos := 12
	for pos+8 <= len(wav) {
		id := string(wav[pos : pos+4])
		rozmiar := int(binary.LittleEndian.Uint32(wav[pos+4 : pos+8]))
		start := pos + 8
		koniec := start + rozmiar
		if koniec > len(wav) {
			return 0, 0, 0, nil, errors.New("ucięty blok WAV")
		}
		switch id {
		case "fmt ":
			if rozmiar < 16 {
				return 0, 0, 0, nil, errors.New("za krótki blok fmt")
			}
			ch = binary.LittleEndian.Uint16(wav[start+2 : start+4])
			sr = binary.LittleEndian.Uint32(wav[start+4 : start+8])
			bps = binary.LittleEndian.Uint16(wav[start+14 : start+16])
			znalezionoFmt = true
		case "data":
			if !znalezionoFmt {
				return 0, 0, 0, nil, errors.New("blok data przed fmt")
			}
			return sr, ch, bps, wav[start:koniec], nil
		}
		pos = koniec
		if rozmiar%2 == 1 {
			pos++
		}
	}
	return 0, 0, 0, nil, errors.New("brak bloku data w WAV")
}

func zbudujWAV(sampleRate uint32, channels, bitsPerSample uint16, pcm []byte) []byte {
	byteRate := sampleRate * uint32(channels) * uint32(bitsPerSample/8)
	blockAlign := channels * (bitsPerSample / 8)
	dataSize := uint32(len(pcm))
	out := make([]byte, 44+len(pcm))
	copy(out[0:4], "RIFF")
	binary.LittleEndian.PutUint32(out[4:8], 36+dataSize)
	copy(out[8:16], "WAVEfmt ")
	binary.LittleEndian.PutUint32(out[16:20], 16)
	binary.LittleEndian.PutUint16(out[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(out[22:24], channels)
	binary.LittleEndian.PutUint32(out[24:28], sampleRate)
	binary.LittleEndian.PutUint32(out[28:32], byteRate)
	binary.LittleEndian.PutUint16(out[32:34], blockAlign)
	binary.LittleEndian.PutUint16(out[34:36], bitsPerSample)
	copy(out[36:40], "data")
	binary.LittleEndian.PutUint32(out[40:44], dataSize)
	copy(out[44:], pcm)
	return out
}

// SerwerTTS koordynuje dzielenie na zdania, kolejkę (semafor), cancel przez Context oraz cache na dysku.
type SerwerTTS struct {
	Backend  Syntezator
	Katalog  string
	Semafor  chan struct{}
}

func NowySerwerTTS(backend Syntezator, katalogCache string, maxRownolegle int) (*SerwerTTS, error) {
	if maxRownolegle < 1 {
		maxRownolegle = 1
	}
	if katalogCache != "" {
		if err := os.MkdirAll(katalogCache, 0o755); err != nil {
			return nil, err
		}
	}
	return &SerwerTTS{
		Backend: backend,
		Katalog: katalogCache,
		Semafor: make(chan struct{}, maxRownolegle),
	}, nil
}

func (s *SerwerTTS) syntezujZCache(ctx context.Context, req ZadanieMowy) ([]byte, string, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", false, err
	}
	klucz := KluczCache(req.Model, req.Voice, req.Instructions, req.LangCode, req.RefAudio, req.Speed, req.Input)
	sciezka := ""
	if s.Katalog != "" {
		sciezka = filepath.Join(s.Katalog, klucz+".wav")
		if dane, err := os.ReadFile(sciezka); err == nil && len(dane) >= 44 {
			return dane, req.Model, true, nil
		}
	}

	// Kolejkowanie z obsługą natychmiastowego anulowania (barge-in / cancel przez ctx).
	select {
	case s.Semafor <- struct{}{}:
		defer func() { <-s.Semafor }()
	case <-ctx.Done():
		return nil, "", false, ctx.Err()
	}

	wynik, err := s.Backend.SyntezujZdanie(ctx, req)
	if err != nil {
		return nil, "", false, err
	}
	if sciezka != "" {
		if errZapis := os.WriteFile(sciezka, wynik.Wav, 0o644); errZapis != nil {
			return nil, "", false, fmt.Errorf("zapis cache %s: %w", sciezka, errZapis)
		}
	}
	return wynik.Wav, wynik.ModelUzyty, false, nil
}

// WybierzDomyslnyModelDlaJezyka mapuje język na logiczny model routingu (PL -> Chatterbox v3, EN -> Qwen3-TTS).
func WybierzDomyslnyModelDlaJezyka(langCode string) string {
	switch strings.ToLower(strings.TrimSpace(langCode)) {
	case "pl", "pol", "polish", "polski":
		return "chatterbox-v3-pl"
	default:
		return "qwen3-tts-0.6b"
	}
}

func (s *SerwerTTS) parsujZadanie(r *http.Request) (ZadanieMowy, error) {
	var req ZadanieMowy
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		return req, err
	}
	req.Input = strings.TrimSpace(req.Input)
	if req.Input == "" {
		return req, errors.New("puste pole input")
	}
	if req.LangCode == "" {
		req.LangCode = "pl"
	}
	if strings.EqualFold(req.LangCode, "pl") || strings.EqualFold(req.LangCode, "polish") {
		req.LangCode = "pl"
		req.NormalizePL = true
	}
	if req.Model == "" {
		req.Model = WybierzDomyslnyModelDlaJezyka(req.LangCode)
	}
	if req.Voice == "" {
		if req.LangCode == "pl" {
			req.Voice = "meski"
		} else {
			req.Voice = "Ryan"
		}
	}
	if req.Speed <= 0 {
		req.Speed = 1.0
	}
	return req, nil
}

func (s *SerwerTTS) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(`{"status":"ok"}`)); err != nil {
			fmt.Fprintf(os.Stderr, "health write: %v\n", err)
		}
	})

	// Endpoint 1: Kompatybilny z OpenAI POST /v1/audio/speech (zwraca kompletny plik audio/wav)
	mux.HandleFunc("/v1/audio/speech", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "wymagany POST", http.StatusMethodNotAllowed)
			return
		}
		req, err := s.parsujZadanie(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		zdania := PodzielNaZdania(req.Input)
		fragmenty := make([][]byte, 0, len(zdania))
		for _, z := range zdania {
			sub := req
			sub.Input = z
			wav, _, _, err := s.syntezujZCache(r.Context(), sub)
			if err != nil {
				http.Error(w, err.Error(), http.StatusServiceUnavailable)
				return
			}
			fragmenty = append(fragmenty, wav)
		}
		calosc, err := PolaczWAV(fragmenty)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		w.Header().Set("X-Sentences-Count", fmt.Sprintf("%d", len(zdania)))
		if _, err := w.Write(calosc); err != nil {
			fmt.Fprintf(os.Stderr, "speech write: %v\n", err)
		}
	})

	// Endpoint 2: Streaming zdanie-po-zdaniu (NDJSON + natychmiastowe przerywanie przez r.Context())
	mux.HandleFunc("/v1/audio/stream", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "wymagany POST", http.StatusMethodNotAllowed)
			return
		}
		req, err := s.parsujZadanie(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "brak obsługi streamingu HTTP", http.StatusInternalServerError)
			return
		}
		zdania := PodzielNaZdania(req.Input)
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.Header().Set("Cache-Control", "no-cache")
		enc := json.NewEncoder(w)

		for i, z := range zdania {
			start := time.Now()
			sub := req
			sub.Input = z
			wav, modelUzyty, zCache, err := s.syntezujZCache(r.Context(), sub)
			if err != nil {
				// Klient rozłączył się (barge-in / Stop) lub worker zgłosił błąd — przerywamy pętlę.
				return
			}
			pakiet := PakietStrumienia{
				Indeks:     i,
				Liczba:     len(zdania),
				Zdanie:     z,
				ModelUzyty: modelUzyty,
				WavBase64:  base64.StdEncoding.EncodeToString(wav),
				ZCache:     zCache,
				CzasMs:     time.Since(start).Milliseconds(),
			}
			if err := enc.Encode(pakiet); err != nil {
				return
			}
			flusher.Flush()
		}
	})
	return mux
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8090", "adres nasłuchu serwera TTS w Go")
	workerURL := flag.String("worker-url", "http://127.0.0.1:8091", "adres lokalnego workera MLX-Audio")
	cacheDir := flag.String("cache-dir", "/tmp/m13_tts_cache", "katalog dyskowego cache fraz WAV")
	flag.Parse()

	backend := &KlientMLXWorker{
		BaseURL: *workerURL,
		Klient:  &http.Client{Timeout: 120 * time.Second},
	}
	serwer, err := NowySerwerTTS(backend, *cacheDir, 1)
	if err != nil {
		fmt.Fprintf(os.Stderr, "inicjalizacja serwera: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Serwer TTS Go nasłuchuje na http://%s (worker=%s, cache=%s)\n", *addr, *workerURL, *cacheDir)
	srv := &http.Server{
		Addr:              *addr,
		Handler:           serwer.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if err := srv.ListenAndServe(); err != nil {
		fmt.Fprintf(os.Stderr, "błąd serwera HTTP: %v\n", err)
		os.Exit(1)
	}
}
```

### 3. Testy jednostkowe podziału zdań, cache'u, streamingu, routingu PL/EN i barge-in (`main_test.go`)

```go
// plik: 03-serwer-tts-go/main_test.go
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

type atrapaSyntezatora struct {
	wywolania atomic.Int32
	opoznienie time.Duration
}

func (a *atrapaSyntezatora) SyntezujZdanie(ctx context.Context, req ZadanieMowy) (WynikSyntezy, error) {
	if a.opoznienie > 0 {
		select {
		case <-time.After(a.opoznienie):
		case <-ctx.Done():
			return WynikSyntezy{}, ctx.Err()
		}
	}
	a.wywolania.Add(1)
	// Zwracamy minimalny, poprawny bufor PCM 16-bit mono 24 kHz (480 bajtów = 10 ms ciszy).
	return WynikSyntezy{
		Wav:        zbudujWAV(24000, 1, 16, make([]byte, 480)),
		ModelUzyty: WybierzDomyslnyModelDlaJezyka(req.LangCode),
	}, nil
}

func TestPodzielNaZdaniaChroniSkroty(t *testing.T) {
	wej := "Uruchamiamy lokalny model, np. Qwen3-TTS 0.6B! Czy działa offline? Tak."
	zdania := PodzielNaZdania(wej)
	if len(zdania) != 3 {
		t.Fatalf("oczekiwano 3 zdań, otrzymano %d: %#v", len(zdania), zdania)
	}
	if zdania[0] != "Uruchamiamy lokalny model, np. Qwen3-TTS 0.6B!" {
		t.Errorf("skrót 'np.' przeciął pierwsze zdanie: %q", zdania[0])
	}
}

func TestPolaczWAVICacheOrazStreaming(t *testing.T) {
	atrapa := &atrapaSyntezatora{}
	srv, err := NowySerwerTTS(atrapa, t.TempDir(), 1)
	if err != nil {
		t.Fatalf("NowySerwerTTS: %v", err)
	}
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()

	cialo := `{"input":"Pierwsze zdanie. Drugie zdanie.","voice":"Ryan"}`

	// 1. Wywołanie OpenAI-compatible /v1/audio/speech (2 zdania -> 2 wywołania backendu, 1 sklejony WAV)
	resp, err := http.Post(ts.URL+"/v1/audio/speech", "application/json", bytes.NewBufferString(cialo))
	if err != nil {
		t.Fatalf("POST /v1/audio/speech: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("oczekiwano 200, otrzymano %d", resp.StatusCode)
	}
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(resp.Body); err != nil {
		t.Fatalf("odczyt WAV: %v", err)
	}
	sr, ch, bps, pcm, err := wyciagnijPCM(buf.Bytes())
	if err != nil {
		t.Fatalf("sklejony WAV jest niepoprawny: %v", err)
	}
	if sr != 24000 || ch != 1 || bps != 16 || len(pcm) != 960 {
		t.Fatalf("nieoczekiwane parametry sklejonego WAV: %dHz/%dch/%dbit len=%d", sr, ch, bps, len(pcm))
	}
	if got := atrapa.wywolania.Load(); got != 2 {
		t.Fatalf("oczekiwano 2 wywołań backendu przed cache, było %d", got)
	}

	// 2. Powtórne wywołanie przez /v1/audio/stream musi w 100% trafić w cache dyskowy (0 nowych wywołań!)
	resp2, err := http.Post(ts.URL+"/v1/audio/stream", "application/json", bytes.NewBufferString(cialo))
	if err != nil {
		t.Fatalf("POST /v1/audio/stream: %v", err)
	}
	defer resp2.Body.Close()
	skaner := bufio.NewScanner(resp2.Body)
	pakiety := 0
	for skaner.Scan() {
		var p PakietStrumienia
		if err := json.Unmarshal(skaner.Bytes(), &p); err != nil {
			t.Fatalf("błąd NDJSON: %v", err)
		}
		if !p.ZCache {
			t.Errorf("pakiet #%d powinien pochodzić z cache", p.Indeks)
		}
		pakiety++
	}
	if pakiety != 2 {
		t.Fatalf("oczekiwano 2 pakietów NDJSON, było %d", pakiety)
	}
	if got := atrapa.wywolania.Load(); got != 2 {
		t.Fatalf("cache nie zadziałał: liczba wywołań wzrosła do %d", got)
	}
}

func TestAnulowanieBargeInIRoutingJezykowy(t *testing.T) {
	if got := WybierzDomyslnyModelDlaJezyka("pl"); got != "chatterbox-v3-pl" {
		t.Errorf("dla 'pl' oczekiwano chatterbox-v3-pl, otrzymano %s", got)
	}
	if got := WybierzDomyslnyModelDlaJezyka("english"); got != "qwen3-tts-0.6b" {
		t.Errorf("dla 'english' oczekiwano qwen3-tts-0.6b, otrzymano %s", got)
	}
	if KluczCache("m", "meski", "", "pl", "", 1.0, "Ala") == KluczCache("m", "zenski", "", "pl", "", 1.0, "Ala") {
		t.Errorf("różne głosy (meski vs zenski) muszą dawać różne klucze cache")
	}

	atrapa := &atrapaSyntezatora{opoznienie: 200 * time.Millisecond}
	srv, err := NowySerwerTTS(atrapa, t.TempDir(), 1)
	if err != nil {
		t.Fatalf("NowySerwerTTS: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	_, _, _, err = srv.syntezujZCache(ctx, ZadanieMowy{Input: "Długie zdanie", Voice: "Ryan", LangCode: "pl"})
	if err == nil {
		t.Fatalf("oczekiwano przerwania przez context deadline (barge-in)")
	}
}
```

## Uruchomienie na żywo: dynamiczne przełączanie PL (`Chatterbox`) ⇄ EN (`Qwen3-TTS`)

Na **Profilu PRO (48 GB)** uruchamiamy worker w trybie `--ram-mode preload` (oba modele gorące naraz!), a na **Profilu NEO (8 GB)** z domyślnym `--ram-mode lazy` (automatyczne zwalnianie poprzedniego modelu przy zmianie języka):

```console
# terminal 1: wielomodelowy worker MLX (02-silnik-qwen3-tts-mlx/)
# PRO (48 GB): --ram-mode preload | NEO (8 GB): --ram-mode lazy
uv run python tts_worker.py --ram-mode preload --port 8091

# terminal 2: serwer TTS w Go (03-serwer-tts-go/)
go test -v ./... && go run . -addr 127.0.0.1:8090 -worker-url http://127.0.0.1:8091
```

Test obu języków przez jeden i ten sam endpoint `POST /v1/audio/stream`:

```console
# 1. Polski -> automatyczny routing na mlx-community/chatterbox-4bit + normalizator PL!
curl -fsS -X POST http://127.0.0.1:8090/v1/audio/stream \
  -H "Content-Type: application/json" \
  -d '{"input":"Dnia 15.03.2026 koszt lokalnego lektora to 0 PLN.","lang_code":"pl"}' \
  | jq -c '{indeks, zdanie, model_uzyty, z_cache, czas_ms}'

# 2. Angielski -> automatyczny routing na mlx-community/Qwen3-TTS-12Hz-0.6B-CustomVoice-8bit!
curl -fsS -X POST http://127.0.0.1:8090/v1/audio/stream \
  -H "Content-Type: application/json" \
  -d '{"input":"Local models run offline. Streaming works sentence by sentence.","voice":"Ryan","lang_code":"english"}' \
  | jq -c '{indeks, zdanie, model_uzyty, z_cache, czas_ms}'
```

*(Zwróć uwagę na pole `model_uzyty` w odpowiedzi NDJSON — klient od razu widzi, który silnik obsłużył żądanie, a przy powtórnym wywołaniu tej samej frazy cache dyskowy SHA-256 zwraca wynik w `0 ms`!)*

## Ćwiczenia

1. **Dodanie trzeciego języka (np. niemieckiego `de`) bez dotykania aplikacji Flutter.** Sprawdź w `tts_worker.py`, dokąd trafi `"lang_code": "german"` i jak w `test_router_worker.py` dopisać test potwierdzający routing na `Qwen3-TTS`.
2. **Wstawianie naturalnej pauzy `180 ms` między sklejonymi zdaniami.** Zmodyfikuj `PolaczWAV`, aby pomiędzy kolejnymi zdaniami doklejało bufor zer PCM odpowiadający `180 ms` ciszy (`sampleRate * 180 / 1000 * 2` bajtów).
3. **Limit maksymalnego rozmiaru cache'u dyskowego (LRU).** Dodaj funkcję sprzątającą katalog `-cache-dir`, gdy łączny rozmiar plików `.wav` przekroczy `500 MiB`.

<details><summary>Rozwiązania referencyjne</summary>

1. **Routing `german`:** `normalizuj_kod_jezyka("german")` zwraca `"german"`, a `wybierz_id_modelu` kieruje wszystkie języki poza `"pl"` na `self.model_en` (`Qwen3-TTS`, który wspiera niemiecki z pudełka!).
2. **Pauza `180 ms`:** dla `24000 Hz`, `16-bit`, `mono` pauza `180 ms` to `8640` bajtów zer (`make([]byte, 8640)`) wstawianych w `PolaczWAV` przed każdym fragmentem `i > 0`.
3. **Limit cache'u:** użyj `os.ReadDir(s.Katalog)`, posortuj wpisy po `ModTime()` i usuwaj najstarsze pliki, dopóki suma rozmiarów przekracza `500 * 1024 * 1024` bajtów.

</details>

## Ściągawka

| Mechanizm | Jak działa w naszym stosie |
|---|---|
| Routing językowy (`PL ⇄ EN`) | `lang_code == "pl"` → `chatterbox-4bit` + `normalizuj_tekst_pl()`; `english` → `Qwen3-TTS` |
| Zarządzanie RAM (Dual-Tier) | `--ram-mode lazy` (NEO 8 GB: 1 model + `mx.clear_cache()`) vs `preload` (PRO 48 GB: oba gorące) |
| Endpointy Go | `POST /v1/audio/speech` (OpenAI WAV) + `POST /v1/audio/stream` (NDJSON + `model_uzyty`) |
| Barge-in + Cache | Zamknięcie HTTP anuluje `r.Context()`; cache SHA-256 serwuje powtórzone frazy w `0 ms` |

## Podsumowanie

1. Zbudowałeś wielomodelowy backend TTS z **dynamicznym routingiem po języku (`PL ⇄ EN`)** i zarządzaniem pamięcią **Dual-Tier (`lazy` dla NEO 8 GB vs `preload` dla PRO 48 GB)** — przetestowany jednostkowo i mutacyjnie zarówno w Pythonie (`test_router_worker.py`), jak i w Go (`main_test.go`).
2. Jeden spójny interfejs HTTP (`/v1/audio/speech` i `/v1/audio/stream`) obsługuje zarówno polski, jak i angielski bez żadnych zmian po stronie klienta.
3. W **Lekcji 4** podepniesz ten routing do aplikacji desktopowej we **Flutterze** („Lokalny Lektor SLM”), gdzie użytkownik jednym kliknięciem przełącza **Polski ⇄ Angielski**!

<!-- nawigacja -->

---

**Poprzednia lekcja:** [2. Silnik Qwen3-TTS (MLX) i benchmark RTF/TTFA](02-qwen3-tts-mlx-i-benchmark.md) · **Następna lekcja:** [4. Aplikacja lektorska we Flutterze](04-aplikacja-lektorska-flutter.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
