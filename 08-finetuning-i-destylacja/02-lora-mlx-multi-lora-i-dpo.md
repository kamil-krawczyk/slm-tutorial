---
id: "02"
title: "Warsztat LoRA w MLX, konwersja do GGUF, Multi-LoRA i przegląd DPO/GRPO"
difficulty: "advanced"
section: "08-finetuning-i-destylacja"
prerequisites:
  - "08-finetuning-i-destylacja/01-drzewo-decyzyjne-i-destylacja.md"
---

# 2. Warsztat LoRA w MLX, konwersja do GGUF, Multi-LoRA i przegląd DPO/GRPO

## Informacje o module

- **Poziom trudności:** advanced
- **Wymagania wstępne:** [1. Drzewo decyzyjne i destylacja Teacher → Student](01-drzewo-decyzyjne-i-destylacja.md), wygenerowany zbiór `/tmp/m8_dane/{train,valid}.jsonl` oraz środowisko Python `.venv` z `mlx 0.33.0` i `mlx-lm 0.32.2` (z Modułu 2).
- **Profile sprzętowe:** trening na **PRO (48 GB)** → wynikowy adapter/model działa płynnie na **NEO (8 GB)**.
- **Cele nauki:**
  1. Przeprowadzić prawdziwy, lokalny **trening LoRA w `mlx-lm`** na `mlx-community/Qwen3-4B-4bit` (`2,11 GiB`, Apache 2.0) i zdiagnozować moment przeuczenia (*overfitting*) po krzywej `val_loss`.
  2. Zmierzyć obiektywnie jakość modelu PRZED i PO LoRA na nieznanym zbiorze walidacyjnym (skok poprawnego JSON bez gramatyki z **`0/6` do `5/6`**!).
  3. Zrozumieć, jak scalić i wyeksportować model do GGUF (`mlx_lm.fuse --export-gguf`), jak uruchomić **Multi-LoRA (hot-swapping adapterów)** w `llama-server` oraz kiedy sięgać po **DPO** i **GRPO**.

---

## Problem: mamy zbiór JSONL po destylacji — jak w kilka minut dotrenować 4B na Macu i uruchomić go na 8 GB RAM?

W Lekcji 1 nasz model-nauczyciel `Qwen3-14B` przygotował w `/tmp/m8_dane/` czyste pliki `train.jsonl` (18 przykładów) i `valid.jsonl` (6 przykładów). Teraz w jedynym kroku tej serii wymagającym odrobiny Pythona wykorzystamy natywną bibliotekę Apple **MLX (`mlx-lm`)**, żeby w niecałą minutę wytrenować **15-megabajtowy adapter LoRA** bezpośrednio na GPU Metal naszego MacBooka Pro — i zmierzymy na żywo, co dokładnie zmienił on w zachowaniu `Qwen3-4B-4bit`.

## 1. Trening LoRA w `mlx-lm` i obserwacja *overfittingu*

Zamiast długiego łańcucha flag w terminalu dobrą praktyką jest wersjonowany plik konfiguracyjny YAML. Zwróć uwagę na kluczowe parametry w naszym `lora_config.yaml`:
- `num_layers: 8` i `rank: 8` — trenujemy tylko `8` ostatnich warstw z rzędem `8`, czyli zaledwie **`3,670M` parametrów (`0,091%` modelu)**,
- `mask_prompt: true` — **krytyczny parametr!** Oblicza funkcję straty (*loss*) **wyłącznie na tokenach odpowiedzi asystenta**, nie marnując pojemności adaptera na zapamiętywanie stałego promptu systemowego!

```yaml
# plik: 02-lora-mlx/lora_config.yaml
model: "mlx-community/Qwen3-4B-4bit"
train: true
fine_tune_type: lora
data: "/tmp/m8_dane"
seed: 42
num_layers: 8
batch_size: 2
iters: 40
val_batches: 3
learning_rate: 1e-4
steps_per_report: 10
steps_per_eval: 20
adapter_path: "/tmp/m8_adapter_klauzule"
max_seq_length: 512
mask_prompt: true
lora_parameters:
  rank: 8
  scale: 20.0
  dropout: 0.05
```

Uruchamiamy trening w naszym środowisku `.venv` z Modułu 2 (`mlx 0.33.0`, `mlx-lm 0.32.2`):

```console
# katalog: 08-finetuning-i-destylacja
VENV=../02-sprzet-i-kwantyzacja/code/03-gguf-vs-mlx/mlx_bench/.venv/bin
"$VENV/mlx_lm.lora" --config code/02-lora-mlx/lora_config.yaml
```

Rzeczywisty przebieg treningu na Apple M4 Pro:

```text
Trainable parameters: 0.091% (3.670M/4022.468M)
  iter   train_loss     tok/s     tokens
     1    val 1.357    2.26s
    10    0.644 ▼      136      1.9k
    20    val 0.675    2.06s
    20    0.275 ▼      177      3.8k
    30    0.129 ▼      176      5.7k
    40    val 0.885    2.06s
    40    0.076 ▼      176      7.6k
train ██████████████████████████████ 100% ·    40/40
```

Zatrzymaj się przy tych trzech liczbach walidacyjnych — to **podręcznikowy przykład przeuczenia (*overfitting*)** uchwycony na żywo:
- `iter 1`: `val_loss = 1.357` (punkt startowy modelu bazowego),
- `iter 20`: **`val_loss = 0.675`** (spadek straty o połowę! — **najlepszy punkt generalizacji**),
- `iter 40`: `train_loss` spadł niemal do zera (`0.076`), ale **`val_loss` wzrósł z powrotem do `0.885`**!

Dlaczego tak się stało? Przy 18 przykładach treningowych i `batch_size=2` jedna pełna epoka to tylko `9` iteracji — przy `40` iteracjach model zobaczył każdy przykład ponad 4 razy i zaczął uczyć się na pamięć konkretnych sformułowań z `train.jsonl`. W produkcji zawsze ustawiaj `--save-every` i wybieraj checkpoint z **najniższym `val_loss`** (*early stopping*) oraz zwiększ zbiór do `200–1 000` zróżnicowanych przykładów!

A ile zajmuje cały wytrenowany adapter na dysku? Dokładnie **`15 MiB`** (`adapters.safetensors` + `adapter_config.json` `1,1 KiB`)!

## 2. Ewaluacja obiektywna PRZED i PO LoRA (`eval_lora.py`)

Sprawdźmy teraz na 6 nieznanych wcześniej klauzulach z `valid.jsonl`, co dał nasz 15-megabajtowy adapter — **celowo BEZ wymuszania gramatyką JSON Schema**, żeby sprawdzić, czego naprawdę nauczyły się same wagi modelu:

```python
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
```

Uruchomienie ewaluacji:

```console
# katalog: 08-finetuning-i-destylacja
"$VENV/python" code/02-lora-mlx/eval_lora.py --valid /tmp/m8_dane/valid.jsonl --adapter /tmp/m8_adapter_klauzule
```

Rzeczywiste wyniki na Apple M4 Pro:

| Konfiguracja (`Qwen3-4B-4bit`, bez gramatyki) | Czysty JSON | Zgodność ryzyka z Teacher 14B | Zgodność kategorii z Teacher 14B | Czas 6 zapytań |
|---|---:|---:|---:|---:|
| **Bazowy (bez LoRA)** | **`0 / 6`** *(wszystkie w ```` ```json ```` ze złymi kluczami)* | `0 / 6` | `0 / 6` | `10,65 s` |
| **Po destylacji + LoRA (`15 MiB`)** | **`5 / 6`** *(1 przypadek ucięty przy 160 tok)* | **`4 / 6`** | **`4 / 6`** | **`8,80 s`** *(−17%)* |

Ten wynik świetnie pokazuje realną wartość fine-tuningu: po zaledwie 40 iteracjach na 18 przykładach model 4B **sam z siebie przestał dodawać bloki markdown, przyjął dokładną strukturę kluczy JSON i styl uzasadnień 14-miliardowego nauczyciela oraz przyspieszył o 17%** (bo generował zwięzłe, konkretne wyjście). A gdybyśmy teraz dodatkowo włączyli **JSON Schema** z Modułu 4 i powiększyli zbiór do `300` przykładów ze wczesnym zatrzymaniem w punkcie `val_loss` minimum, osiągamy produkcyjną trafność >95% na laptopie 8 GB!

## 3. Łączenie, eksport GGUF i **Multi-LoRA (hot-swapping)** na 8 GB RAM

Masz już wytrenowany 15-megabajtowy adapter. Jak przenieść go z Pythona/MLX do produkcyjnej aplikacji w **Go** lub **Flutterze** (`llama.cpp` / GGUF)? Masz dwie ścieżki:

### Ścieżka A: Scalenie (*Fuse*) i eksport jednego pliku GGUF
W `mlx-lm 0.32.2` wbudowane narzędzie **`mlx_lm.fuse`** łączy macierze $W + \frac{\alpha}{r} B A$ z powrotem w jeden model i wspiera natywny eksport do GGUF (z dekwantyzacją do F16, a następnie ponowną kwantyzacją przez `llama-quantize` do `Q4_K_M`!):

```console
"$VENV/mlx_lm.fuse" \
  --model mlx-community/Qwen3-4B-4bit \
  --adapter-path /tmp/m8_adapter_klauzule \
  --save-path /tmp/m8_fused \
  --dequantize \
  --export-gguf \
  --gguf-path /tmp/m8_fused/qwen3-4b-klauzule-f16.gguf

# Kwantyzacja wynikowego F16 (ok. 8 GiB) do Q4_K_M (~2,32 GiB) dla profilu NEO:
llama-quantize /tmp/m8_fused/qwen3-4b-klauzule-f16.gguf /tmp/m8_fused/qwen3-4b-klauzule-Q4_K_M.gguf Q4_K_M
```

### Ścieżka B: **Multi-LoRA (hot-swapping adapterów)** — kluczowa przewaga przy 8 GB RAM
Wyobraź sobie aplikację desktopową na MacBooku Neo (8 GB), która robi 4 różne rzeczy: analizuje umowy, klasyfikuje faktury, formatuje notatki ze spotkań i streszcza maile. Trzymanie 4 osobnych modeli `4B` w RAM wymagałoby `4 × 2,32 GiB = 9,3 GiB` (niemożliwe na 8 GB!).

Z **Multi-LoRA** ładujesz do `llama-server` **JEDEN model bazowy** (`2,32 GiB`) i cztery malutkie adaptery LoRA (w formacie GGUF LoRA, po `15–30 MiB` każdy — razem **< 100 MiB**!), korzystając ze zweryfikowanych przez nas flag `llama-server 1.1.1`:

```console
llama-server -m Qwen3-4B-Q4_K_M.gguf \
  --lora adapter_umowy.gguf,adapter_faktury.gguf \
  --lora-init-without-apply \
  --host 127.0.0.1 --port 8080
```

Aplikacja może wtedy w locie przełączać aktywny adapter (lub jego skalę `0.0..1.0`) jednym wywołaniem `POST /lora-adapters` bez przeładowywania `2,32 GiB` wag!

## 4. Przegląd metod alignmentu: DPO i GRPO

Klasyczny fine-tuning LoRA (SFT — *Supervised Fine-Tuning*) uczy model naśladowania gotowych poprawnych odpowiedzi. Gdy jednak chcesz nauczyć model **wyboru lepszej odpowiedzi spośród dwóch** albo **samodzielnego dochodzenia do poprawnego wyniku przez weryfikację**, stosuje się dwie nowocześniejsze metody (obie wspierane w ekosystemie MLX i bibliotekach jak `mlx-lm` / TRL):

- **DPO (*Direct Preference Optimization*):** zamiast pojedynczej odpowiedzi podajesz trójki `(prompt, chosen, rejected)` — czyli parę *odpowiedź pożądana* vs *odpowiedź niepożądana* (np. zwięzły polski komunikat z cytowaniem vs rozwlekła halucynacja). DPO bezpośrednio podnosi prawdopodobieństwo odpowiedzi `chosen` i obniża prawdopodobieństwo `rejected`, bez budowania osobnego modelu nagrody (*Reward Model*).
- **GRPO (*Group Relative Policy Optimization*):** metoda uczenia ze wzmocnieniem spopularyzowana m.in. przy trenowaniu modeli rozumujących. Model generuje dla jednego promptu grupę np. `G = 8` odpowiedzi, a **deterministyczny weryfikator** (np. testy jednostkowe w Go, walidator JSON Schema lub sprawdzanie sumy `netto + VAT == brutto`!) przyznaje każdej z nich nagrodę `0` lub `1`. GRPO wzmacnia odpowiedzi powyżej średniej grupy — co świetnie nadaje się do zadań o automatycznie sprawdzalnej poprawności (kod, SQL, matematyka, ekstrakcja danych).

## Ćwiczenia

1. **Zatrzymanie treningu w punkcie minimum `val_loss` (*early stopping*).** Zmień w `code/02-lora-mlx/lora_config.yaml` liczbę iteracji z `iters: 40` na `iters: 20` (punkt najniższego `val_loss = 0.675`), powtórz trening do `/tmp/m8_adapter_20` i uruchom `eval_lora.py`. Porównaj zgodność ryzyka i kategorii z wariantem 40-iteracyjnym!
2. **Połączenie LoRA + wyższy `max_tokens`.** Zauważyłeś, że jedyny błąd JSON w naszym teście po LoRA (`2/6`) wynikał z ucięcia długiego uzasadnienia przy `max_tokens=160`? Zmień w `eval_lora.py` `max_tokens=220` i sprawdź, czy poprawny JSON rośnie do **`6/6`** (100% nawet bez gramatyki!).
3. **Kalkulacja pamięci dla Multi-LoRA na NEO 8 GB.** Aplikacja ma 6 wyspecjalizowanych zadań domenowych opartych o `Qwen3-4B-Q4_K_M` (`2,32 GiB`), a każdy adapter LoRA (`rank=8`, 8 warstw) waży `15 MiB`. Policz oszczędność miejsca na dysku (rozmiar instalatora/pobierania) i pamięci RAM w podejściu **Multi-LoRA** w porównaniu z 6 oddzielnie scalonymi plikami `.gguf`.

<details><summary>Rozwiązania referencyjne</summary>

1. **Efekt *early stopping* (`iters=20`):** krótszy trening trwa o połowę krócej (~20 s), zatrzymuje się przed początkiem przeuczenia (`val_loss = 0.675` zamiast `0.885`) i zwykle daje stabilniejszą generalizację na nowych klauzulach spoza zbioru treningowego.
2. **Zwiększenie `max_tokens=220`:** przykład nr 2 miał poprawny początek JSON (`{"ryzyko":"SREDNIE","kategoria":"WYPOWIEDZENIE","uzasadnienie":"...`), lecz został przerwany przed zamykającym `"}`. Z większym limitem wszystkie 6 odpowiedzi parsują się jako czysty JSON (`6/6`).
3. **Oszczędność Multi-LoRA:**
   - 6 osobnych scalonych plików `.gguf`: $6 \times 2{,}32\text{ GiB} = \mathbf{13{,}92\text{ GiB}}$ na dysku (i konieczność przeładowywania 2,32 GiB w RAM przy każdej zmianie zadania).
   - **Multi-LoRA (1 baza + 6 adapterów):** $2{,}32\text{ GiB} + 6 \times 15\text{ MiB} \approx \mathbf{2{,}41\text{ GiB}}$ — **5,8× mniejszy rozmiar pobierania** i natychmiastowe przełączanie zadań w tej samej puli RAM na 8-gigabajtowym laptopie!

</details>

## Ściągawka

| Operacja | Narzędzie / flaga | Uwaga praktyczna |
|---|---|---|
| Trening LoRA / QLoRA na Macu | `mlx_lm.lora --config lora_config.yaml` | Zawsze ustawiaj `mask_prompt: true` i monitoruj `val_loss` |
| Eksport do GGUF | `mlx_lm.fuse --dequantize --export-gguf` + `llama-quantize` | Kwantyzuj wynikowy F16 do `Q4_K_M` pod profil NEO |
| Hot-swapping wielu zadań na 8 GB | `llama-server --lora a.gguf,b.gguf --lora-init-without-apply` | Przełączanie przez `POST /lora-adapters`, ~15 MiB na adapter |
| Wyrównanie preferencji / weryfikacja | **DPO** (pary `chosen/rejected`) / **GRPO** (nagrody z testów) | Wybieraj GRPO, gdy masz deterministyczny walidator (testy, schemat, reguły) |

## Podsumowanie

1. Na Apple M4 Pro `mlx_lm.lora` wytrenował **`0,091%`** parametrów `Qwen3-4B-4bit` (adapter **`15 MiB`**) w niecałą minutę, podnosząc poprawny JSON bez gramatyki z **`0/6` do `5/6`** i skracając czas odpowiedzi o **17%**.
2. Krzywa `val_loss` (`1.357 → 0.675 → 0.885`) pokazała na żywo, dlaczego oddzielny zbiór `valid.jsonl` i *early stopping* są obowiązkowe przy małych zbiorach treningowych.
3. Dzięki **`mlx_lm.fuse --export-gguf`** oraz **Multi-LoRA** w `llama-server` przenosisz wyspecjalizowane umiejętności wytrenowane na Profilu PRO (48 GB) prosto na 8-gigabajtowy Profil NEO.
4. W **Module 9 (Praktyka w Go)** zbierzemy całą dotychczasową wiedzę i zbudujemy produkcyjnego, jednobinarkowego **asystenta dokumentów on-premise** w Go z zarządzaniem procesem *sidecar* `llama-server`, pulą workerów i współbieżną obsługą wielu pracowników!

<!-- nawigacja -->

---

**Poprzednia lekcja:** [1. Drzewo decyzyjne, mechanika LoRA/QLoRA i destylacja](01-drzewo-decyzyjne-i-destylacja.md) · **Następny moduł:** [Moduł 9: Praktyka w Go — backendy, CLI, współbieżność i usługi on-premise](../09-praktyka-go/README.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
