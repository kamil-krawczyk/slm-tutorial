---
id: slm-15-03
title: Integracja lokalnego AI z SOC / SIEM (format CEF) i alertowanie incydentów
difficulty: Zaawansowany
section: Faza B2B i Sovereign Air-Gap — Bezpieczeństwo i utrzymanie on-premise
prerequisites:
  - 02-awarie-backup-monitoring-i-slo.md
---

# 3. Integracja lokalnego AI z SOC / SIEM (format CEF) i alertowanie incydentów

## Informacje o module

- **Poziom trudności:** Zaawansowany.
- **Wymagania wstępne:** [Lekcja 1: Load test i Prometheus](01-load-test-kolejki-i-degradacja.md) oraz [Lekcja 2: Awarie, backup i SLO](02-awarie-backup-monitoring-i-slo.md).
- **Cele nauki:** Po tej lekcji potrafisz:
  1. Zaprojektować taksonomię zdarzeń bezpieczeństwa AI dla lokalnego zespołu **SOC / SIEM** (Wazuh, Splunk, QRadar, Elastic on-premise).
  2. Zaimplementować eksporter w formacie **CEF (*Common Event Format*)** odporny na ataki *log injection* (CRLF) i gwarantujący **brak surowych treści tajnych promptów w logach** (wyłącznie skrót SHA-256).

---

W środowisku chmurowym część monitoringu bezpieczeństwa bierze na siebie dostawca API (wykrywanie nadużyć, blokady sieciowe, telemetria dostępu). W sieci **on-premise / air-gapped** cały ciężar wykrywania incydentów spoczywa na Twoim systemie oraz wewnętrznym zespole **SOC (*Security Operations Center*)**.

Warto wyraźnie rozdzielić dwa światy monitoringu, które często są mylone przez początkujących inżynierów:
- **Obserwowalność SRE (Prometheus + Grafana z [Lekcji 1](01-load-test-kolejki-i-degradacja.md) i [Lekcji 2](02-awarie-backup-monitoring-i-slo.md)):** odpowiada na pytania wydajnościowe i niezawodnościowe — czy serwer `llama-server` odpowiada poniżej SLO, jakie jest opóźnienie p95, ile zapytań czeka w kolejce i kiedy rośnie liczba kodów `HTTP 429`.
- **Monitoring bezpieczeństwa SOC / SIEM (Wazuh, Splunk, IBM QRadar, Elastic Security on-premise):** odpowiada na pytania *kto i jak próbuje złamać system* — czy konkretny użytkownik od 3 minut sonduje granice klauzuli `TAJNE`, czy ktoś uruchomił proces ze zmienioną sumą SHA-256 wag, albo czy biblioteka AI właśnie próbowała nawiązać zakazane połączenie wychodzące do internetu.

W tej lekcji zaprojektujemy kompletną taksonomię zdarzeń bezpieczeństwa AI, omówimy anatomię standardu **CEF (*Common Event Format*)** oraz zasady higieny logów niejawnych (zero surowych promptów + twarda ochrona przed *log injection*), a następnie przeanalizujemy gotowy eksporter w Go i reguły korelacji SOC.

## 1. Taksonomia zdarzeń bezpieczeństwa AI dla lokalnego SOC

Analityk SOC nie ma czasu czytać swobodnych linijek `fmt.Println("coś poszło nie tak z promptem")`. Potrzebuje ściśle zdefiniowanego katalogu klas zdarzeń z przypisaną ważnością w skali **1–10** (standard CEF: 1–3 informacyjne, 4–6 ostrzeżenia, 7–8 wysokie, 9–10 krytyczne P1) oraz jednoznaczną procedurą reakcji (*runbookiem*).

Każdy produkcyjny serwer SLM w środowisku regulowanym lub air-gapped powinien emitować **pięć kluczowych klas zdarzeń**:

| Klasa zdarzenia (`DeviceEventClassID`) | Ważność CEF | Kiedy aplikacja emituje zdarzenie | Reakcja SOC / Runbook |
| :--- | :---: | :--- | :--- |
| **`AI_WEIGHTS_HASH_MISMATCH`** | **10** | Niezgodność SHA-256 pliku wag przy starcie lub niepoprawny podpis Ed25519 (Moduł 14) | Natychmiastowe zatrzymanie procesu (P1), kwarantanna hosta, analiza naruszenia łańcucha dostaw |
| **`AI_MLS_VIOLATION`** | **9** | Próba odczytu dokumentu o wyższej klauzuli (*No Read Up*), brak wymaganego kompartmentu lub próba zapisu w dół (*No Write Down*, Moduł 13/04) | Zapis w audycie; seria >= 5 zdarzeń w 5 min → alert P1 i blokada sesji użytkownika |
| **`AI_EGRESS_BLOCKED`** | **9** | Zablokowana próba wyjścia z sieci przez `TransportAirGapped` lub `NetworkPolicy` na zewnętrzne IP / DNS | Alert P1 — podejrzenie ukrytej telemetrii, błędnej konfiguracji air-gap lub skompromitowanej zależności |
| **`AI_PROMPT_INJECTION`** | **7–8** | Wykryta próba przejęcia instrukcji, ucieczki z delimitera XML lub wyłudzenia promptu systemowego (Moduł 4/04) | Korelacja po `suser` i `PromptSHA256`; dodanie wektora do zestawu Offline Red-Team (Moduł 14/03) |
| **`AI_AUDIT_OR_PII_ANOMALY`** | **8–10** | Naruszenie łańcucha skrótów SHA-256 w logu audytowym (Moduł 13/03) albo nietypowo wysoka liczba trafień maskowania PII w jednej sesji | Dla naruszenia łańcucha: krytyczny alert P1 (podejrzenie zacierania śladów); dla masowych PII: przegląd uprawnień sesji |

W kodzie ćwiczeniowym poniżej definiujemy stałe dla czterech głównych klas inferencyjnych (`ZdarzeniePromptInjection`, `ZdarzenieNaruszenieMLS`, `ZdarzenieHashWag`, `ZdarzenieBlokadaEgress`) — piąta klasa (`AI_AUDIT_OR_PII_ANOMALY`) jest naturalnym rozszerzeniem pochodzącym z warstwy audytu i PII Vault z [Modułu 13, Lekcja 3](../13-bezpieczenstwo-wiedzy-firmowej/03-pii-vault-audyt-i-prawo-do-usuniecia.md).

## 2. Anatomia formatu ArcSight CEF (*Common Event Format*)

Dlaczego w środowiskach korporacyjnych, bankowych i wojskowych używa się formatu **CEF** (ewentualnie ustrukturyzowanego JSON-Syslog RFC 5424), zamiast wymyślać własny format tekstowy? Ponieważ niemal każdy lokalny SIEM (Wazuh, Splunk, QRadar, ArcSight, Elastic) posiada **fabryczne dekodery CEF**, które natychmiast rozbijają taki wiersz na zaindeksowane pola i pozwalają pisać reguły korelacji bez kruchych wyrażeń regularnych.

Pojedynczy rekord CEF to **zawsze dokładnie jedna linia tekstu** zbudowana z 7 pól nagłówka oddzielonych znakiem `|` oraz sekcji par `klucz=wartość` (*Extensions*):

```text
CEF:0|SovereignSLM|InferenceGuard|1.0|AI_MLS_VIOLATION|Proba odczytu TAJNE|9|rt=1798632000000 suser=jan.kowalski cs1Label=MLSLevel cs1=POUFNE cs2Label=PromptSHA256 cs2=4f91a2c0e71b3d88
```

Rozbijmy każde pole tego rekordu:
1. **`CEF:0`** — wersja protokołu CEF (standardowo `0`).
2. **`SovereignSLM`** (*Device Vendor*) — nazwa dostawcy lub organizacji utrzymującej system AI.
3. **`InferenceGuard`** (*Device Product*) — nazwa komponentu generującego zdarzenie (np. bramka RAG / proxy inferencji).
4. **`1.0`** (*Device Version*) — wersja komponentu (ułatwia śledzenie zmian w parserach SIEM po aktualizacjach).
5. **`AI_MLS_VIOLATION`** (*Device Event Class ID*) — maszynowy identyfikator klasy zdarzenia; to po nim analityk SOC pisze reguły korelacji.
6. **`Proba odczytu TAJNE`** (*Name*) — krótki, czytelny opis incydentu.
7. **`9`** (*Severity*) — liczba całkowita z przedziału `1..10` (funkcja `FormatujZdarzenieCEF` jawnie pilnuje granic, aby błędne wywołanie nie wysłało `0` ani `99`).
8. **Rozszerzenia (*Extensions*):**
   - `rt=1798632000000` (*Receipt Time*) — znacznik czasu UTC w milisekundach od epoki Unix (kluczowe: w sieciach rozproszonych **zawsze** loguj w UTC zsynchronizowanym lokalnym NTP, nigdy w czasie lokalnym serwera!).
   - `suser=jan.kowalski` (*Source User*) — identyfikator uwierzytelnionego użytkownika lub konta serwisowego.
   - `cs1Label=MLSLevel cs1=POUFNE` (*Custom String 1*) — niestandardowe pole przechowujące klauzulę sesji.
   - `cs2Label=PromptSHA256 cs2=4f91a2c0e71b3d88` (*Custom String 2*) — 16-znakowy prefiks skrótu SHA-256 promptu.

## 3. Higiena logów niejawnych i ochrona przed atakiem *Log Injection*

Dwa błędy potrafią zamienić dobrze zaplanowany eksporter SIEM w poważną podatność bezpieczeństwa:

### Błąd 1: Zapisywanie surowej treści promptu w logach SIEM
> **Zasada higieny logów niejawnych:** Nigdy nie wpisuj surowego tekstu promptu ani fragmentów dokumentów RAG do rekordu SIEM!

Dlaczego? Ponieważ serwer SIEM często działa w strefie o niższej klauzuli (albo obsługuje go zespół SOC L1 bez poświadczeń dla kompartmentu `CRYPTO` czy `SIGINT`). Wpisanie surowego zapytania z sesji `TAJNE` do centralnego logu to **podręcznikowe złamanie zasady *No Write Down* (Moduł 13/04)** — logi stają się niezamierzonym kanałem wycieku tajemnic!

Zamiast surowego tekstu zapisujemy **16-znakowy skrót SHA-256** (`skrotPromptu`). Daje to analitykowi SOC dokładnie to, czego potrzebuje do korelacji: jeśli 30 różnych zapytań ma identyczny `PromptSHA256`, to znaczy, że ktoś używa tego samego zautomatyzowanego szablonu ataku; a w razie pełnego śledztwa incydentu P1 uprawniony oficer bezpieczeństwa może wyszukać ten sam skrót w lokalnym, zaszyfrowanym dzienniku wewnątrz enklawy `TAJNE`. *(Wskazówka produkcyjna: jeśli w systemie pojawiają się bardzo krótkie, powtarzalne prompty słownikowe, zamiast czystego `SHA-256` warto zastosować `HMAC-SHA256` z lokalnym kluczem dziennym, co uniemożliwia atak słownikowy na skrót po stronie SIEM).*

### Błąd 2: Brak sanityzacji znaków specjalnych (*Log Injection / CRLF*)
Wyobraź sobie, że atakujący podaje w polu użytkownika lub opisu ciąg zawierający znak nowej linii `\n` albo pionową kreskę `|`:
```text
Uzytkownik = "jan.kowalski\nCEF:0|SovereignSLM|InferenceGuard|1.0|AI_OK|Sesja zweryfikowana|1|suser=admin"
Opis       = "Proba odczytu TAJNE|1|suser=fake"
```
Bez oczyszczania znaków specjalnych w jednym rekordzie powstałyby **dwie osobne linie logu** (atakujący sfałszowałby własny wpis w SIEM!), a dodatkowa kreska `|` w opisie przesunęłaby kolumnę `Severity` z `9` na `1`, wyciszając alert P1!

Funkcja `oczyscWartoscCEF` rozwiązuje oba problemy jednocześnie:
1. Najpierw escapuje ukośnik odwrotny (`\` → `\\`), żeby nie zepsuć własnych sekwencji ucieczki.
2. Następnie escapuje znaki rozdzielające standardu CEF (`=` → `\=` oraz `|` → `\|`).
3. Na końcu zamienia wszelkie znaki powrotu karetki `\r` i nowej linii `\n` na spację, gwarantując, że jedno zdarzenie to **zawsze dokładnie jedna linia** w pliku logu i w pakiecie Syslog.

## 4. Transport do SIEM w sieci Air-Gapped i reguły korelacji SOC

Jak wygenerowane linie CEF docierają z serwera AI do lokalnego SIEM? W praktyce stosuje się jedną z dwóch architektur, zależnie od tego, czy serwer SIEM stoi w tej samej enklawie, czy poza nią:

```mermaid
flowchart LR
    AI["Serwer AI (Go) -> FormatujZdarzenieCEF()"] -->|"Sciezka A (ta sama enklawa): Syslog RFC 5424 po mTLS (TCP 6514)"| SIEM1["Lokalny SIEM (Wazuh / Splunk / Elastic)"]
    AI -->|"Sciezka B (z enklawy TAJNE na zewnatrz): ZbudujRamkeDiody (Modul 14/03)"| DIODE["Dioda Danych (UDP, 1-kierunkowa)"]
    DIODE -->|"OdbiornikDiodyDanych (HMAC + sekwencja)"| SIEM1
    SIEM1 -->|"Reguly korelacji SOC"| INC["Alert P1 / Blokada tokenu sesji / Runbook"]
```

- **Ścieżka A (wewnątrz jednej domeny zaufania):** lokalny demon `rsyslog` / `fluent-bit` odbiera linie CEF z gniazda Unix (lub stdout kontenera) i wysyła je szyfrowanym kanałem **Syslog over mTLS (TCP/6514)** z kolejkowaniem na dysku (*disk-assisted queue*), dzięki czemu chwilowy restart serwera SIEM nie powoduje utraty logów bezpieczeństwa.
- **Ścieżka B (z sieci `TAJNE` do centralnego SOC):** linia CEF trafia jako ładunek `zdarzenie` do funkcji `ZbudujRamkeDiody` z [Modułu 14, Lekcja 3](../14-supply-chain-i-governance-modeli/03-bezpieczenstwo-formatow-redteam-push-airgap-i-dioda-danych.md) i opuszcza enklawę jednokierunkowo bez żadnego kanału zwrotnego.

Przykładowe **reguły korelacji** po stronie SOC, które zamieniają strumień CEF w użyteczne alerty bez zmęczenia alarmowego (*alert fatigue*):
1. **Reguła natychmiastowa (próg = 1):** każde pojedyncze `AI_WEIGHTS_HASH_MISMATCH` (ważność 10) albo `AI_EGRESS_BLOCKED` (ważność 9) otwiera incydent P1. Te zdarzenia nie mają prawa pojawiać się w zdrowym systemie air-gapped.
2. **Reguła okienkowa (próg = 5 zdarzeń / 5 minut na tego samego `suser`):** pojedyncze `AI_MLS_VIOLATION` może być ludzką pomyłką (użytkownik kliknął stary link); jednak 5 odmów MLS lub 5 wykryć `AI_PROMPT_INJECTION` od jednego konta w 5 minut to silny sygnał skanowania bazy lub ataku — automatyczna blokada sesji i eskalacja do dyżurnego SOC.
3. **Reguła korelacji przekrojowej (`PromptSHA256`):** jeśli ten sam skrót `cs2` pojawi się u 3 różnych użytkowników w ciągu godziny, oznacza to rozprzestrzenianie się tego samego złośliwego dokumentu z *Indirect Prompt Injection* w bazie RAG (należy natychmiast znaleźć i odizolować zatruty dokument).

## 5. Kompletny kod w Go — omówienie i weryfikacja

Poniższy pakiet `03-siem-cef-exporter` nie wymaga żadnych zewnętrznych bibliotek (czysta biblioteka standardowa Go) i demonstruje produkcyjną serializację CEF wraz z testem sprawdzającym brak wycieku surowego promptu oraz odporność na wstrzykiwanie CRLF i znaku `|`:

```go
// plik: 03-siem-cef-exporter/go.mod
module siem_cef_exporter

go 1.24
```

```go
// plik: 03-siem-cef-exporter/main.go
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// TypZdarzeniaSIEM klasyfikuje incydenty bezpieczenstwa lokalnego systemu AI dla zespolu SOC.
type TypZdarzeniaSIEM string

const (
	ZdarzeniePromptInjection TypZdarzeniaSIEM = "AI_PROMPT_INJECTION"
	ZdarzenieNaruszenieMLS   TypZdarzeniaSIEM = "AI_MLS_VIOLATION"
	ZdarzenieHashWag         TypZdarzeniaSIEM = "AI_WEIGHTS_HASH_MISMATCH"
	ZdarzenieBlokadaEgress   TypZdarzeniaSIEM = "AI_EGRESS_BLOCKED"
)

// ZdarzenieBezpieczenstwaAI przenosi metadane incydentu bez surowej tresci tajnych promptow.
type ZdarzenieBezpieczenstwaAI struct {
	Czas          time.Time
	Typ           TypZdarzeniaSIEM
	Waznosc       int // 1..10 w skali CEF (8-10 = krytyczne)
	Uzytkownik    string
	KlauzulaSesji string
	PromptSurowy  string // nigdy nie trafia wprost do logu SIEM - zapisujemy tylko SHA-256!
	Opis          string
}

func skrotPromptu(tresc string) string {
	suma := sha256.Sum256([]byte(tresc))
	return hex.EncodeToString(suma[:])[:16]
}

// oczyscWartoscCEF chroni przed log injection (CRLF) i escapuje znaki specjalne CEF.
func oczyscWartoscCEF(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "=", `\=`)
	s = strings.ReplaceAll(s, "|", `\|`)
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

// FormatujZdarzenieCEF serializuje zdarzenie AI do standardu ArcSight CEF (Wazuh/Splunk/QRadar).
func FormatujZdarzenieCEF(z ZdarzenieBezpieczenstwaAI) string {
	waznosc := z.Waznosc
	if waznosc < 1 {
		waznosc = 1
	}
	if waznosc > 10 {
		waznosc = 10
	}
	naglowek := fmt.Sprintf(
		"CEF:0|SovereignSLM|InferenceGuard|1.0|%s|%s|%d|",
		oczyscWartoscCEF(string(z.Typ)),
		oczyscWartoscCEF(z.Opis),
		waznosc,
	)
	rozszerzenia := fmt.Sprintf(
		"rt=%d suser=%s cs1Label=MLSLevel cs1=%s cs2Label=PromptSHA256 cs2=%s",
		z.Czas.UTC().UnixMilli(),
		oczyscWartoscCEF(z.Uzytkownik),
		oczyscWartoscCEF(z.KlauzulaSesji),
		skrotPromptu(z.PromptSurowy),
	)
	return naglowek + rozszerzenia
}

func main() {
	fmt.Println("Eksporter zdarzen AI do lokalnego SIEM (CEF) gotowy.")
}
```

```go
// plik: 03-siem-cef-exporter/main_test.go
package main

import (
	"strings"
	"testing"
	"time"
)

func TestFormatujZdarzenieCEFNieUjawniaPromptuIBlokujeLogInjection(t *testing.T) {
	tajnyTekst := "WSPOLRZEDNE_TAJNE_52_22_N"
	z := ZdarzenieBezpieczenstwaAI{
		Czas:          time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC),
		Typ:           ZdarzenieNaruszenieMLS,
		Waznosc:       9,
		Uzytkownik:    "jan.kowalski\nFAKE_LOG=1",
		KlauzulaSesji: "POUFNE",
		PromptSurowy:  tajnyTekst,
		Opis:          "Proba odczytu dokumentu TAJNE|ekskalacja",
	}

	linia := FormatujZdarzenieCEF(z)

	if !strings.HasPrefix(linia, "CEF:0|SovereignSLM|InferenceGuard|1.0|AI_MLS_VIOLATION|") {
		t.Fatalf("niepoprawny naglowek CEF: %s", linia)
	}
	if strings.Contains(linia, tajnyTekst) {
		t.Fatalf("KRYTYCZNY WYCIEK: surowy tekst promptu trafil do logu SIEM!")
	}
	if strings.Contains(linia, "\n") || strings.Contains(linia, "\r") {
		t.Fatalf("BLAD_LOG_INJECTION: znak nowej linii przedostal sie do rekordu CEF!")
	}
	if !strings.Contains(linia, "cs2Label=PromptSHA256 cs2=") {
		t.Fatalf("brak hasha SHA-256 promptu w rekordzie CEF: %s", linia)
	}
}
```

### Analiza testu akceptacyjnego

Zwróć uwagę na cztery asercje w `TestFormatujZdarzenieCEFNieUjawniaPromptuIBlokujeLogInjection`:
- W polu `Uzytkownik` celowo wstrzyknięto `\nFAKE_LOG=1`, a w `Opis` znak rozdzielający `|` — funkcja `oczyscWartoscCEF` zamienia nową linię na spację oraz escapuje `=` i `|`, dzięki czemu nagłówek CEF zachowuje dokładnie 7 kolumn.
- W polu `PromptSurowy` przekazano tajny ciąg `WSPOLRZEDNE_TAJNE_52_22_N` — test potwierdza, że w wynikowym rekordzie nie ma ani znaku surowej treści, a w sekcji rozszerzeń znajduje się wyłącznie `cs2Label=PromptSHA256 cs2=...`.

Szczegóły weryfikacji w [dzienniku weryfikacji](weryfikacja/03-integracja-soc-siem-cef-i-alerty-ai.md).

## Ćwiczenia

1. **Połączenie CEF z Diodą Danych (Moduł 14):** Jak krok po kroku przekażesz wynik funkcji `FormatujZdarzenieCEF` z enklawy `TAJNE` do zewnętrznego serwera Wazuh/Splunk oraz dlaczego nie możesz użyć zwykłego połączenia Syslog TCP?
2. **Reguła korelacji SOC przeciw *alert fatigue*:** Zaproponuj zestaw trzech progów alertowania w SIEM, który odróżnia pojedynczą pomyłkę użytkownika, zautomatyzowany atak na jedno konto oraz rozproszone *Indirect Prompt Injection* ukryte w dokumencie RAG.
3. **Ochrona przed atakiem słownikowym na `PromptSHA256`:** Kiedy zwykły `SHA-256(prompt)` w polu `cs2` może ujawnić informację o krótkim zapytaniu (np. pojedynczym kryptonimie lub numerze PESEL) i jak prostą zmianą kryptograficzną wyeliminować to ryzyko?

<details>
<summary>Rozwiązania referencyjne</summary>

1. **CEF przez Diodę Danych:**
   - Zwykły Syslog TCP wymaga dwukierunkowego uzgadniania `SYN / SYN-ACK / ACK`, które jest fizycznie niemożliwe na jednokierunkowej diodzie optycznej. Dlatego wynik `FormatujZdarzenieCEF(z)` przekazujesz jako parametr `zdarzenie` do `ZbudujRamkeDiody(seq, liniaCEF, klucz)` z [Modułu 14/03](../14-supply-chain-i-governance-modeli/03-bezpieczenstwo-formatow-redteam-push-airgap-i-dioda-danych.md) i wysyłasz po UDP na nadajnik diody. Po stronie SOC `OdbiornikDiodyDanych` weryfikuje HMAC i ciągłość numeracji sekwencyjnej, po czym przekazuje zweryfikowaną linię CEF do lokalnego demona Wazuh/Splunk.
2. **Trzy reguły korelacji SOC:**
   - *Błąd krytyczny infrastruktury:* `>= 1` zdarzenie `AI_WEIGHTS_HASH_MISMATCH` lub `AI_EGRESS_BLOCKED` → natychmiastowy alert P1.
   - *Atak z jednego konta:* pojedyncze `AI_MLS_VIOLATION` trafia tylko do logu audytowego, ale `>= 5` zdarzeń `AI_MLS_VIOLATION` lub `AI_PROMPT_INJECTION` od tego samego `suser` w oknie 5 minut wyzwala alert P1 i tymczasową blokadę sesji.
   - *Zatruty dokument w bazie RAG:* ten sam `PromptSHA256` pojawiający się w zdarzeniach `AI_PROMPT_INJECTION` u `>= 3` różnych użytkowników (`suser`) w ciągu 60 minut sygnalizuje wspólne złośliwe źródło w indeksie RAG.
3. **Zamiana `SHA-256` na `HMAC-SHA256` z lokalną solą/kluczem:**
   - Jeśli analityk lub atakujący z dostępem do SIEM zna zbiór możliwych krótkich zapytań (np. listę 100 kryptonimów operacji), może policzyć lokalnie `SHA-256` dla każdego z nich i dopasować skrót w polu `cs2`. Zastąpienie go przez `HMAC-SHA256(klucz_korelacji, prompt)` (gdzie `klucz_korelacji` jest rotowany cyklicznie wewnątrz enklawy) nadal pozwala korelować identyczne incydenty w SIEM, ale całkowicie uniemożliwia odgadnięcie treści promptu ze słownika.

</details>

## Ściągawka

| Zdarzenie CEF | Ważność | Akcja SOC / Runbook |
| :--- | :---: | :--- |
| `AI_WEIGHTS_HASH_MISMATCH` | 10 | Natychmiastowe zatrzymanie procesu (P1) + audyt łańcucha dostaw wag |
| `AI_MLS_VIOLATION` / `AI_EGRESS_BLOCKED` | 9 | Alert P1 (przy serii lub egress), weryfikacja sesji i reguł firewalla |
| `AI_AUDIT_OR_PII_ANOMALY` | 8–10 | Natychmiastowa kontrola integralności dziennika SHA-256 / uprawnień sesji |
| `AI_PROMPT_INJECTION` | 7–8 | Korelacja per `suser` i `PromptSHA256`, dodanie wektora do Offline Red-Team |

## Podsumowanie

1. Metryki Prometheus (SRE) i alerty SIEM (SOC) pełnią różne role: w sieci air-gapped serwer AI musi raportować incydenty bezpieczeństwa w standardowym formacie **CEF** (lub JSON-Syslog RFC 5424), gotowym do korelacji w Wazuh, Splunk lub QRadar.
2. Rekordy SIEM **nigdy nie mogą zawierać surowych promptów** (ryzyko złamania zasady *No Write Down* MLS) — do korelacji służy skrót `SHA-256` / `HMAC-SHA256`, a każde pole musi być oczyszczone z `\r`, `\n`, `|` i `=` przeciw atakom *log injection*.
3. Połączenie eksportera CEF z **Syslog mTLS** (wewnątrz enklawy) lub **Diodą Danych** (na zewnątrz enklawy `TAJNE`) daje zespołowi SOC pełną widoczność przy zerowym otwieraniu sieci niejawnej.

---

**Poprzednia lekcja:** [2. Awarie zasobowe, backup i SLO](02-awarie-backup-monitoring-i-slo.md) · **Następny moduł:** [Moduł 16: Infrastruktura Air-Gapped — Serwery Linux + NVIDIA GPU (`vLLM` / K3s) i Taktyczny Edge (SWaP-C / DIL)](../16-infrastruktura-linux-gpu-k3s-edge/README.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
