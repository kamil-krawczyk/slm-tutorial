# Log weryfikacji — Moduł 11, Lekcja 1 (`01-evals-sedzia-i-routing.md`)

- **Data weryfikacji:** 2026-12-28
- **Środowisko:** Apple M4 Pro, 48 GiB RAM, macOS 27.3.1 (`darwin/arm64`), `go 1.27.4`, `llama-cpp 1.1.1` (build 12977)
- **Modele (100% Apache 2.0):**
  - Kandydat NEO (`:8080`): `Qwen/Qwen3-4B-GGUF:Q4_K_M` (SHA `bc640142`)
  - Router PRO + Sędzia (`:8085`): `Qwen/Qwen3-32B-GGUF:Q4_K_M` (SHA `938a7432`)
- **Zastrzeżenie sprzętowe:** Test przeprowadzono na maszynie klasy PRO (48 GiB) uruchamiającej jednocześnie instancję modelu klasy NEO (`4B`) oraz instancję klasy PRO (`32B`). Nie weryfikowano fizycznie osobnego komputera 8 GB RAM w tej sesji.

## 1. Testy jednostkowe i test mutacyjny

- `go test -v ./...` w `11-ewaluacja-i-architektura-hybrydowa/code/01-evals-i-routing`:
  - `TestGoldenDataset50` — PASS (dokładnie 50 przypadków, >= 10 w każdej z 4 klas).
  - `TestRouterHybrydowyIObserwowalnosc` — PASS (`0.96 >= 0.90` zostaje na NEO, `0.72 < 0.90` eskaluje, niepoprawna etykieta eskaluje, `SkrotPrywatny` deterministyczny 12 znaków).
  - Czas: `0.295s`.
- **Test mutacyjny:** odwrócenie warunku `pewnosc < progPewnosci` na `pewnosc > progPewnosci` w `CzyEskalowacDoPro` zostało natychmiast złapane przez `TestRouterHybrydowyIObserwowalnosc` (FAIL), po czym mutację cofnięto i potwierdzono PASS.

## 2. Wykryty i naprawiony problem podczas testu na żywo

- Przy pierwszym uruchomieniu na żywo `ocenSedzia32B` miał `max_tokens: 80`, co spowodowało ucięcie polskiego uzasadnienia JSON na przypadku `#32` (`unexpected end of JSON input`).
- Zwiększono `max_tokens` sędziego 32B z `80` do `180` i powtórzono cały przebieg 50 przypadków + 6 ocen sędziego 32B: **0 błędów parsowania JSON**, wszystkie 6 rozbieżności ocenione z pełnymi polskimi uzasadnieniami.

## 3. Rzeczywisty wynik uruchomienia na żywo (`go run . -prog-pewnosci 0.90`)

```text
=== Ewaluacja 50 przypadków (Golden Dataset) | NEO=http://127.0.0.1:8080 | PRO=http://127.0.0.1:8085 | próg=0.90 ===

1. Wyniki na 50 testach:
   Sam NEO (Qwen3-4B):     44/50 (88.0%) | śr. latencja: 123 ms
   Router Hybrydowy (PRO): 46/50 (92.0%) | eskalowano do PRO: 2/50 (4.0%)

2. LLM-as-a-Judge (Qwen3-32B) ocenia wszystkie rozbieżności NEO (6 przypadków):
   [#03] oczek=FAKTURA    NEO=INNE       (pew=1.00) | Sędzia 32B: 1/5
   [#06] oczek=FAKTURA    NEO=INNE       (pew=1.00) | Sędzia 32B: 1/5
   [#08] oczek=FAKTURA    NEO=INNE       (pew=0.99) | Sędzia 32B: 1/5
   [#32] oczek=REKLAMACJA NEO=INNE       (pew=0.86) | Sędzia 32B: 1/5
   [#37] oczek=REKLAMACJA NEO=AWARIA     (pew=0.89) | Sędzia 32B: 1/5
   [#50] oczek=INNE       NEO=REKLAMACJA (pew=1.00) | Sędzia 32B: 1/5
   Średnia ocena sędziego 32B dla rozbieżności: 1.00/5

3. Przykładowy wpis Privacy-first Observability (zero PII):
   {"hash_zapytania":"b4a65066eaed","model":"Qwen3-4B","czas_ms":328,"pewnosc":1,"eskalowano_do_pro":false,"trafienie":true}
```
