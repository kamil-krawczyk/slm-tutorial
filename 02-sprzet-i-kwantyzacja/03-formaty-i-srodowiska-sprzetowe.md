---
id: "03"
title: "Formaty modeli (GGUF, MLX, ONNX/LiteRT, AWQ/EXL2) i środowiska sprzętowe"
difficulty: "intermediate"
section: "02-sprzet-i-kwantyzacja"
prerequisites:
  - "02-sprzet-i-kwantyzacja/02-kwantyzacja-bez-tajemnic.md"
---

# 3. Formaty modeli (GGUF, MLX, ONNX/LiteRT, AWQ/EXL2) i środowiska sprzętowe

## Informacje o module

- **Poziom trudności:** intermediate
- **Wymagania wstępne:** [2. Kwantyzacja bez tajemnic](02-kwantyzacja-bez-tajemnic.md), podstawy Go i elementarna obsługa środowiska `uv` z [rozdziału 0](../00-przygotowanie-srodowiska.md).
- **Cele nauki:**
  1. Odczytać binarny nagłówek pliku **GGUF** w czystym Go i rozumieć, dlaczego jeden samowystarczalny plik wygrywa w dystrybucji na desktop i mobile.
  2. Zmierzyć i porównać ten sam 4-bitowy model (`Qwen3-4B`) w formacie **GGUF (`llama.cpp`)** kontra **MLX (`mlx-lm`)** na Apple Silicon pod kątem szybkości i alokacji pamięci.
  3. Rozróżniać zastosowania formatów **GGUF**, **MLX**, **ONNX / LiteRT** oraz serwerowych **AWQ / EXL2 / FP8**.
  4. Dobrać właściwą klasę sprzętu (**CPU**, **GPU CUDA/ROCm**, **Unified Memory / Metal**, **NPU**) do budżetu, poboru mocy i typu produktu (B2C offline vs B2B on-premise).

---

Ten sam model językowy — na przykład `Qwen3-4B` — znajdziesz na Hugging Face w co najmniej pięciu różnych formatach plików: `.gguf`, `safetensors` pod MLX, `.onnx`, `.litertlm` oraz pakiety `AWQ`. Na pierwszy rzut oka wygląda to jak zbędna fragmentacja. W rzeczywistości każdy z tych formatów powstał pod inne środowisko sprzętowe i inny sposób uruchamiania.

W tej lekcji rozłożysz na czynniki pierwsze nagłówek binarny pliku **GGUF** krótkim programem w Go, zmierzysz bezpośrednio **GGUF kontra MLX** na tym samym `Qwen3-4B` na Apple M4 Pro, a potem ułożysz mapę pozostałych formatów i czterech klas sprzętu (CPU, dyskretne GPU, pamięć zunifikowana i NPU), żeby w kolejnych modułach bez wahania wybierać właściwy zestaw.

Wszystkie polecenia wykonujesz w katalogu `slm-tutorial/02-sprzet-i-kwantyzacja/` wewnątrz `nix-shell`.

## 1. Format GGUF pod maską (i parser nagłówka w Go)

**GGUF** (*GPT-Generated Unified Format*) to format stworzony dla `llama.cpp` (i używany też pod spodem przez Ollamę). Rozwiązuje największy ból dystrybucji modeli w aplikacjach desktopowych i mobilnych: zamiast katalogu z dwudziestoma plikami (`config.json`, `tokenizer.json`, `tokenizer_config.json`, podzielone pliki `.safetensors`), cały model — architektura, słownik tokenizera, szablon czatu i skwantyzowane tensory wag — leży w **jednym pliku binarnym**.

Plik GGUF ma prostą budowę z trzema blokami ułożonymi po kolei:

```mermaid
flowchart LR
    H["Nagłówek (24 bajty)<br/>'GGUF' + wersja + liczba tensorów + liczba KV"] --> M["Metadane KV<br/>architektura, warstwy, słownik, szablon czatu"]
    M --> T["Indeks + wyrównane tensory wag<br/>gotowe do mmap() bez kopiowania"]
```

To wyrównanie tensorów w trzecim bloku ma ogromne znaczenie dla czasu startu aplikacji: silnik może zmapować plik bezpośrednio do przestrzeni adresowej przez `mmap`, dzięki czemu system operacyjny ładuje strony z dysku SSD na żądanie i ponowny start już rozgrzanego modelu (obecnego w page cache systemu) zajmuje poniżej sekundy.

Zobaczmy ten 24-bajtowy nagłówek na własne oczy, bez żadnej zewnętrznej biblioteki — używając wyłącznie `encoding/binary` z biblioteki standardowej Go (`code/03-gguf-vs-mlx/naglowek_gguf/main.go`):

```go nocheck
if _, err := io.ReadFull(r, n.Magia[:]); err != nil {
	return n, fmt.Errorf("odczyt sygnatury: %w", err)
}
if string(n.Magia[:]) != "GGUF" {
	return n, fmt.Errorf("niepoprawna sygnatura %q (oczekiwano \"GGUF\")", string(n.Magia[:]))
}
binary.Read(r, binary.LittleEndian, &n.Wersja)
binary.Read(r, binary.LittleEndian, &n.LiczbaTens)
binary.Read(r, binary.LittleEndian, &n.LiczbaKV)
```

<details><summary>Pełny plik: <code>03-gguf-vs-mlx/naglowek_gguf/main.go</code> (66 linii)</summary>

```go
// plik: 03-gguf-vs-mlx/naglowek_gguf/main.go
package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

// NaglowekGGUF reprezentuje stały 24-bajtowy nagłówek pliku GGUF v2/v3.
type NaglowekGGUF struct {
	Magia       [4]byte
	Wersja      uint32
	LiczbaTens  uint64
	LiczbaKV    uint64
	RozmiarPlik int64
}

// OdczytajNaglowekGGUF wczytuje sygnaturę "GGUF", wersję oraz liczniki tensorów i metadanych.
func OdczytajNaglowekGGUF(r io.Reader) (NaglowekGGUF, error) {
	var n NaglowekGGUF
	if _, err := io.ReadFull(r, n.Magia[:]); err != nil {
		return n, fmt.Errorf("odczyt sygnatury: %w", err)
	}
	if string(n.Magia[:]) != "GGUF" {
		return n, fmt.Errorf("niepoprawna sygnatura %q (oczekiwano \"GGUF\")", string(n.Magia[:]))
	}
	if err := binary.Read(r, binary.LittleEndian, &n.Wersja); err != nil {
		return n, fmt.Errorf("odczyt wersji: %w", err)
	}
	if n.Wersja < 2 || n.Wersja > 3 {
		return n, fmt.Errorf("nieobsługiwana wersja GGUF: %d", n.Wersja)
	}
	if err := binary.Read(r, binary.LittleEndian, &n.LiczbaTens); err != nil {
		return n, fmt.Errorf("odczyt liczby tensorów: %w", err)
	}
	if err := binary.Read(r, binary.LittleEndian, &n.LiczbaKV); err != nil {
		return n, fmt.Errorf("odczyt liczby metadanych KV: %w", err)
	}
	return n, nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "użycie: go run . <ścieżka-do-pliku.gguf> [kolejne-pliki...]")
		os.Exit(1)
	}
	for _, sciezka := range os.Args[1:] {
		f, err := os.Open(sciezka)
		if err != nil {
			fmt.Fprintf(os.Stderr, "błąd otwarcia %s: %v\n", sciezka, err)
			os.Exit(1)
		}
		info, err := f.Stat()
		if err != nil {
			f.Close()
			fmt.Fprintf(os.Stderr, "błąd stat %s: %v\n", sciezka, err)
			os.Exit(1)
		}
		nagl, err := OdczytajNaglowekGGUF(f)
		f.Close()
		if err != nil {
			fmt.Fprintf(os.Stderr, "błąd parsowania %s: %v\n", sciezka, err)
			os.Exit(1)
		}
		nagl.RozmiarPlik = info.Size()
		fmt.Printf("%s\n  format: %s v%d | rozmiar: %.2f GiB | tensory: %d | wpisy metadanych KV: %d\n",
			info.Name(), string(nagl.Magia[:]), nagl.Wersja,
			float64(nagl.RozmiarPlik)/(1024*1024*1024), nagl.LiczbaTens, nagl.LiczbaKV)
	}
}
```

</details>

<details><summary>Pełny plik testów: <code>03-gguf-vs-mlx/naglowek_gguf/main_test.go</code> (36 linii)</summary>

```go
// plik: 03-gguf-vs-mlx/naglowek_gguf/main_test.go
package main

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestOdczytajNaglowekGGUF(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString("GGUF")
	if err := binary.Write(&buf, binary.LittleEndian, uint32(3)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(&buf, binary.LittleEndian, uint64(398)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(&buf, binary.LittleEndian, uint64(29)); err != nil {
		t.Fatal(err)
	}

	surowe := append([]byte(nil), buf.Bytes()...)
	nagl, err := OdczytajNaglowekGGUF(bytes.NewReader(surowe))
	if err != nil {
		t.Fatalf("nieoczekiwany błąd: %v", err)
	}
	if nagl.Wersja != 3 || nagl.LiczbaTens != 398 || nagl.LiczbaKV != 29 {
		t.Errorf("nieoczekiwany nagłówek: %+v", nagl)
	}

	zle := append([]byte("NOPE"), surowe[4:]...)
	if _, err := OdczytajNaglowekGGUF(bytes.NewReader(zle)); err == nil {
		t.Errorf("oczekiwano błędu dla złej sygnatury magicznej")
	}
}
```

</details>

Uruchom parser z katalogu `code/03-gguf-vs-mlx/naglowek_gguf/` na trzech plikach z cache:

```console
cd code/03-gguf-vs-mlx/naglowek_gguf
go test -v ./...
go run . \
  "$(find ~/.cache/huggingface/hub -name '*Bielik-1.5B*.gguf' | head -n 1)" \
  "$(find ~/.cache/huggingface/hub -name 'Qwen3-4B-Q4_K_M.gguf' | head -n 1)" \
  "$(find ~/.cache/huggingface/hub -name 'Qwen3-14B-Q4_K_M.gguf' | head -n 1)"
```

```text
# Przykładowe wyjście (Apple M4 Pro, go 1.27.4)
Bielik-1.5B-v3.0-Instruct.Q8_0.gguf
  format: GGUF v3 | rozmiar: 1.58 GiB | tensory: 515 | wpisy metadanych KV: 42
Qwen3-4B-Q4_K_M.gguf
  format: GGUF v3 | rozmiar: 2.33 GiB | tensory: 398 | wpisy metadanych KV: 28
Qwen3-14B-Q4_K_M.gguf
  format: GGUF v3 | rozmiar: 8.38 GiB | tensory: 443 | wpisy metadanych KV: 28
```

## 2. GGUF kontra MLX na Apple Silicon: bezpośredni pomiar

**MLX** to otwarta biblioteka Apple (licencja MIT) zaprojektowana od podstaw pod układy Apple Silicon i pamięć zunifikowaną. Modele w ekosystemie `mlx-lm` trzymane są jako pliki `safetensors` + `config.json` + pliki tokenizera (układ znany z Hugging Face), ze skwantyzowanymi grupami 4-bitowymi lub 8-bitowymi dopasowanymi wprost do sprzętowych operacji GPU Metal.

Sprawdźmy na tym samym modelu `Qwen3-4B` (4-bit) i tej samej maszynie Apple M4 Pro, czym MLX różni się w praktyce od `llama.cpp` (GGUF):
- **Repozytorium MLX:** `mlx-community/Qwen3-4B-4bit` (**Apache 2.0**, rozmiar pobrania `model.safetensors`: **2 158 MiB / ~2,11 GiB**, zapisane w `~/.cache/huggingface/hub`).

Utwórz izolowane środowisko Python arm64 w katalogu `code/03-gguf-vs-mlx/mlx_bench/` (wewnątrz `nix-shell`) i uruchom benchmark:

```console
cd code/03-gguf-vs-mlx/mlx_bench
uv sync --python 3.12
.venv/bin/python bench_mlx.py
```

<details><summary>Pełny skrypt: <code>03-gguf-vs-mlx/mlx_bench/bench_mlx.py</code> (90 linii)</summary>

```python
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
```

</details>

```text
# Przykładowe wyjście (Apple M4 Pro, mlx 0.33.0, mlx-lm 0.32.2, mlx-community/Qwen3-4B-4bit)
Urządzenie MLX: Device(gpu, 0) | Model: mlx-community/Qwen3-4B-4bit
Aktywna pamięć Metal po załadowaniu wag: 2159.8 MiB
Próba 1 (prompt 787 tok, gen 26 tok): prefill 861.9 tok/s (TTFT 913 ms) | decode 91.4 tok/s | szczyt Metal 3051.3 MiB
Próba 2 (prompt 787 tok, gen 26 tok): prefill 857.0 tok/s (TTFT 918 ms) | decode 91.2 tok/s | szczyt Metal 3051.3 MiB
Próba 3 (prompt 787 tok, gen 26 tok): prefill 860.3 tok/s (TTFT 915 ms) | decode 90.9 tok/s | szczyt Metal 3051.3 MiB
Zakres 3 prób (prompt ~787 tok): prefill 857.0–861.9 tok/s (mediana 860.3) | decode 90.9–91.4 tok/s (mediana 91.2)
Dłuższy prompt (3091 tok): prefill 794.8 tok/s (TTFT 3889 ms) | decode 79.9 tok/s | szczyt Metal 3218.4 MiB
```

Porównajmy oba formaty na tej samej maszynie Apple M4 Pro:

| Cecha (`Qwen3-4B`, 4-bit) | GGUF (`llama-cpp 1.1.1`, `Q4_K_M`) | MLX (`mlx-lm 0.32.2`, `4bit`) |
|---|---|---|
| **Rozmiar wag na dysku** | 2,32 GiB (1 plik `.gguf`) | **2,11 GiB** (katalog z `safetensors`) |
| **Prędkość *prefill*** | 834–837 tok/s (`pp512`) | **857–862 tok/s** (`787` tok) |
| **Prędkość *decode*** | 79,6 tok/s (`tg128`) | **90,9–91,4 tok/s** (**+14,6% szybciej**) |
| **Alokacja KV Cache** | Statyczna z góry pod `--ctx-size` | **Dynamiczna** (rośnie z długością: `3051 → 3218 MiB`) |
| **Przenośność i fine-tuning** | macOS, Linux, Windows, Android, iOS; świetny do osadzania w Go/Dart | Wyłącznie Apple Silicon; natywny fine-tuning LoRA/QLoRA (Moduł 8) |

Zwróć uwagę na dwa detale tego porównania:
1. Skąd się wzięło **+14,6% przewagi MLX** (`91,2` vs `79,6 tok/s`)? Po części z natywnych kerneli Metal w MLX, a po części z czystej matematyki pamięci: `mlx-community/Qwen3-4B-4bit` ma jednorodną 4-bitową kwantyzację grupową (`2,11 GiB`), a `Q4_K_M` trzyma wybrane wrażliwe warstwy w `Q6_K` (`2,32 GiB`, czyli o ~10% więcej bajtów do przeczytania z pamięci!).
2. Zobacz też ostatni wiersz wyjścia MLX: gdy prompt urósł z `787` do `3 091` tokenów, aktywny szczyt Metal urósł dynamicznie z `3 051,3` do `3 218,4 MiB` (potwierdzając różnicę wobec statycznej alokacji z góry w `llama.cpp`), a prędkość generowania spadła z `91,2` do `79,9 tok/s`, bo przy każdym nowym tokenie GPU musi dodatkowo odczytywać kilkaset megabajtów zapełnionego KV Cache!

## 3. Pozostałe formaty: ONNX / LiteRT oraz AWQ / EXL2 / FP8

Świat lokalnego AI nie kończy się na GGUF i MLX. Kiedy wyjdziesz poza laptopa deweloperskiego — w stronę telefonów z Androidem albo firmowych serwerów z kartami NVIDIA — spotkasz dwie inne rodziny formatów:

| Format | Główne silniki | Docelowe środowisko | Mocne strony | Ograniczenia |
|---|---|---|---|---|
| **GGUF** | `llama.cpp`, Ollama, `fllama` | Desktop, serwery CPU/GPU, aplikacje Go i Flutter | 1 plik, `mmap`, działa wszędzie (Metal, CUDA, Vulkan, CPU), najszybsze wsparcie nowych modeli | Brak natywnego treningu LoRA; przy dużym równoległym batchingu wolniejszy niż vLLM |
| **MLX** | `mlx-lm`, `mlx-audio`, `mflux` | Wyłącznie **macOS Apple Silicon** | Najwyższa wydajność na Macach, dynamiczny KV Cache, natywny fine-tuning LoRA/QLoRA | Nie działa na Linuksie, Windows ani Androidzie |
| **ONNX / LiteRT (TFLite)** | ONNX Runtime (Mobile / GenAI), LiteRT-LM | **Telefony (Android/iOS)**, przeglądarki (WebGPU), systemy *embedded* | Znakomite wsparcie dla małych modeli wyspecjalizowanych (embeddingi, OCR, STT, klasyfikatory) i akceleratorów **NPU** | Konwersja nowych architektur LLM bywa kłopotliwa; w aplikacjach Flutter do czystych LLM często prościej wbudować `llama.cpp` przez FFI |
| **AWQ / EXL2 / FP8** | **vLLM**, SGLang, ExLlamaV2 | **Serwery z dyskretnymi GPU NVIDIA** (CUDA) | **AWQ** (*Activation-aware Weight Quantization*) i **FP8** wykorzystują sprzętowe rdzenie Tensor przy *continuous batching* dla 20–100 równoległych użytkowników; **EXL2** pozwala precyzyjnie dobrać ułamkową liczbę bitów (np. `4.65 bpw`) pod konkretny limit VRAM | Wymagają dedykowanych GPU (głównie NVIDIA); nie nadają się do aplikacji klienckich na sprzęcie użytkownika |

## 4. Środowiska sprzętowe: CPU, GPU, Unified Memory i NPU

Dobór formatu zawsze idzie w parze z wyborem architektury sprzętowej. Cztery główne klasy sprzętu różnią się trzema parametrami: **pojemnością pamięci**, **przepustowością pamięci (GB/s)** oraz **poborem mocy**:

| Sprzęt | Typowa pamięć | Typowa przepustowość | Przykładowa moc | Najlepsze zastosowanie dla SLM |
|---|---|---|---:|---|
| **CPU (x86 / ARM)** | 16–256+ GiB RAM | 40–100 GB/s (DDR4/DDR5) | 25–150 W | Tanie serwery bez GPU, bardzo małe modele (0,5B–3B), zadania w tle bez rygoru niskiego TTFT |
| **Dyskretne GPU (CUDA / ROCm)** | 8–24 GiB VRAM (konsumenckie) · 48–80 GiB (serwerowe) | 300–1 008 GB/s (GDDR6X) · do 3 350 GB/s (HBM3) | 150–450 W | Serwery firmowe z wieloma użytkownikami (`vLLM` + `AWQ`/`FP8`), błyskawiczny *prefill* (krótki TTFT) i wysoka przepustowość zbiorcza |
| **Pamięć zunifikowana (Apple Silicon / Metal)** | 8–192+ GiB (wspólne CPU+GPU) | 60–546+ GB/s (M4 Pro: 273 GB/s, Max: 546 GB/s) | 10–60 W | Stacje robocze deweloperskie, lokalne serwery B2B on-premise (Mac Studio / MacBook Pro), cicha praca 24/7 z dużymi modelami 14B–32B+ przy niskim rachunku za prąd |
| **NPU (Apple Neural Engine, Qualcomm Hexagon)** | Współdzielony RAM urządzenia | Zależna od układu; zoptymalizowana pod stałe kształty tensorów | **2–8 W** | Smartfony i aplikacje działające na baterii: wykrywanie mowy, STT, klasyfikatory, małe embeddingi i modele ONNX/LiteRT |

> **W produkcji:** nie zakładaj, że „skoro Mac ma Neural Engine (NPU), to `llama.cpp` lub MLX na nim działa”. Współczesne silniki LLM na macOS (`llama.cpp` i `mlx`) wykonują niemal 100% obliczeń na **GPU Metal**, ponieważ GPU daje bezpośredni dostęp do pełnej przepustowości pamięci zunifikowanej i elastycznie obsługuje zmienne długości kontekstu. NPU w telefonach i Macach błyszczy głównie tam, gdzie kształty wejść są stałe (np. audio w ramkach 30 s, obrazy stałej rozdzielczości, modele CoreML/LiteRT).

## Ćwiczenia

1. **Inspekcja wszystkich plików GGUF w cache.** W katalogu `code/03-gguf-vs-mlx/naglowek_gguf/` uruchom `go run .` na `Qwen3-8B-Q8_0.gguf` i `Qwen3-32B-Q4_K_M.gguf` (jeśli pobrałeś je w lekcji 2) albo na dowolnych plikach `.gguf` z `~/.cache/huggingface/hub`. Ile tensorów ma `Qwen3-32B` w porównaniu z `Qwen3-4B` (`398` tensorów) i dlaczego ta liczba rośnie niemal proporcjonalnie do liczby warstw?
2. **Test mutacyjny parsera GGUF.** W `code/03-gguf-vs-mlx/naglowek_gguf/main.go` zwróć uwagę na warunek `if n.Wersja < 2 || n.Wersja > 3`. Dopisz w `main_test.go` przypadek testowy dla nieobsługiwanej wersji `1` (albo `99`) i sprawdź, czy `go test -v ./...` przechodzi, a po usunięciu tego `if`-a test faktycznie pada.
3. **Dobór formatu i sprzętu (3 scenariusze komercyjne).** Dla każdego z poniższych projektów wybierz konkretny format modelu i klasę sprzętu oraz podaj jedno zdanie uzasadnienia:
   - *(a)* aplikacja desktopowa we Flutterze dla prawników na Windows i macOS (100% offline, łatwa aktualizacja jednym plikiem),
   - *(b)* wewnętrzny serwer API dla 40 pracowników jednocześnie korzystających z modelu 14B–32B w biurze,
   - *(c)* lokalny warsztat fine-tuningu LoRA i destylacji na MacBooku Pro 48 GB.

<details><summary>Rozwiązania referencyjne</summary>

1. **Oczekiwany wynik (zweryfikowany na plikach w cache):**
   - `Qwen3-4B` (36 warstw) ma **398 tensorów** (`36 × 11 + 2 = 398`: po 11 tensorów na warstwę + embedding i norma/wyjście),
   - `Qwen3-8B` (36 warstw) ma również **399 tensorów** (36 warstw + oddzielny tensor `output.weight`),
   - `Qwen3-32B` (64 warstwy) ma **707 tensorów** (`64 × 11 + 3 = 707`).
   Każda warstwa Transformera składa się z tej samej stałej liczby macierzy (projekcje Q/K/V/O, normalizacje i warstwy MLP), więc liczba tensorów rośnie liniowo z liczbą warstw.
2. **Rozwiązanie:** w `TestOdczytajNaglowekGGUF` wystarczy zbudować bufor z `"GGUF"` i `uint32(99)` (oraz dowolnymi dwoma `uint64`) i sprawdzić `if _, err := OdczytajNaglowekGGUF(&bufZlaWersja); err == nil { t.Errorf(...) }`. Test przechodzi z warunkiem sprawdzającym wersję i pada po jego usunięciu.
3. **Rekomendacje:**
   - **(a) Aplikacja desktopowa Windows + macOS:** **GGUF** (`llama.cpp` jako sidecar albo przez FFI) na **GPU Metal / Vulkan / CPU** — jeden samowystarczalny plik ułatwia pobieranie z weryfikacją SHA-256 i działa na obu systemach operacyjnych (MLX odpadłby na Windows).
   - **(b) Serwer API dla 40 pracowników jednocześnie:** **AWQ lub FP8** w **vLLM** na **serwerowym/dyskretnym GPU NVIDIA** (albo Mac Studio z wysoką przepustowością przy mniejszym obciążeniu, lecz przy 40 równoległych użytkownikach *continuous batching* na GPU CUDA daje wielokrotnie wyższą przepustowość zbiorczą i krótszy TTFT).
   - **(c) Lokalny fine-tuning LoRA na MacBooku Pro 48 GB:** **MLX (`mlx-lm`)** na **pamięci zunifikowanej Apple Silicon** — natywne kernele treningowe Metal bez kopiowania przez PCIe i wykorzystanie pełnych ~36 GiB pamięci (przerobisz to w Module 8).

</details>

## Ściągawka

| Cel | Format | Sprzęt / silnik |
|---|---|---|
| Jednoplikowa dystrybucja wieloplatformowa (Go, Flutter, CLI) | **GGUF (`Q4_K_M`)** | `llama.cpp` (Metal / CUDA / Vulkan / CPU) |
| Maksymalna szybkość i fine-tuning na Macach Apple Silicon | **MLX (`4bit` / `8bit`)** | `mlx-lm` na GPU Metal (pamięć zunifikowana) |
| Małe modele na smartfony (embeddingi, OCR, audio) i NPU | **ONNX / LiteRT** | ONNX Runtime Mobile / LiteRT |
| Serwer firmowy dla dziesiątek użytkowników naraz | **AWQ / FP8** | `vLLM` / SGLang na GPU NVIDIA |

## Podsumowanie

1. Plik **GGUF** łączy 24-bajtowy nagłówek, metadane KV, słownik tokenizera i wyrównane tensory wag w jednym pliku gotowym do szybkiego ładowania przez `mmap`.
2. Na tym samym `Qwen3-4B` (4-bit) i maszynie Apple M4 Pro natywny **MLX** osiągnął medianę **91,2 tok/s** wobec **79,6 tok/s** w `llama.cpp` (GGUF `Q4_K_M`, +14,6%), alokując przy tym KV Cache dynamicznie (`3051 → 3218 MiB` przy przejściu z 787 do 3 091 tokenów).
3. Wybór formatu wynika ze środowiska docelowego: **GGUF** do aplikacji wieloplatformowych (Go/Flutter), **MLX** do maków i fine-tuningu, **ONNX/LiteRT** do modeli mobilnych/NPU, a **AWQ/FP8** do serwerów GPU z wieloma użytkownikami.
4. Przy doborze sprzętu zawsze patrz na trzy liczby naraz: **pojemność pamięci** (czy model + KV się zmieści), **przepustowość pamięci w GB/s** (ile wyniesie `tok/s`) oraz **pobór mocy i cenę** (TCO w Module 12).

<!-- nawigacja -->

---

**Poprzednia lekcja:** [2. Kwantyzacja bez tajemnic](02-kwantyzacja-bez-tajemnic.md) · **Następny moduł:** [Moduł 3: Ekosystem modeli, silniki inferencji i optymalizacja szybkości](../03-ekosystem-i-optymalizacja/README.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
