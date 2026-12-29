# Dziennik weryfikacji: Moduł 04, Lekcja 03 — Function Calling / Tool Use i lokalny MCP

- **Data weryfikacji:** 2026-12-28
- **Plik lekcji:** `04-inzynieria-wyjscia-i-bezpieczenstwo/03-tool-use-i-lokalny-mcp.md`
- **Kod lekcji:** `04-inzynieria-wyjscia-i-bezpieczenstwo/code/03-tool-use-i-mcp/`
- **Środowisko:** Apple M4 Pro (48 GiB RAM, macOS 27.3.1), `nix-shell` (`go 1.27.4`, `llama-cpp 1.1.1`), model `Qwen/Qwen3-4B-GGUF:Q4_K_M`

## 1. Testy jednostkowe i test mutacyjny

- `go test -v ./...`: `PASS` (`0.239s` — `TestObsluzZapytanieMCP`, `TestUruchomSerwerMCPStdio`).
- Test mutacyjny: zmiana `brutto := netto * (1.0 + a.VatProcent/100.0)` na `brutto := netto` w `wykonajNarzedzie` spowodowała porażkę `TestObsluzZapytanieMCP` — mutacja zabita.

## 2. Uruchomienie na żywo (`Qwen3-4B-Q4_K_M`, `llama-server` + podproces `-serwer-mcp`)

- **Wersja początkowa (bez `parallel_tool_calls: false`):** model wywołał w Kroku 1 jednocześnie `sprawdz_magazyn({"sku":"SKU-303"})` i `oblicz_brutto({"cena_netto":100,"ilosc":3,"vat_procent":23})`, zmyślając cenę `100` (`369.00 PLN`) — opisano w lekcji jako realną pułapkę SLM.
- **Wersja finalna (`parallel_tool_calls: false` + instrukcja sekwencyjna):**
  - `Połączono z serwerem MCP (stdio). Dostępne narzędzia (2): sprawdz_magazyn, oblicz_brutto`
  - `[Krok 1 -> MCP tools/call] sprawdz_magazyn({"sku": "SKU-303"})` → `{"cena_netto":410,"nazwa":"Stacja dokująca USB-C","sku":"SKU-303","sztuk":7}`
  - `[Krok 2 -> MCP tools/call] oblicz_brutto({"cena_netto":410,"ilosc":3,"vat_procent":23})` → `{"brutto_pln":"1512.90","netto_pln":"1230.00"}`
  - `Odpowiedź końcowa (krok 3): 3 sztuki produktu SKU-303 (Stacja dokująca USB-C) kosztują 1230,00 PLN netto, co odpowiada 1512,90 PLN brutto z 23% VAT.`
