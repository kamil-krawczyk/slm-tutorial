# Dziennik weryfikacji: Moduł 03, Lekcja 03 — Prefix Caching i Speculative Decoding

- **Data weryfikacji:** 2026-12-28
- **Plik lekcji:** `03-ekosystem-i-optymalizacja/03-prefix-caching-i-speculative-decoding.md`
- **Kod lekcji:** `03-ekosystem-i-optymalizacja/code/03-optymalizacja-latencji/`
- **Środowisko:** Apple M4 Pro (48 GiB RAM, 273 GB/s, macOS 27.3.1, `darwin/arm64`), `nix-shell` (`go 1.27.4`, `llama-cpp 1.1.1` build `12977`)

## 1. Zweryfikowane modele i licencje

| Repozytorium | Plik | Rozmiar | SHA (cache HF) | Licencja |
|---|---|---:|---|---|
| `Qwen/Qwen3-0.6B-GGUF` | `Qwen3-0.6B-Q8_0.gguf` | 609 MiB | `23749fefcc72300e3a2ad315e1317431b06b590a` | `apache-2.0` |
| `Qwen/Qwen3-4B-GGUF` | `Qwen3-4B-Q4_K_M.gguf` | 2,32 GiB | `bc640142...` | `apache-2.0` |
| `Qwen/Qwen3-14B-GGUF` | `Qwen3-14B-Q4_K_M.gguf` | 8,38 GiB | `530227a7...` | `apache-2.0` |
| `Qwen/Qwen3-32B-GGUF` | `Qwen3-32B-Q4_K_M.gguf` | 18,40 GiB | `938a7432...` | `apache-2.0` |

## 2. Testy jednostkowe i test mutacyjny

- `go test -v ./...`: `PASS` (`0.259s` — `TestZbudujDokument`, `TestWyslijStream`).
- Test mutacyjny: zmiana `if c.Timings.PredictedPerSecond > 0 {` na `if false {` spowodowała błąd w `TestWyslijStream` (`TokNaS` przeliczone z lokalnego czasu zamiast `84.5`) — mutacja zabita.

## 3. Pomiary Prefix Caching (`-tryb prefix-cache`, regulamin 9 231 znaków)

- `Qwen3-4B-Q4_K_M`: zimny TTFT `4.233 s`, ciepłe TTFT `105–109 ms`, przyspieszenie **`39.2x`**.
- `Qwen3-14B-Q4_K_M`: zimny TTFT `13.679 s`, ciepłe TTFT `308–312 ms`, przyspieszenie **`43.9x`**.

## 4. Pomiary Speculative Decoding (`-tryb speculative`, 3 próby, `max_tokens=180`)

### Diagnoza flag w `llama-cpp 1.1.1`
- Stare flagi `--draft-max`/`--draft-min` usunięte; samo `--spec-draft-model` bez `--spec-type draft-simple` ładowało plik draftu bez uruchamiania spekulacji (`0%` różnicy, brak statystyk `draft acceptance` w logu).
- Dodanie `--spec-type draft-simple --spec-draft-model ... --spec-draft-n-max 8` aktywowało dekodowanie spekulatywne (potwierdzone w logu `common_specu: adding speculative implementation 'draft-simple'`).

### Wyniki (Bazowe vs `--spec-type draft-simple`)
- `Qwen3-14B-Q4_K_M` bez draftu: Kod Go+JSON `27.0 tok/s` (`7.05–7.06 s`), Proza PL `26.7–27.1 tok/s` (`5.58–5.65 s`).
- `Qwen3-14B-Q4_K_M` + `0.6B-Q8_0`:
  - Kod Go+JSON: **`33.1–33.7 tok/s`** (`5.724–5.829 s`), `draft acceptance = 0.44551 (139/312)`, `mean len = 4.56` (**`1.24x` szybciej**).
  - Proza PL: `17.5–17.8 tok/s` (`8.267–8.390 s`), `draft acceptance = 0.17585 (83/472)`, `mean len = 2.41` (**`−34%` regresja**).
- `Qwen3-32B-Q4_K_M` bez draftu: Kod Go+JSON `12.1–12.2 tok/s` (`15.61–15.78 s`), Proza PL `12.2 tok/s` (`14.44–14.46 s`).
- `Qwen3-32B-Q4_K_M` + `0.6B-Q8_0`:
  - Kod Go+JSON: **`19.1–19.1 tok/s`** (`10.320–10.349 s`), `draft acceptance = 0.47635 (141/296)`, `mean len = 4.71` (**`1.57x` szybciej**).
  - Proza PL: `8.8–8.8 tok/s` (`20.969–20.972 s`), `draft acceptance = 0.14907 (96/644)`, `mean len = 2.16` (**`−28%` regresja**).
