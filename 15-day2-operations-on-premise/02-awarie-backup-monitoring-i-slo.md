---
id: slm-17-02
title: Awarie zasobowe, backup i odtwarzanie indeksu, runbook oraz SLO
difficulty: Zaawansowany
section: Faza B2B — Bezpieczeństwo i utrzymanie on-premise
prerequisites:
  - 01-load-test-kolejki-i-degradacja.md
---

# 2. Awarie zasobowe, backup i odtwarzanie indeksu, runbook oraz SLO

## Informacje o module

- **Poziom trudności:** Zaawansowany.
- **Wymagania wstępne:** [Lekcja 1: Pomiar pod obciążeniem, kolejki i degradacja](01-load-test-kolejki-i-degradacja.md). Nie musisz mieć doświadczenia SRE — pokazujemy konkretny kod kopii zapasowych z SHA-256, migracji schematu i policzonego budżetu błędów.
- **Cele nauki:** Po tej lekcji potrafisz:
  1. Odróżnić **rezerwację pamięci z góry** w `llama-server` od wycieku pamięci oraz **thermal throttling** od wysycenia kolejki.
  2. Zbudować atomowy **backup i odtwarzanie** lokalnego indeksu z weryfikacją SHA-256 oraz automatyczną migracją schematu (`v1 → v2`).
  3. Zdefiniować mierzalne **SLO**, policzyć **budżet błędów** i zastosować prosty **runbook** awaryjny on-premise.

---

Wdrożenie serwera SLM to dopiero „Day 1”. Prawdziwe koszty i ryzyka zaczynają się w „Day 2”: po trzech tygodniach ciągłej pracy bez nadzoru dysk zapełnia się logami, temperatura sprzętu w zamkniętej szafie serwerowej obniża taktowanie GPU, plik indeksu wymaga migracji schematu, a klient pyta o gwarancję dostępności (SLA). W tej lekcji zamykamy pakiet utrzymaniowy on-premise (`code/02-backup-migracje-slo/`).

## 1. Awarie zasobowe: pamięć (rezerwacja vs wyciek), *thermal throttling* i restart sidecara

Dwa najczęstsze fałszywe alarmy operacyjne na sprzęcie lokalnym dotyczą RAM-u i spadku szybkości:
1. **Rezerwacja pamięci z góry vs wyciek:** podczas naszego testu obciążeniowego z Lekcji 1 (`86` zapytań, `1/10/25/50` użytkowników, `Qwen3-4B-Q4_K_M`, `-np 4 -c 4096`) zmierzyliśmy `ps -o rss=` procesu `llama-server`:
   - przed obciążeniem: **`3 183 328 KiB` (~3,04 GiB)**,
   - po 86 zapytaniach: **`3 210 400 KiB` (~3,06 GiB)** (różnica zaledwie `+26 MiB`, czyli `+0,8%`).
   Oznacza to, że `llama-server` alokuje wagi i wszystkie 4 sloty KV Cache **z góry przy starcie**. Wyciek pamięci rozpoznasz nie po wysokim starcie (`3 GiB`), lecz po monotonicznym wzroście RSS co godzinę przy stałym ruchu (zwykle w warstwie aplikacji, np. nieograniczony cache w pamięci).
2. ***Thermal throttling* vs wysycenie kolejki:** gdy spada `tok/s` pojedynczego zapytania (`rownolegli=1`) między 1. a 30. minutą pracy, przy stałej liczbie slotów, winowajcą jest przegrzanie (na macOS sprawdzisz je przez `pmset -g therm` lub spadek mocy/taktowania). Gdy `tok/s` pojedynczego zapytania pozostaje wysokie, a rośnie wyłącznie `TTFT p95`, winna jest kolejka slotów KV.
3. **Restart sidecara z zachowaniem kolejki:** nadzorca w Go (z [Modułu 9](../09-praktyka-go/01-architektura-go-sidecar-i-multiuser.md)) trzyma otwarte żądania HTTP w buforze bramy `BramaObciazenia` z timeoutem `context.Context`. Gdy proces `llama-server` padnie (np. OOM na uszkodzonym wejściu), nadzorca uruchamia go ponownie w 1–3 sekundy, a oczekujące żądania trafiają do świeżego procesu bez utraty danych.

## 2. Atomowy backup, odtwarzanie z SHA-256 i migracje schematu

Nigdy nie kopiuj pliku indeksu wprost na miejsce starej kopii (`os.WriteFile("backup.json", ...)`): jeśli w połowie zapisu zabraknie prądu, zniszczysz jedyną kopię zapasową. Nasza funkcja `WykonajBackupAtomowy` zapisuje dane do pliku `.tmp`, liczy skrót `SHA-256` i dopiero wtedy wykonuje atomowy `os.Rename`. Przy odtwarzaniu `OdtworzZBackupu` najpierw weryfikuje SHA-256 (wykrywając nawet 1 zmieniony bajt w poprawnym JSON-ie!), a następnie automatycznie przeprowadza migrację schematu (np. `v1 → v2` uzupełniającą kolumnę `Tenanty`).

## 3. SLO, policzony budżet błędów i krótki runbook

Zamiast obiecywać klientowi nierealne „100% dostępności”, definiujesz mierzalne **SLO** (*Service Level Objective*), np. dla serwera on-premise:
- **Dostępność:** `99,5%` w oknie `30 dni`,
- **Opóźnienie:** `TTFT p95 ≤ 1500 ms` dla zapytań do 2000 tokenów.

Policzmy **budżet błędów** (*Error Budget*) na przykładzie: 30 dni to `30 × 24 × 60 = 43 200 minut`. Przy SLO `99,5%` dopuszczalny czas naruszeń wynosi `43 200 × 0,005 = 216 minut` miesięcznie. Jeśli do połowy miesiąca zużyłeś `45 minut`, pozostaje `79,2%` budżetu (stan bezpieczny). Jeśli zużyjesz `190 minut` (pozostaje `< 20%`), nasz kalkulator `PoliczBudzetBledow` podnosi `AlarmKrytyczny = true` — wtedy wstrzymujesz ryzykowne wdrożenia nowych modeli i skupiasz się na stabilności.

**Runbook on-premise („co robić, gdy…”):**
- **Rośnie `slm_requests_rejected_429_total`:** sprawdź `TTFT p95` i liczbę aktywnych użytkowników; jeśli ruch jest legalny, zwiększ `-np` (o ile mieści się w RAM) lub przełącz profil degradacji na krótszy kontekst.
- **Spada `tok/s` przy 1 użytkowniku:** sprawdź `pmset -g therm` / chłodzenie serwera; zweryfikuj, czy inny proces nie zajmuje GPU/RAM (swapping).
- **Błąd SHA-256 przy odtwarzaniu indeksu:** odrzuć uszkodzoną kopię, sięgnij po poprzedni snapshot lub uruchom pełną reindeksację przyrostową z katalogu źródłowego.

## 4. Kompletny kod i weryfikacja

<details>
<summary>Pełny kod: <code>02-backup-migracje-slo/go.mod</code>, <code>main.go</code> i <code>main_test.go</code></summary>

```go
// plik: 02-backup-migracje-slo/go.mod
module backup_migracje_slo

go 1.24
```

```go
// plik: 02-backup-migracje-slo/main.go
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// IndeksZapisany reprezentuje migawke lokalnego indeksu z wersjonowanym schematem.
type IndeksZapisany struct {
	WersjaSchematu int               `json:"wersja_schematu"`
	UtworzonoUTC   string            `json:"utworzono_utc"`
	Dokumenty      map[string]string `json:"dokumenty"`
	Tenanty        map[string]string `json:"tenanty,omitempty"` // dodane w migracji v1 -> v2
}

// KopiaZapasowa laczy migawke indeksu z jej kryptograficznym skrotem SHA-256.
type KopiaZapasowa struct {
	PlikDanych string `json:"plik_danych"`
	SHA256     string `json:"sha256"`
}

// WykonajBackupAtomowy zapisuje indeks do pliku tymczasowego, liczy SHA-256 i atomowo podmienia plik kopii.
func WykonajBackupAtomowy(katalogBackupu string, idx IndeksZapisany) (KopiaZapasowa, error) {
	if err := os.MkdirAll(katalogBackupu, 0o755); err != nil {
		return KopiaZapasowa{}, err
	}
	surowe, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return KopiaZapasowa{}, err
	}
	suma := sha256.Sum256(surowe)
	hashHex := hex.EncodeToString(suma[:])

	cel := filepath.Join(katalogBackupu, "indeks-backup.json")
	tymczasowy := cel + ".tmp"
	if err := os.WriteFile(tymczasowy, surowe, 0o600); err != nil {
		return KopiaZapasowa{}, err
	}
	if err := os.Rename(tymczasowy, cel); err != nil {
		return KopiaZapasowa{}, err
	}
	return KopiaZapasowa{PlikDanych: cel, SHA256: hashHex}, nil
}

// OdtworzZBackupu weryfikuje SHA-256 kopii i odtwarza indeks (wykonujac migracje v1 -> v2 jesli trzeba).
func OdtworzZBackupu(kopia KopiaZapasowa) (IndeksZapisany, error) {
	surowe, err := os.ReadFile(kopia.PlikDanych)
	if err != nil {
		return IndeksZapisany{}, err
	}
	suma := sha256.Sum256(surowe)
	if hex.EncodeToString(suma[:]) != kopia.SHA256 {
		return IndeksZapisany{}, errors.New("uszkodzona kopia zapasowa: niezgodny SHA-256")
	}
	var idx IndeksZapisany
	if err := json.Unmarshal(surowe, &idx); err != nil {
		return IndeksZapisany{}, err
	}
	// Migracja schematu v1 -> v2: uzupelnienie domyslnego najemcy dla starszych kopii.
	if idx.WersjaSchematu == 1 {
		idx.Tenanty = make(map[string]string, len(idx.Dokumenty))
		for id := range idx.Dokumenty {
			idx.Tenanty[id] = "domyslny"
		}
		idx.WersjaSchematu = 2
	}
	return idx, nil
}

// BudzetBledow opisuje miesieczny budzet niedostepnosci lub naruszen SLO.
type BudzetBledow struct {
	CelSLOProcent         float64
	OknoDni               int
	DozwoloneMinutyAwarii float64
	ZuzyteMinuty          float64
	PozostalyProcent      float64
	AlarmKrytyczny        bool
}

// PoliczBudzetBledow oblicza dozwolony czas naruszen SLO i sprawdza prog alarmowy (spalenie > 80%).
func PoliczBudzetBledow(celSLOProcent float64, oknoDni int, zuzyteMinuty float64) BudzetBledow {
	laczneMinuty := float64(oknoDni * 24 * 60)
	dozwolone := laczneMinuty * (1.0 - celSLOProcent/100.0)
	pozostaly := 0.0
	if dozwolone > 0 {
		pozostaly = ((dozwolone - zuzyteMinuty) / dozwolone) * 100.0
		if pozostaly < 0 {
			pozostaly = 0
		}
	}
	return BudzetBledow{
		CelSLOProcent:         celSLOProcent,
		OknoDni:               oknoDni,
		DozwoloneMinutyAwarii: dozwolone,
		ZuzyteMinuty:          zuzyteMinuty,
		PozostalyProcent:      pozostaly,
		AlarmKrytyczny:        pozostaly < 20.0,
	}
}

func main() {
	b := PoliczBudzetBledow(99.5, 30, 45.0)
	fmt.Printf("SLO %.1f%% (%d dni): budzet=%.1f min, zuzyto=%.1f min, pozostalo=%.1f%%, alarm=%v\n",
		b.CelSLOProcent, b.OknoDni, b.DozwoloneMinutyAwarii, b.ZuzyteMinuty, b.PozostalyProcent, b.AlarmKrytyczny)

	tmp, _ := os.MkdirTemp("", "backup-demo-*")
	defer os.RemoveAll(tmp)
	kopia, err := WykonajBackupAtomowy(tmp, IndeksZapisany{
		WersjaSchematu: 1,
		UtworzonoUTC:   time.Now().UTC().Format(time.RFC3339),
		Dokumenty:      map[string]string{"DOC-1": "Regulamin 2026"},
	})
	if err != nil {
		os.Exit(1)
	}
	odtworzony, err := OdtworzZBackupu(kopia)
	if err != nil {
		os.Exit(1)
	}
	fmt.Printf("Backup i migracja OK: wersja=%d, dokumentow=%d, tenant[DOC-1]=%s\n",
		odtworzony.WersjaSchematu, len(odtworzony.Dokumenty), odtworzony.Tenanty["DOC-1"])
}
```

```go
// plik: 02-backup-migracje-slo/main_test.go
package main

import (
	"math"
	"os"
	"strings"
	"testing"
)

func TestBackupOdtwarzanieIMigracjaV1DoV2(t *testing.T) {
	tmp := t.TempDir()
	oryginal := IndeksZapisany{
		WersjaSchematu: 1,
		UtworzonoUTC:   "2026-12-29T12:00:00Z",
		Dokumenty:      map[string]string{"REG-1": "Urlop 26 dni", "REG-2": "VPN 14 znakow"},
	}

	kopia, err := WykonajBackupAtomowy(tmp, oryginal)
	if err != nil {
		t.Fatalf("WykonajBackupAtomowy: %v", err)
	}

	odtworzony, err := OdtworzZBackupu(kopia)
	if err != nil {
		t.Fatalf("OdtworzZBackupu: %v", err)
	}
	if odtworzony.WersjaSchematu != 2 || len(odtworzony.Dokumenty) != 2 || odtworzony.Tenanty["REG-1"] != "domyslny" {
		t.Fatalf("niepoprawny stan po odtworzeniu i migracji: %+v", odtworzony)
	}

	// Celowa podmiana danych z zachowaniem poprawnego JSON-a (26 -> 96) — wykrywa ja wylacznie SHA-256!
	dane, _ := os.ReadFile(kopia.PlikDanych)
	zmienione := []byte(strings.Replace(string(dane), "26 dni", "96 dni", 1))
	_ = os.WriteFile(kopia.PlikDanych, zmienione, 0o600)
	if _, err := OdtworzZBackupu(kopia); err == nil {
		t.Fatal("uszkodzona kopia zapasowa powinna zostac odrzucona!")
	}
}

func TestPoliczBudzetBledow(t *testing.T) {
	// 99.5% na 30 dni (43200 min) = 216 min budzetu.
	ok := PoliczBudzetBledow(99.5, 30, 50.0)
	if math.Abs(ok.DozwoloneMinutyAwarii-216.0) > 1e-6 || ok.AlarmKrytyczny {
		t.Fatalf("niepoprawny budzet (stan OK): %+v", ok)
	}
	alarm := PoliczBudzetBledow(99.5, 30, 190.0)
	if !alarm.AlarmKrytyczny {
		t.Fatalf("powinien uruchomic sie alarm przy spaleniu > 80%% budzetu: %+v", alarm)
	}
}
```

</details>

## Ćwiczenia

1. **Test mutacyjny weryfikacji SHA-256 kopii:** Wyłącz sprawdzanie skrótu w `OdtworzZBackupu` i uruchom `go test -v ./...`. Dlaczego w naszym teście celowo podmieniamy tekst `"26 dni"` na `"96 dni"` zamiast psuć pierwszy znak `{` pliku JSON?
2. **Kalkulacja SLO 99,9%:** Policz za pomocą `PoliczBudzetBledow`, ile minut awarii miesięcznie (30 dni) dopuszcza SLO `99,9%`, i oceń, czy da się je spełnić na pojedynczym serwerze bez zapasowego węzła, gdy sama aktualizacja systemu operacyjnego z restartem trwa 10 minut.

<details>
<summary>Rozwiązania referencyjne</summary>

1. Gdyby test psuł pierwszy bajt `{`, funkcja `json.Unmarshal` i tak zwróciłaby błąd składni, przez co test przeszedłby nawet po wyłączeniu weryfikacji SHA-256! Podmiana `"26 dni"` → `"96 dni"` zachowuje poprawny JSON, więc wyłącznie weryfikacja SHA-256 wykrywa cichą manipulację danymi.
2. `43 200 × 0,001 = 43,2 minuty` miesięcznie. Jeden 10-minutowy restart zjada niemal 25% całego budżetu; pojedyncza poważniejsza awaria dysku lub zasilania natychmiast łamie SLO `99,9%`, dlatego dla takich wymagań w B2B stosuje się dwa węzły (active-passive).

</details>

## Ściągawka

| Obszar Day-2 | Zasada | Weryfikacja |
|---|---|---|
| Pamięć `llama-server` | Alokacja KV Cache z góry (`~3,04 → 3,06 GiB` po 86 req) | `ps -o rss=` przed i po obciążeniu |
| Kopia zapasowa | Zapis `.tmp` → `os.Rename` + SHA-256 | Test odtworzenia + podmiana wartości w JSON |
| Migracje | Jawne pole `wersja_schematu` (`v1 → v2`) | Test odtworzenia starszej kopii |
| SLO i budżet błędów | `99,5% / 30 dni = 216 min`, alarm przy `< 20%` | `PoliczBudzetBledow` |

## Podsumowanie

1. `llama-server` rezerwuje pamięć slotów KV z góry przy starcie; wycieki pamięci diagnozuj po monotonicznym wzroście RSS w czasie, nie po początkowym rozmiarze.
2. Backup bez automatycznego testu odtwarzania i weryfikacji SHA-256 nie jest kopią zapasową.
3. Jawne SLO i policzony budżet błędów zamieniają dyskusję o niezawodności on-premise z obietnic na twarde liczby.

---

**Poprzednia lekcja:** [1. Pomiar pod obciążeniem (p50/p95/p99), kolejki, degradacja i metryki Prometheus](01-load-test-kolejki-i-degradacja.md) · **Następna lekcja:** [3. Integracja SOC/SIEM (CEF) i alertowanie incydentów AI](03-integracja-soc-siem-cef-i-alerty-ai.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
