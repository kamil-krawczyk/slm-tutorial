# Moduł 12: Komercjalizacja, Licencje, TCO i Strategia Produktowa

Celem tego modułu jest bezpieczne przejście od działającego prototypu do dochodowego, trudnego do skopiowania produktu: z twardą znajomością licencji modeli, regulacji **RODO / AI Act / HIPAA**, konkretną kalkulacją **TCO / ROI** w Go, architekturą dystrybucji offline oraz świadomym budowaniem przewagi konkurencyjnej (*Moat*).

## Wymagania wstępne i środowisko

- Ukończenie [Modułu 11: Jakość, Evals i Architektura Hybrydowa](../11-ewaluacja-i-architektura-hybrydowa/README.md).
- Środowisko narzędzi deklaruje [shell.nix](shell.nix) (`go 1.27.4`, `jq`).

Wejście do środowiska modułu (z katalogu `12-komercjalizacja-tco-licencje/`):

```console
nix-shell
```

## Spis lekcji

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. Prawo, licencje modeli open-weight oraz RODO / AI Act / HIPAA w sprzedaży B2B](01-prawo-licencje-rodo-ai-act.md) | *(macierz prawno-licencyjna)* | [weryfikacja/01-prawo-licencje-rodo-ai-act.md](weryfikacja/01-prawo-licencje-rodo-ai-act.md) |
| 2 | [2. Ekonomia jednostkowa (TCO/ROI w Go), dystrybucja offline, *Moat* i nisze komercyjne](02-ekonomia-tco-roi-dystrybucja-moat.md) | `code/01-kalkulator-tco-roi/` | [weryfikacja/02-ekonomia-tco-roi-dystrybucja-moat.md](weryfikacja/02-ekonomia-tco-roi-dystrybucja-moat.md) |

## Zakres modułu

| Zagadnienie | Lekcja i sekcja |
|---|---|
| Licencje modeli (Apache 2.0 / MIT vs Llama Community License / Gemma Terms of Use) | [01-prawo-licencje-rodo-ai-act.md — sekcja 1](01-prawo-licencje-rodo-ai-act.md#1-licencje-modeli-open-weight-permisywne-kontra-warunkowe) |
| Zgodność z **RODO / AI Act / HIPAA** jako argument sprzedażowy w B2B | [01-prawo-licencje-rodo-ai-act.md — sekcje 2 i 3](01-prawo-licencje-rodo-ai-act.md#2-rodo-ai-act-i-hipaa--dlaczego-lokalność-sprzedaje-w-b2b) |
| Ekonomia jednostkowa i kalkulacja **TCO / ROI** (API chmurowe vs zakup sprzętu, prąd, amortyzacja) + modele monetyzacji | [02-ekonomia-tco-roi-dystrybucja-moat.md — sekcje 1 i 2](02-ekonomia-tco-roi-dystrybucja-moat.md#1-kalkulator-tco--roi-w-go-kiedy-sprzęt-lokalny-zwraca-się-w-6-tygodni) |
| Dystrybucja, aktualizacje (Docker/systemd, `.dmg`/`.msix`, licencjonowanie offline) i ochrona przewagi (*Moat*) | [02-ekonomia-tco-roi-dystrybucja-moat.md — sekcje 3 i 4](02-ekonomia-tco-roi-dystrybucja-moat.md#3-dystrybucja-pakowanie-i-ochrona-przewagi-konkurencyjnej-moat) |
| Sprawdzone nisze komercyjne dla SLM (Privacy-first, zero kosztów zmiennych, B2C offline) | [02-ekonomia-tco-roi-dystrybucja-moat.md — sekcja 4](02-ekonomia-tco-roi-dystrybucja-moat.md#4-sprawdzone-nisze-komercyjne-dla-slm) |
