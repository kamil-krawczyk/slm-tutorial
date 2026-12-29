# Dziennik weryfikacji: Moduł 08, Lekcja 01 — Drzewo decyzyjne, LoRA i destylacja Teacher -> Student

- **Data weryfikacji:** 2026-12-28
- **Plik lekcji:** `08-finetuning-i-destylacja/01-drzewo-decyzyjne-i-destylacja.md`
- **Kod lekcji:** `08-finetuning-i-destylacja/code/01-destylacja-teacher/`
- **Środowisko:** Apple M4 Pro (48 GiB RAM, macOS 27.3.1), `nix-shell` (`go 1.27.4`, `llama-cpp 1.1.1`), model-nauczyciel `Qwen/Qwen3-14B-GGUF:Q4_K_M` (Apache 2.0)

## 1. Testy jednostkowe i test mutacyjny

- `go test -v ./...`: `PASS` (`0.318s` — `TestWalidujPrzyklad`, `TestZapiszJSONL`).
- Test mutacyjny: zmiana `if !dozwoloneRyzyka[k.Ryzyko] {` na `if false {` spowodowała porażkę `TestWalidujPrzyklad` — mutacja zabita.

## 2. Uruchomienie destylacji na żywo (`Qwen3-14B-Q4_K_M` → `/tmp/m8_dane`)

- Przetworzono 24 polskie klauzule umowne B2B.
- Zaakceptowano: `24/24` (`train.jsonl = 18`, `valid.jsonl = 6`), odrzucono: `0`.
- Wszystkie rekordy przeszły walidację `WalidujPrzyklad` i zostały zapisane w formacie ChatML JSONL dla `mlx_lm.lora`.
