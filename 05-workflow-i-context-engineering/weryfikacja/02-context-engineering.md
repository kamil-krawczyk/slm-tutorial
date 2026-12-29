# Dziennik weryfikacji: Moduł 05, Lekcja 02 — Context Engineering (budżet tokenów, streszczanie, SQLite)

- **Data weryfikacji:** 2026-12-28
- **Plik lekcji:** `05-workflow-i-context-engineering/02-context-engineering.md`
- **Kod lekcji:** `05-workflow-i-context-engineering/code/02-context-engineering/`
- **Środowisko:** Apple M4 Pro (48 GiB RAM, macOS 27.3.1), `nix-shell` (`go 1.27.4`, `llama-cpp 1.1.1`, `sqlite 3.54.0`), model `Qwen/Qwen3-4B-GGUF:Q4_K_M`

## 1. Testy jednostkowe i test mutacyjny

- `go test -v ./...`: `PASS` (`0.260s` — `TestMagazynFaktowSQLite`, `TestZarzadcaKontekstuBudzet`).
- Test mutacyjny: zmiana `okno = okno[1:]` na `break` w `ZbudujPrompt` spowodowała porażkę `TestZarzadcaKontekstuBudzet` — mutacja zabita.

## 2. Uruchomienie na żywo (`Qwen3-4B-Q4_K_M`, 6 tur, budżet `450` tok, okno `4` wiadomości, SQLite)

- Zapis do SQLite w turze 1: `map[imie:Marek jezyk_programowania:Go miasto:Kraków profil_sprzetowy:laptop]`.
- Długość promptu wejściowego (`usage.prompt_tokens`): Tura 1: `144` → Tura 2: `220` → Tura 3: `311` → Tura 4: `356` → Tura 5: `361` → Tura 6: `389` tokenów (stabilnie poniżej limitu `450`, liczba wiadomości ograniczona do `6`).
- W turze 6 model poprawnie odtworzył z SQLite `Marek` i `Go` po wypchnięciu tury 1 z okna przesuwnego, oraz uczciwie wskazał brak liczby RAM (zgodnie z zapisanym kluczem `profil_sprzetowy: laptop` — opisano jako lekcję projektowania schematu ekstraktora faktów).
