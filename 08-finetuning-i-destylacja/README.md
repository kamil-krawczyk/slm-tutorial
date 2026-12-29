# Moduł 8: Fine-tuning i destylacja (PRO → NEO)

Celem tego modułu jest nauczenie małego modelu (`4B`) jednej wyspecjalizowanej umiejętności biznesowej na poziomie znacznie większego modelu (`14B–32B`): od twardego drzewa decyzyjnego (*kiedy fine-tuning ma sens*), przez **lokalną destylację wiedzy (*Teacher → Student*)** w Go, aż po **trening LoRA w MLX** na Profilu PRO (48 GB), ewaluację PRZED/PO, eksport GGUF, **Multi-LoRA** oraz przegląd **DPO/GRPO**.

## Wymagania wstępne i środowisko

- Ukończenie [Modułu 6: Lokalny RAG](../06-lokalny-rag/README.md) oraz środowiska MLX z [Modułu 2](../02-sprzet-i-kwantyzacja/03-formaty-i-srodowiska-sprzetowe.md).
- Środowisko narzędzi deklaruje [shell.nix](shell.nix) (`go 1.27.4`, `llama-cpp 1.1.1`, `python3`, `uv`) + `.venv` z `mlx 0.33.0` i `mlx-lm 0.32.2`.
- Modele (wszystkie **Apache 2.0**):
  - Nauczyciel (PRO): `Qwen/Qwen3-14B-GGUF:Q4_K_M` (`8,38 GiB`, albo `Qwen3-32B-Q4_K_M`),
  - Uczeń (NEO / MLX): `mlx-community/Qwen3-4B-4bit` (`2,11 GiB`).

Wejście do środowiska modułu (z katalogu `08-finetuning-i-destylacja/`):

```console
nix-shell
```

## Spis lekcji

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. Drzewo decyzyjne, mechanika LoRA/QLoRA i lokalna destylacja (Teacher → Student)](01-drzewo-decyzyjne-i-destylacja.md) | `code/01-destylacja-teacher/` | [weryfikacja/01-drzewo-decyzyjne-i-destylacja.md](weryfikacja/01-drzewo-decyzyjne-i-destylacja.md) |
| 2 | [2. Warsztat LoRA w MLX, konwersja do GGUF, Multi-LoRA i przegląd DPO/GRPO](02-lora-mlx-multi-lora-i-dpo.md) | `code/02-lora-mlx/` | [weryfikacja/02-lora-mlx-multi-lora-i-dpo.md](weryfikacja/02-lora-mlx-multi-lora-i-dpo.md) |

## Zakres modułu

| Zagadnienie | Lekcja i sekcja |
|---|---|
| Drzewo decyzyjne: Prompting → Structured Output → Workflow → RAG → Fine-tuning | [01-drzewo-decyzyjne-i-destylacja.md — sekcja 1](01-drzewo-decyzyjne-i-destylacja.md#1-drzewo-decyzyjne-kiedy-fine-tuning-ma-sens-a-kiedy-to-strata-czasu) |
| Mechanika LoRA i QLoRA oraz budowa jakościowego zbioru danych JSONL | [01-drzewo-decyzyjne-i-destylacja.md — sekcje 2 i 3](01-drzewo-decyzyjne-i-destylacja.md#2-jak-działa-lora-i-qlora-bez-trenowania-całego-modelu) |
| Destylacja wiedzy (*Teacher → Student*) lokalnie: PRO (`14B`) → NEO (`4B`) | [01-drzewo-decyzyjne-i-destylacja.md — sekcje 3 i 4](01-drzewo-decyzyjne-i-destylacja.md#3-lokalna-destylacja-teacher--student-w-go-01-destylacja-teacher) |
| Praktyczny warsztat LoRA w `mlx-lm` na Apple Silicon + ewaluacja PRZED/PO | [02-lora-mlx-multi-lora-i-dpo.md — sekcje 1 i 2](02-lora-mlx-multi-lora-i-dpo.md#1-trening-lora-w-mlx-lm-i-obserwacja-overfittingu) |
| Konwersja do GGUF (`mlx_lm.fuse`), Multi-LoRA (hot-swapping w `llama-server`) oraz DPO/GRPO | [02-lora-mlx-multi-lora-i-dpo.md — sekcje 3 i 4](02-lora-mlx-multi-lora-i-dpo.md#3-łączenie-eksport-gguf-i-multi-lora-hot-swapping-na-8-gb-ram) |
