# Dziennik weryfikacji: Moduł 08, Lekcja 02 — Warsztat LoRA w MLX, GGUF i Multi-LoRA

- **Data weryfikacji:** 2026-12-28
- **Plik lekcji:** `08-finetuning-i-destylacja/02-lora-mlx-multi-lora-i-dpo.md`
- **Kod lekcji:** `08-finetuning-i-destylacja/code/02-lora-mlx/` (`lora_config.yaml`, `eval_lora.py`)
- **Środowisko:** Apple M4 Pro (48 GiB RAM, macOS 27.3.1), Python `.venv` (`mlx 0.33.0`, `mlx-lm 0.32.2`), `llama-cpp 1.1.1`

## 1. Trening LoRA na żywo (`mlx_lm.lora`)

- Model bazowy: `mlx-community/Qwen3-4B-4bit` (`2,11 GiB`, Apache 2.0).
- Parametry trenowane: `0.091% (3.670M / 4022.468M)`, `8 layers`, `rank=8`, `mask_prompt=true`, `iters=40`, `batch_size=2`, `lr=1e-4`.
- Przebieg straty:
  - `iter 1`: `val_loss = 1.357`
  - `iter 10`: `train_loss = 0.644` (`136 tok/s`)
  - `iter 20`: `val_loss = 0.675`, `train_loss = 0.275` (`177 tok/s`) — punkt minimum walidacyjnego
  - `iter 30`: `train_loss = 0.129` (`176 tok/s`)
  - `iter 40`: `val_loss = 0.885`, `train_loss = 0.076` (`176 tok/s`) — widoczny początek przeuczenia
- Zapisany adapter: `/tmp/m8_adapter_klauzule/adapters.safetensors` (`15 MiB`) + `adapter_config.json` (`1.1 KiB`).

## 2. Ewaluacja obiektywna PRZED i PO LoRA (`eval_lora.py`, `valid.jsonl`, 6 klauzul, bez JSON Schema)

- Bazowy `Qwen3-4B-4bit` (bez LoRA): `JSON=0/6 | ryzyko=0/6 | kategoria=0/6 | czas=10.65s` (wszystkie w blokach ```` ```json ````).
- Po destylacji + LoRA (`15 MiB`): **`JSON=5/6 | ryzyko=4/6 | kategoria=4/6 | czas=8.80s`** (1 przypadek ucięty przy `max_tokens=160`).

## 3. Weryfikacja CLI `mlx_lm.fuse` i `llama-server --lora`

- `mlx_lm.fuse --help`: potwierdzono flagi `--dequantize`, `--export-gguf`, `--gguf-path`.
- `llama-server --help`: potwierdzono flagi `--lora`, `--lora-scaled`, `--lora-init-without-apply` (`POST /lora-adapters`).
