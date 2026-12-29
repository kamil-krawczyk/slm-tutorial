---
id: "02"
title: "Ekonomia jednostkowa (TCO/ROI w Go), dystrybucja offline, Moat i nisze komercyjne"
difficulty: "intermediate"
section: "12-komercjalizacja-tco-licencje"
prerequisites:
  - "12-komercjalizacja-tco-licencje/01-prawo-licencje-rodo-ai-act.md"
---

# 2. Ekonomia jednostkowa (TCO/ROI w Go), dystrybucja offline, *Moat* i nisze komercyjne

## Informacje o module

- **Poziom trudności:** intermediate
- **Wymagania wstępne:** [1. Prawo, licencje i RODO / AI Act](01-prawo-licencje-rodo-ai-act.md).
- **Profile sprzętowe:** oba (B2C na sprzęcie klienta NEO 8 GB vs B2B na serwerze on-premise PRO / GPU).
- **Cele nauki:**
  1. Policzyć twardy **TCO (*Total Cost of Ownership*)** i **próg zwrotu (*break-even*)** lokalnego sprzętu względem API chmurowego za pomocą przetestowanego kalkulatora w Go (z uwzględnieniem amortyzacji, prądu i utrzymania).
  2. Dobrać model monetyzacji (jednorazowa licencja B2C, subskrypcja on-premise B2B, wdrożenia) oraz sposób bezpiecznej dystrybucji offline (`Docker`/`systemd`, podpisane `.dmg`/`.msix`, licencjonowanie offline).
  3. Zbudować trwałą przewagę konkurencyjną (**Moat**) w świecie otwartych wag oraz wybrać jedną ze sprawdzonych nisz komercyjnych dla SLM.

---

## Problem: „przecież API w chmurze kosztuje tylko kilka dolarów za milion tokenów — po co kupować sprzęt?”

To najczęstsze pytanie zarządu lub CFO, gdy proponujesz lokalny serwer SLM. Rzeczywiście: przy małej liczbie zapytań (np. 10 000 miesięcznie) chmurowe API kosztuje kilkaset złotych i zakup serwera za 24 000 PLN ekonomicznie nie ma sensu (chyba że wymusza go RODO lub tajemnica firmy!).

Ale w chwili, gdy firma przetwarza **setki tysięcy faktur, maili, logów albo zapytań RAG miesięcznie**, albo gdy sprzedajesz aplikację B2C za jednorazowe 199 PLN tysiącom użytkowników, ekonomia jednostkowa (*unit economics*) odwraca się o 180 stopni. Policzmy to nie „na wyczucie”, lecz konkretnym kodem w Go!

## 1. Kalkulator TCO / ROI w Go: kiedy sprzęt lokalny zwraca się w 6 tygodni?

Nasz kalkulator `01-kalkulator-tco-roi` porównuje trzy realistyczne scenariusze biznesowe przy konserwatywnych, jawnych założeniach:
- Orientacyjne stawki chmurowego API średniej klasy: `12 PLN / 1M` tokenów wejściowych i `40 PLN / 1M` tokenów wyjściowych (odpowiednik ok. `$3 / $10` za 1M tokenów przy `1 USD ≈ 4 PLN`; możesz łatwo podmienić je na dowolny aktualny cennik w strukturze `ParametryScenariusza`!).
- Energia elektryczna w taryfie firmowej: `1,10 PLN / kWh`.
- Pełna amortyzacja sprzętu przez `36` miesięcy + realny miesięczny koszt opieki administracyjnej (`300–1 200 PLN/mies.`).

```go
// plik: 01-kalkulator-tco-roi/main.go
package main

import (
	"fmt"
	"math"
)

// ParametryScenariusza opisują miesięczne obciążenie tokenami oraz koszty API i sprzętu lokalnego.
type ParametryScenariusza struct {
	Nazwa                  string
	ZapytaniaMiesiecznie   int64
	SrTokWejscia           int64
	SrTokWyjscia           int64
	CenaApiWejPLNZa1M      float64 // PLN za 1 mln tokenów wejściowych (chmura)
	CenaApiWyjPLNZa1M      float64 // PLN za 1 mln tokenów wyjściowych (chmura)
	KosztSprzetuPLN        float64 // jednorazowy zakup (np. Mac Studio / serwer GPU)
	AmortyzacjaMiesiecy    int
	PoborMocyWat           float64 // średni pobór podczas pracy
	GodzinyPracyMiesieczne float64
	CenaPraduPLNZakWh      float64
	UtrzymanieMiesPLN      float64 // opieka admina / backup / aktualizacje
}

// WynikTCO podsumowuje miesięczne koszty, próg zwrotu (break-even) i 3-letni ROI.
type WynikTCO struct {
	KosztChmuraMiesPLN  float64
	KosztLokalnyMiesPLN float64 // z amortyzacją + prąd + utrzymanie
	KosztPraduMiesPLN   float64
	MiesiaceZwrotu      float64 // kiedy zakup sprzętu spłaca się względem API (CAPEX / oszczędność OPEX)
	Oszczednosc3LataPLN float64
}

// PoliczTCO oblicza pełne porównanie ekonomiczne API chmurowego kontra lokalnego serwera SLM.
func PoliczTCO(p ParametryScenariusza) WynikTCO {
	mlnWej := float64(p.ZapytaniaMiesiecznie*p.SrTokWejscia) / 1_000_000.0
	mlnWyj := float64(p.ZapytaniaMiesiecznie*p.SrTokWyjscia) / 1_000_000.0
	chmuraMies := mlnWej*p.CenaApiWejPLNZa1M + mlnWyj*p.CenaApiWyjPLNZa1M

	kwhMies := (p.PoborMocyWat / 1000.0) * p.GodzinyPracyMiesieczne
	pradMies := kwhMies * p.CenaPraduPLNZakWh

	amortMies := 0.0
	if p.AmortyzacjaMiesiecy > 0 {
		amortMies = p.KosztSprzetuPLN / float64(p.AmortyzacjaMiesiecy)
	}
	lokalnyMies := amortMies + pradMies + p.UtrzymanieMiesPLN

	oszczednoscOpex := chmuraMies - (pradMies + p.UtrzymanieMiesPLN)
	zwrot := math.Inf(1)
	if oszczednoscOpex > 0 {
		zwrot = p.KosztSprzetuPLN / oszczednoscOpex
	}

	oszcz3Lata := (chmuraMies - lokalnyMies) * 36.0
	return WynikTCO{
		KosztChmuraMiesPLN:  chmuraMies,
		KosztLokalnyMiesPLN: lokalnyMies,
		KosztPraduMiesPLN:   pradMies,
		MiesiaceZwrotu:      zwrot,
		Oszczednosc3LataPLN: oszcz3Lata,
	}
}

func main() {
	// Ceny orientacyjne na podstawie publicznych cenników API (1 USD ≈ 4,00 PLN; model średniej klasy:
	// ok. 12 PLN / 1M tok wej., 40 PLN / 1M tok wyj.) oraz prądu firmowego 1,10 PLN/kWh.
	scenariusze := []ParametryScenariusza{
		{
			Nazwa:                  "1. Małe biuro (50 tys. zapytań/mies. — lekkie wsparcie)",
			ZapytaniaMiesiecznie:   50_000,
			SrTokWejscia:           1_200,
			SrTokWyjscia:           250,
			CenaApiWejPLNZa1M:      12.0,
			CenaApiWyjPLNZa1M:      40.0,
			KosztSprzetuPLN:        16_000, // np. Mac Studio / MacBook Pro 48-64 GB
			AmortyzacjaMiesiecy:    36,
			PoborMocyWat:           65,
			GodzinyPracyMiesieczne: 200,
			CenaPraduPLNZakWh:      1.10,
			UtrzymanieMiesPLN:      300,
		},
		{
			Nazwa:                  "2. Biuro 30-os. RAG + OCR (300 tys. zapytań/mies.)",
			ZapytaniaMiesiecznie:   300_000,
			SrTokWejscia:           2_000,
			SrTokWyjscia:           300,
			CenaApiWejPLNZa1M:      12.0,
			CenaApiWyjPLNZa1M:      40.0,
			KosztSprzetuPLN:        24_000, // mocny Mac Studio 64-128 GB
			AmortyzacjaMiesiecy:    36,
			PoborMocyWat:           110,
			GodzinyPracyMiesieczne: 240,
			CenaPraduPLNZakWh:      1.10,
			UtrzymanieMiesPLN:      500,
		},
		{
			Nazwa:                  "3. Masowy pipeline faktur/logów (1,5 mln zapytań/mies.)",
			ZapytaniaMiesiecznie:   1_500_000,
			SrTokWejscia:           1_500,
			SrTokWyjscia:           200,
			CenaApiWejPLNZa1M:      12.0,
			CenaApiWyjPLNZa1M:      40.0,
			KosztSprzetuPLN:        48_000, // serwer Linux + GPU 48 GB (vLLM)
			AmortyzacjaMiesiecy:    36,
			PoborMocyWat:           420,
			GodzinyPracyMiesieczne: 720, // praca 24/7
			CenaPraduPLNZakWh:      1.10,
			UtrzymanieMiesPLN:      1_200,
		},
	}

	fmt.Printf("%-56s | %10s | %10s | %8s | %12s\n",
		"Scenariusz", "Chmura/m", "Lokal/m", "Zwrot", "Zysk 3 lata")
	fmt.Println("----------------------------------------------------------------------------------------------------------------")
	for _, s := range scenariusze {
		w := PoliczTCO(s)
		zwrotStr := "nigdy"
		if !math.IsInf(w.MiesiaceZwrotu, 1) {
			zwrotStr = fmt.Sprintf("%.1f mies", w.MiesiaceZwrotu)
		}
		fmt.Printf("%-56s | %8.0f zł | %8.0f zł | %8s | %+10.0f zł\n",
			s.Nazwa, w.KosztChmuraMiesPLN, w.KosztLokalnyMiesPLN, zwrotStr, w.Oszczednosc3LataPLN)
	}
}
```

Uruchomienie (katalog `12-komercjalizacja-tco-licencje/code/01-kalkulator-tco-roi/`):

```console
go test -v ./... && go run .
```

Rzeczywisty wynik obliczeń:

```text
Scenariusz                                               |   Chmura/m |    Lokal/m |    Zwrot |  Zysk 3 lata
----------------------------------------------------------------------------------------------------------------
1. Małe biuro (50 tys. zapytań/mies. — lekkie wsparcie)  |     1220 zł |      759 zł | 17.7 mies |     +16605 zł
2. Biuro 30-os. RAG + OCR (300 tys. zapytań/mies.)       |    10800 zł |     1196 zł |  2.3 mies |    +345755 zł
3. Masowy pipeline faktur/logów (1,5 mln zapytań/mies.)  |    39000 zł |     2866 zł |  1.3 mies |   +1300825 zł
```

Spójrz na te trzy wiersze — doskonale tłumaczą logikę rynku:
- W małym biurze (`50 tys.` zapytań) lokalny serwer zwraca się po ok. **1,5 roku (`17,7` mies.)** — tutaj głównym powodem zakupu jest zwykle **RODO i prywatność**, a nie sama oszczędność.
- W 30-osobowym biurze z RAG i OCR (`300 tys.` zapytań) Mac Studio za `24 000 zł` zwraca się w **`2,3` miesiąca** i oszczędza ponad **`345 000 zł`** w 3 lata!
- W masowym pipeline faktur/logów (`1,5 mln` zapytań) serwer GPU za `48 000 zł` spłaca się w **5 tygodni (`1,3` miesiąca)** i zostawia w firmie **1,3 mln zł**!

## 2. Modele monetyzacji produktów z lokalnym SLM

Brak opłat za każdy wygenerowany token otwiera modele biznesowe, w których aplikacje chmurowe zbankrutowałyby przez „power-userów”:
1. **Jednorazowa licencja (B2C / Prosumer — marża ~90%+):** sprzedajesz aplikację desktopową (np. nasz Flutterowy Notatnik AI, lokalny dyktafon albo lektor TTS z Modułu 19) za jednorazowe `149–399 PLN` (ewentualnie z rocznym pakietem aktualizacji). Ponieważ obliczenia wykonuje laptop użytkownika, twój koszt krańcowy aktywnego użytkownika wynosi **0,00 PLN**!
2. **Subskrypcja on-premise B2B (per stanowisko lub per serwer):** np. `1 500–8 000 PLN/mies.` za licencję oprogramowania działającego na sprzęcie klienta w jego sieci LAN, wraz z aktualizacjami modeli, adapterów LoRA i wsparciem SLA.
3. **Wdrożenie + utrzymanie (usługi JDG / software house):** stała opłata za wdrożenie (np. budowa *Golden Dataset*, integracja z ERP/KSeF, destylacja dedykowanego adaptera LoRA na danych klienta) + miesięczny abonament za ewaluacje regresyjne i aktualizacje.

## 3. Dystrybucja, pakowanie i ochrona przewagi konkurencyjnej (*Moat*)

### Jak pakować aplikacje lokalne dla klienta?
- **B2B On-Premise:** pojedynczy obraz **Docker / Compose** (albo binarka Go + binarka `llama-server` pod kontrolą `systemd`) + osobny wolumen z plikami `.gguf` i ich sumami kontrolnymi SHA-256. Dla klientów *air-gapped* dostarczasz podpisane archiwum `.tar.zst` na nośniku lub przez wewnętrzny rejestr.
- **B2C Desktop:** podpisane i notoryzowane paczki instalacyjne (**`.dmg`** z podpisem Apple Developer ID + notoryzacja na macOS; **`.msix`** / podpisany instalator na Windows). **Nigdy nie pakuj 2,5 GiB wag modelu wewnątrz samego instalatora `.dmg`** — instalator powinien ważyć 30–60 MiB, a wagi pobiera przy pierwszym uruchomieniu przez wznawiany downloader z weryfikacją SHA-256 (Moduł 10)!
- **Licencjonowanie offline (bez ciągłego połączenia z serwerem):** wystawiasz klientowi podpisany kryptograficznie plik licencji (np. JSON podpisany kluczem prywatnym **Ed25519**, weryfikowany wbudowanym kluczem publicznym w aplikacji Go/Flutter) zawierający nazwę firmy, liczbę stanowisk i datę ważności aktualizacji.

### Co stanowi twój *Moat*, skoro wagi modeli są open-source?
To fundamentalne pytanie inwestorów: *„Skoro każdy może pobrać Qwen3-4B z Hugging Face, dlaczego klient ma płacić akurat tobie?”*. Bo same wagi modelu stanowią dziś **najwyżej 15% wartości gotowego produktu**! Twoja realna przewaga konkurencyjna (*Moat*) to pięć rzeczy, których konkurencja nie pobierze z Hugging Face:
1. **Deterministyczny workflow i walidatory domenowe** (Moduły 4–5): setki zidentyfikowanych przypadków brzegowych branży klienta (KSeF, polskie stawki VAT, specyfika umów, obsługa błędów).
2. **Własny *Golden Dataset* i proces ewaluacji** (Moduł 11): twarda gwarancja jakości przy każdej aktualizacji modelu.
3. **Wyspecjalizowane adaptery LoRA** (Moduł 8): wytrenowane na unikalnych, zwalidowanych danych domenowych (własność intelektualna twojej firmy).
4. **Głęboka integracja z systemami klienta (MCP / ERP / CRM / poczta)** i gotowe wdrożenie zgodne z audytem RODO/ISO.
5. **UX (*Invisible AI*) i niezawodność** (Moduł 10): szybkość, prostota i brak technicznego żargonu.

## 4. Sprawdzone nisze komercyjne dla SLM

Najwyższą gotowość klientów do płacenia obserwuje się dziś w trzech konkretnych grupach zastosowań:
1. **Privacy-first / Air-gapped (B2B wysokomarżowe):** kancelarie prawne i podatkowe (analiza umów, anonimizator PII), gabinety lekarskie i kliniki (dyktowanie wywiadów `whisper.cpp` → karta pacjenta), działy HR/finanse, zakłady przemysłowe i infrastruktura krytyczna bez dostępu do sieci zewnętrznej.
2. **Zero kosztów zmiennych (masowe przetwarzanie w tle):** księgowanie tysięcy faktur i paragonów (VLM OCR → JSON), automatyczna klasyfikacja i routing zgłoszeń, moderacja treści, analiza logów systemowych i produkcja zasobów multimedialnych (Moduły 19 i 14).
3. **Aplikacje konsumenckie offline (B2C z wysoką marżą):** prywatne notatniki AI, narzędzia dla pisarzy i dziennikarzy, aplikacje do nauki języków (lokalny STT + TTS bez abonamentu za API), lokalni lektorzy audiobooków oraz inteligentne NPC i generowanie treści w grach offline.

## Ćwiczenia

1. **Test wrażliwości kalkulatora TCO na tańsze API chmurowe.** W `01-kalkulator-tco-roi/main.go` zmień stawki chmurowe na bardzo tani model klasy *mini/flash* (np. `1,20 PLN / 1M` wejście, `4,80 PLN / 1M` wyjście — 10× taniej!). W których z 3 scenariuszy lokalny serwer nadal zwraca się w mniej niż 24 miesiące, a w których wygrywa ekonomicznie chmura?
2. **Dodanie efektu routera hybrydowego (80% NEO / 20% chmura).** Dopisz w `main.go` funkcję `PoliczTCOHybryda`, w której 80% zapytań obsługuje lokalny sprzęt (koszt API = `0`), a tylko 20% trafia do drogiego API chmurowego. Ile miesięcy trwa zwrot dla Scenariusza 2?
3. **Zaprojektowanie podpisanej licencji offline Ed25519.** Opisz w 3 punktach, jakie pola powinien zawierać plik `licencja.json` dla klienta B2B on-premise i dlaczego podpis asymetryczny (`crypto/ed25519` w stdlib Go) jest nieporównywalnie bezpieczniejszy od prostego hasła lub klucza symetrycznego HMAC wbudowanego w binarkę.

<details><summary>Rozwiązania referencyjne</summary>

1. **Wrażliwość na cenę API:** przy 10× tańszym modelu chmurowym (`1,20 / 4,80 PLN`) Scenariusz 1 (`122 zł/mies.`) i Scenariusz 2 (`1 080 zł/mies.`) są tańsze w chmurze niż utrzymanie dedykowanego serwera — **tam wygrywa wyłącznie prywatność (RODO/air-gap) lub wykorzystanie już istniejącego laptopa pracownika (`CAPEX = 0`)!** Natomiast w Scenariuszu 3 (masowy pipeline `1,5 mln` zapytań → `3 900 zł/mies.` w chmurze) nawet przeciwko najtańszemu API własny sprzęt nadal zwraca się w ok. `19` miesięcy.
2. **Efekt hybrydy 80/20:** redukcja kosztów API o 80% dla Scenariusza 2 obniża rachunek chmurowy z `10 800 zł` do `2 160 zł/mies.` (oszczędność `8 640 zł/mies.`), więc Mac Studio za `24 000 zł` spłaca się w ok. `3,0` miesiąca, zachowując dostęp do modelu frontier dla najtrudniejszych 20% zapytań!
3. **Licencja offline Ed25519:** pola: `klient`, `max_stanowisk`, `wazna_do`, `id_produktu` + podpis `signature_base64`. Klucz **prywatny** do generowania licencji nigdy nie opuszcza twojego komputera; w binarce klienta znajduje się wyłącznie **klucz publiczny** (`ed25519.Verify`), więc nawet po zdekompilowaniu programu nikt nie podrobi nowej licencji.

</details>

## Ściągawka

| Aspekt komercjalizacji | Zalecenie praktyczne |
|---|---|
| Próg opłacalności serwera B2B | Zwykle od ~150–300 tys. zapytań/mies. (lub od 1. zapytania przy wymogu RODO/air-gap) |
| Model cenowy B2C offline | Jednorazowa licencja (koszt krańcowy użytkownika = `0 PLN`) |
| Pakowanie wag dla B2C | Mały podpisany instalator `.dmg`/`.msix` + pobieranie `.gguf` z SHA-256 przy 1. starcie |
| Prawdziwy *Moat* | Workflow + walidatory + Golden Dataset + adaptery LoRA + integracje + UX |

## Podsumowanie

1. Nasz kalkulator TCO/ROI w Go pokazał twardo, że dla 30-osobowego biura z RAG/OCR lokalny serwer zwraca się w **`2,3` miesiąca** (ponad `345 tys. zł` oszczędności w 3 lata), a w masowym przetwarzaniu faktur w **`1,3` miesiąca** (`+1,3 mln zł`).
2. W sprzedaży produktów opartych o otwarte wagi twoją przewagą konkurencyjną nie jest sam plik `.gguf`, lecz **niezawodny pipeline, zbiory ewaluacyjne, własne adaptery LoRA, integracje oraz lokalna architektura wspierająca wymagania ochrony danych** (ocenę zgodności prawnej z RODO / AI Act zawsze potwierdza prawnik).
3. Czas na wielki finał serii — dwa pełne, komercyjnie bezpieczne projekty praktyczne: w **Module 13** zbudujesz od zera **Lokalnego Lektora SLM (Qwen3-TTS / MLX + serwer streamingowy w Go + aplikacja Flutter)**, a w **Module 14** **Lokalną Fabrykę Wideo YouTube (Scenopis JSON → TTS `-14 LUFS` → Whisper `.srt` → Manim/SVG → `ffmpeg` 16:9 + Shorts 9:16)**!

<!-- nawigacja -->

---

**Poprzednia lekcja:** [1. Prawo, licencje i RODO / AI Act](01-prawo-licencje-rodo-ai-act.md) · **Następny moduł:** [Moduł 13: Bezpieczeństwo wiedzy firmowej — ACL, audyt, PII i prawo do usunięcia](../13-bezpieczenstwo-wiedzy-firmowej/README.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
