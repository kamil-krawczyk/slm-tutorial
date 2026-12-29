# Dziennik weryfikacji: Moduł 04, Lekcja 02 — Structured Outputs (JSON Schema / GBNF)

- **Data weryfikacji:** 2026-12-28
- **Plik lekcji:** `04-inzynieria-wyjscia-i-bezpieczenstwo/02-structured-outputs-gbnf.md`
- **Kod lekcji:** `04-inzynieria-wyjscia-i-bezpieczenstwo/code/02-structured-outputs/`
- **Środowisko:** Apple M4 Pro (48 GiB RAM, macOS 27.3.1), `nix-shell` (`go 1.27.4`, `llama-cpp 1.1.1`), model `Qwen/Qwen3-4B-GGUF:Q4_K_M`

## 1. Testy jednostkowe i test mutacyjny

- `go test -v ./...`: `PASS` (`0.261s` — `TestWalidujFakture`, `TestWyodrebnijFaktureUciecie`).
- Test mutacyjny: zmiana `if finish == "length" {` na `if false {` (po wzmocnieniu asercji w `TestWyodrebnijFaktureUciecie` o sprawdzanie komunikatu `finish_reason=length`) zakończyła się porażką testu — mutacja zabita.

## 2. Uruchomienie na żywo (`Qwen3-4B-Q4_K_M`, `llama-server`)

- Mail z fakturą IT: `finish_reason=stop`, pełny poprawny JSON (`numer="FV/2026/04/112"`, `data="2026-04-14"`, `nip="5213049812"`, `netto=2000`, `vat=460`, `brutto=2460`), `WALIDACJA BIZNESOWA: OK`. Zaobserwowano i uczciwie opisano błąd semantyczny kategorii (`TRANSPORT` bez opisów kategorii w prompcie).
- Notatka z błędną arytmetyką: `finish_reason=stop`, poprawny JSON (`netto=500`, `vat=115`, `brutto=650`), `WALIDACJA BIZNESOWA: ODRZUCONO (niespójna suma: 500.00 + 115.00 != 650.00)`.
- Przypadek brzegowy (`max_tokens=24`): `finish_reason=length`, błąd `odpowiedź ucięta przez limit max_tokens (finish_reason=length)`, ucięty bufor `{ "brutto_pln": 2460.00, "data`.
