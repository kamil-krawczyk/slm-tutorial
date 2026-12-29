# Dziennik weryfikacji: Moduł 07, Lekcja 01 — Lokalne VLM i OCR dokumentów do JSON

- **Data weryfikacji:** 2026-12-28
- **Plik lekcji:** `07-multimodalnosc-vision-audio/01-lokalny-vlm-ocr-do-json.md`
- **Kod lekcji:** `07-multimodalnosc-vision-audio/code/01-vlm-ocr-faktura/`
- **Środowisko:** Apple M4 Pro (48 GiB RAM, macOS 27.3.1), `nix-shell` (`go 1.27.4`, `llama-cpp 1.1.1`, `ffmpeg 9.0.2`)

## 1. Zweryfikowane modele VLM / OCR (Commercial-Safe)

- `unsloth/Qwen3-VL-4B-Instruct-GGUF`: SHA `00c00da0690c4b14b5539b02c4ea5d7c9102b35e`, licencja `apache-2.0`, pliki `Qwen3-VL-4B-Instruct-Q4_K_M.gguf` (`2 381 MiB`) + `mmproj-BF16.gguf` (`800 MiB`).
- Zweryfikowano także w API HF: `ggml-org/SmolVLM-500M-Instruct-GGUF` (`apache-2.0`, SHA `72e98600`), `PaddlePaddle/PaddleOCR-VL` (`apache-2.0`, SHA `96702227`), `deepseek-ai/DeepSeek-OCR` (`mit`, SHA `9f30c71f`).

## 2. Testy jednostkowe i test mutacyjny

- `go test -v ./...`: `PASS` (`0.329s` — `TestZakodujObrazDataURL`, `TestWalidujFaktureOCR`).
- Test mutacyjny: zmiana `if math.Abs(sumaPoz-f.BruttoPLN) > 0.05 {` na `if false {` spowodowała porażkę `TestWalidujFaktureOCR` — mutacja zabita.

## 3. Uruchomienie na żywo (`Qwen3-VL-4B-Instruct-Q4_K_M` + `mmproj-BF16.gguf`)

- Wygenerowano `/tmp/m7_test/faktura_testowa.png` (`960×560`, 69 KiB) przez `ffmpeg drawtext` z `expansion=none`.
- Czas przetwarzania VLM: **`4.361 s`**.
- Odczytano 100% pól (`FV/2026/07/042`, `2026-07-15`, `Biuro Techniczne Alfa Sp. z o.o.`, `526-104-08-28`, `netto=1000.0`, `vat=230.0`, `brutto=1230.0`, 2 pozycje `393.6` + `836.4`).
- `Walidacja arytmetyczna: OK`.
