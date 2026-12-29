# Dziennik weryfikacji — Moduł 15, Lekcja 1: Load test, kolejki i degradacja

- **Data:** 2026-12-29
- **Maszyna i system:** Apple M4 Pro, 48 GiB RAM, macOS (darwin/arm64)
- **Aktywny profil:** `neo` (`Qwen3-4B-Q4_K_M.gguf`, `-c 4096 -np 4 -ngl 99`)
- **Środowisko (`shell.nix`):** `go 1.27.4`, `llama-server 1.1.1`

## Użyte modele i licencje (Commercial-Safe)

| Model | Repozytorium / tag | Rewizja / digest | Rozmiar | Licencja |
|---|---|---|---|---|
| Qwen3-4B | `Qwen/Qwen3-4B-GGUF` (`Qwen3-4B-Q4_K_M.gguf`) | `bc640142c66e1fdd12af0bd68f40445458f3869b` | ~2,5 GiB | Apache 2.0 |

## Wyniki weryfikacji i live load testu

- **Testy jednostkowe:** `PASS` (2/2 testy: `TestPoliczPercentyle`, `TestBramaObciazeniaZwraca429IRetryAfterPrzyWysyceniu`).
- **Live load test (`llama-server -c 4096 -np 4 -ngl 99`, `max-tokens=24`):**
  ```text
  RSS przed obciazeniem (KiB): 3183328
  Rownolegli= 1 | udane= 1 bledy=0 | TTFT(ms) p50=63.6 p95=63.6 p99=63.6 | tok/s p50=79.3 p95=79.3
  Rownolegli=10 | udane=10 bledy=0 | TTFT(ms) p50=806.5 p95=1323.5 p99=1323.5 | tok/s p50=47.2 p95=54.4
  Rownolegli=25 | udane=25 bledy=0 | TTFT(ms) p50=1638.4 p95=2681.0 p99=3132.5 | tok/s p50=48.6 p95=48.8
  Rownolegli=50 | udane=50 bledy=0 | TTFT(ms) p50=3192.1 p95=5776.3 p99=6261.1 | tok/s p50=48.0 p95=49.3
  RSS po obciazeniu (KiB): 3210400
  ```
- **Weryfikacja mutacyjna:** wyłączenie `if aktualna > b.limitKolejki` → padł `TestBramaObciazeniaZwraca429IRetryAfterPrzyWysyceniu` (`kody=map[200:6]`).
- **`narzedzia/sprawdz_lekcje.py`:** wynik `0 błędów`.
