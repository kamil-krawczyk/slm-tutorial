# Dziennik weryfikacji: Moduł 12, Lekcja 02 — Kalkulator TCO/ROI, dystrybucja i Moat

- **Data weryfikacji:** 2026-12-28
- **Plik lekcji:** `12-komercjalizacja-tco-licencje/02-ekonomia-tco-roi-dystrybucja-moat.md`
- **Kod lekcji:** `12-komercjalizacja-tco-licencje/code/01-kalkulator-tco-roi/`
- **Środowisko:** Apple M4 Pro (48 GiB RAM, macOS 27.3.1), `nix-shell` (`go 1.27.4`)

## 1. Testy jednostkowe, mutacyjny i uruchomienie na żywo

- `go test -v ./...`: `PASS` (`0.209s` — `TestPoliczTCO`).
- Test mutacyjny: zmiana `zwrot = p.KosztSprzetuPLN / oszczednoscOpex` na `zwrot = 0` spowodowała porażkę `TestPoliczTCO` — mutacja zabita.
- Wyniki `go run .`:
  - Scenariusz 1 (`50 tys.` zap./mies.): Chmura `1 220 zł/m` vs Lokal `759 zł/m` | Zwrot `17,7 mies` | Zysk 3 lata `+16 605 zł`.
  - Scenariusz 2 (`300 tys.` zap./mies.): Chmura `10 800 zł/m` vs Lokal `1 196 zł/m` | Zwrot `2,3 mies` | Zysk 3 lata `+345 755 zł`.
  - Scenariusz 3 (`1,5 mln` zap./mies.): Chmura `39 000 zł/m` vs Lokal `2 866 zł/m` | Zwrot `1,3 mies` | Zysk 3 lata `+1 300 825 zł`.
