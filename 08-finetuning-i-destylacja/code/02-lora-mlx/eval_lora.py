# plik: 02-lora-mlx/eval_lora.py
"""Porównanie jakości i formatu ucznia (Qwen3-4B-4bit MLX) PRZED i PO fine-tuningu LoRA."""

from __future__ import annotations

import argparse
import json
import sys
import time
from pathlib import Path

from mlx_lm import generate, load
from mlx_lm.sample_utils import make_sampler


def wczytaj_walidacyjne(sciezka: Path) -> list[dict]:
    wiersze = []
    for linia in sciezka.read_text(encoding="utf-8").splitlines():
        linia = linia.strip()
        if linia:
            wiersze.append(json.loads(linia))
    return wiersze


def ocen_model(model_id: str, adapter_path: str | None, przyklady: list[dict]) -> dict:
    etykieta = f"{model_id} + LoRA({Path(adapter_path).name})" if adapter_path else f"{model_id} (bazowy, bez LoRA)"
    model, tokenizer = load(model_id, adapter_path=adapter_path)
    sampler = make_sampler(temp=0.0)

    poprawny_json = 0
    zgodne_ryzyko = 0
    zgodna_kat = 0
    t0 = time.perf_counter()

    for idx, p in enumerate(przyklady, start=1):
        wiad = p["messages"][:2]  # system + user (bez odpowiedzi asystenta)
        oczek = json.loads(p["messages"][2]["content"])

        prompt = tokenizer.apply_chat_template(
            wiad,
            tokenize=False,
            add_generation_prompt=True,
            enable_thinking=False,
        )
        wyj = generate(model, tokenizer, prompt=prompt, max_tokens=160, sampler=sampler, verbose=False).strip()

        status = "BŁĄD JSON"
        try:
            got = json.loads(wyj)
            poprawny_json += 1
            r_ok = got.get("ryzyko") == oczek["ryzyko"]
            k_ok = got.get("kategoria") == oczek["kategoria"]
            if r_ok:
                zgodne_ryzyko += 1
            if k_ok:
                zgodna_kat += 1
            status = f"JSON OK | ryzyko={got.get('ryzyko')}(oczek {oczek['ryzyko']}) | kat={got.get('kategoria')}(oczek {oczek['kategoria']})"
        except json.JSONDecodeError:
            status = f"BŁĄD JSON: {wyj[:70]!r}"
        print(f"  [{idx}/{len(przyklady)}] {status}")

    czas = time.perf_counter() - t0
    n = len(przyklady)
    print(f"Podsumowanie [{etykieta}]: JSON={poprawny_json}/{n} | ryzyko={zgodne_ryzyko}/{n} | kategoria={zgodna_kat}/{n} | czas={czas:.2f}s\n")
    return {
        "json_ok": poprawny_json,
        "ryzyko_ok": zgodne_ryzyko,
        "kat_ok": zgodna_kat,
        "n": n,
        "czas_s": czas,
    }


def main() -> int:
    parser = argparse.ArgumentParser(description="Ewaluacja MLX Qwen3-4B przed i po LoRA.")
    parser.add_argument("--model", default="mlx-community/Qwen3-4B-4bit")
    parser.add_argument("--valid", default="/tmp/m8_dane/valid.jsonl")
    parser.add_argument("--adapter", default="/tmp/m8_adapter_klauzule")
    args = parser.parse_args()

    przyklady = wczytaj_walidacyjne(Path(args.valid))
    if not przyklady:
        print("Brak przykładów w pliku walidacyjnym.", file=sys.stderr)
        return 1

    print("=== 1. Ewaluacja modelu bazowego (BEZ LoRA, BEZ wymuszania gramatyką JSON Schema) ===")
    ocen_model(args.model, None, przyklady)

    print("=== 2. Ewaluacja po destylacji i fine-tuningu LoRA (BEZ wymuszania gramatyką) ===")
    ocen_model(args.model, args.adapter, przyklady)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
