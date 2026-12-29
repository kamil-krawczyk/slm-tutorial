#!/usr/bin/env python3
# plik: 03-gguf-vs-mlx/mlx_bench/bench_mlx.py
"""Benchmark Qwen3-4B w formacie MLX (4-bit) na Apple Silicon: TTFT, tok/s i pamięć Metal."""

from __future__ import annotations

import os
import statistics
import time

import mlx.core as mx
from mlx_lm import load, stream_generate
from mlx_lm.sample_utils import make_sampler


def zbuduj_prompt(tokenizer, docelowe_tokeny: int) -> str:
    baza = "Lokalny model językowy przetwarza dokument finansowy w pamięci zunifikowanej Apple Silicon. "
    powtorzenia = max(1, docelowe_tokeny // 16)
    tekst = baza * powtorzenia + "Podsumuj krótko."
    wiadomosci = [{"role": "user", "content": tekst}]
    return tokenizer.apply_chat_template(
        wiadomosci,
        tokenize=False,
        add_generation_prompt=True,
        enable_thinking=False,
    )


def zmierz_generowanie(model, tokenizer, prompt: str, max_tokens: int) -> tuple[int, float, int, float, float]:
    sampler = make_sampler(temp=0.0)
    ostatnia = None
    start = time.perf_counter()
    for odpowiedz in stream_generate(model, tokenizer, prompt=prompt, max_tokens=max_tokens, sampler=sampler):
        ostatnia = odpowiedz
    calkowity = time.perf_counter() - start
    if ostatnia is None:
        raise RuntimeError("model nie wygenerował żadnego tokenu")
    return (
        ostatnia.prompt_tokens,
        ostatnia.prompt_tps,
        ostatnia.generation_tokens,
        ostatnia.generation_tps,
        calkowity,
    )


def main() -> None:
    model_id = os.environ.get("SLM_MLX_MODEL", "mlx-community/Qwen3-4B-4bit")
    print(f"Urządzenie MLX: {mx.default_device()} | Model: {model_id}")

    model, tokenizer = load(model_id)
    pamiec_po_zaladowaniu_mib = mx.get_active_memory() / (1024 * 1024)
    print(f"Aktywna pamięć Metal po załadowaniu wag: {pamiec_po_zaladowaniu_mib:.1f} MiB")

    # Rozgrzewka kompilująca grafy Metal
    prompt_512 = zbuduj_prompt(tokenizer, 512)
    zmierz_generowanie(model, tokenizer, prompt_512, max_tokens=16)

    pp_wyniki: list[float] = []
    tg_wyniki: list[float] = []
    prompt_tok = 0
    for proba in range(1, 4):
        mx.reset_peak_memory()
        p_tok, p_tps, g_tok, g_tps, _ = zmierz_generowanie(model, tokenizer, prompt_512, max_tokens=128)
        szczyt_mib = mx.get_peak_memory() / (1024 * 1024)
        prompt_tok = p_tok
        pp_wyniki.append(p_tps)
        tg_wyniki.append(g_tps)
        print(
            f"Próba {proba} (prompt {p_tok} tok, gen {g_tok} tok): "
            f"prefill {p_tps:.1f} tok/s (TTFT {p_tok/p_tps*1000:.0f} ms) | "
            f"decode {g_tps:.1f} tok/s | szczyt Metal {szczyt_mib:.1f} MiB"
        )

    print(
        f"Zakres 3 prób (prompt ~{prompt_tok} tok): "
        f"prefill {min(pp_wyniki):.1f}–{max(pp_wyniki):.1f} tok/s (mediana {statistics.median(pp_wyniki):.1f}) | "
        f"decode {min(tg_wyniki):.1f}–{max(tg_wyniki):.1f} tok/s (mediana {statistics.median(tg_wyniki):.1f})"
    )

    # Sprawdzenie dynamicznego wzrostu pamięci przy dłuższym prompcie (~2048 tokenów)
    prompt_2048 = zbuduj_prompt(tokenizer, 2048)
    mx.reset_peak_memory()
    p_tok2, p_tps2, _, g_tps2, _ = zmierz_generowanie(model, tokenizer, prompt_2048, max_tokens=32)
    szczyt_2048_mib = mx.get_peak_memory() / (1024 * 1024)
    print(
        f"Dłuższy prompt ({p_tok2} tok): prefill {p_tps2:.1f} tok/s (TTFT {p_tok2/p_tps2*1000:.0f} ms) | "
        f"decode {g_tps2:.1f} tok/s | szczyt Metal {szczyt_2048_mib:.1f} MiB"
    )


if __name__ == "__main__":
    main()
