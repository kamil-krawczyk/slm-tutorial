# Dziennik weryfikacji: Moduł 03, Lekcja 02 — Silniki inferencji (`llama.cpp`, Ollama, MLX i vLLM)

- **Data weryfikacji:** 2026-12-28
- **Plik lekcji:** `03-ekosystem-i-optymalizacja/02-silniki-inferencji.md`
- **Kod lekcji:** `03-ekosystem-i-optymalizacja/code/02-porownanie-silnikow/`
- **Środowisko:** Apple M4 Pro (48 GiB RAM, 273 GB/s, macOS 27.3.1, `darwin/arm64`), `nix-shell` (`go 1.27.4`, `llama-cpp 1.1.1` build `12977`, `ollama 0.40.21`), Python `.venv` (`mlx 0.33.0`, `mlx-lm 0.32.2`)

## 1. Testy jednostkowe i test mutacyjny

- `go test -v ./...` w `code/02-porownanie-silnikow/`: `PASS` (`0.256s` — `TestParsujLinieSSE`, `TestZmierzStrumien`).
- Test mutacyjny: zmiana `if payload == "[DONE]" {` na `if false {` spowodowała błąd w obu testach (`TestParsujLinieSSE` i `TestZmierzStrumien`) — mutacja zabita.

## 2. Benchmark `llama-bench` (`Qwen3-4B-Q4_K_M` vs `Qwen3-14B-Q4_K_M`)

Polecenie:
```console
llama-bench -m "$M4" -m "$M14" -p 512 -n 128 -r 3
```
Wynik (MTL, `ngl=-1`):
- `qwen3 4B Q4_K - Medium` (`2.32 GiB`, `4.02 B`): `pp512 = 835.54 ± 0.35 t/s`, `tg128 = 75.81 ± 1.60 t/s`
- `qwen3 14B Q4_K - Medium` (`8.38 GiB`, `14.77 B`): `pp512 = 240.96 ± 0.33 t/s`, `tg128 = 27.05 ± 0.04 t/s`

## 3. Porównanie serwerów przez klienta SSE w Go (`max_tokens=96`, 3 próby po rozgrzewce)

- **`llama-server` 1.1.1** (`Qwen/Qwen3-4B-GGUF:Q4_K_M`, port `8080`):
  - TTFT: `88 ms` (próba 1), `13–14 ms` (próby 2–3)
  - Czas całkowity: `1.219–1.295 s`
  - Szybkość: `78.7–78.8 tok/s`
- **`mlx_lm.server` 0.32.2** (`mlx-community/Qwen3-4B-4bit`, port `8081`):
  - TTFT: `129 ms` (próba 1), `32–74 ms` (próby 2–3)
  - Czas całkowity: `1.156–1.259 s`
  - Szybkość: `84.1–84.5 tok/s`

## 4. Weryfikacja CLI Ollama

- `ollama --version`: `client version is 0.40.21`
- `ollama create --help`: zweryfikowane flagi `-f`/`--file` (domyślnie `Modelfile`), `OLLAMA_HOST` domyślnie `127.0.0.1:11434`.

## 5. Zastrzeżenie sprzętowe

- **vLLM** omawiany architektonicznie dla serwerów Linux + GPU NVIDIA/AMD (nie uruchamiany na Apple Silicon macOS — jawnie zaznaczone w lekcji).
- Brak fizycznej maszyny NEO 8 GB RAM w tej sesji; model klasy NEO (`Qwen3-4B-Q4_K_M`, 2,32 GiB) uruchomiono na M4 Pro.
