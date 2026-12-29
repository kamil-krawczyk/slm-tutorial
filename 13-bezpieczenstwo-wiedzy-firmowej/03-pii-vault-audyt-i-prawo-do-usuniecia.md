---
id: slm-15-03
title: PII Vault, niezmienny log audytowy i prawo do usunięcia w lokalnym RAG
difficulty: Zaawansowany
section: Faza B2B — Bezpieczeństwo i utrzymanie on-premise
prerequisites:
  - 02-weryfikacja-cytowan-sedzia-i-wersje.md
  - ../04-inzynieria-wyjscia-i-bezpieczenstwo/04-bezpieczenstwo-guardrails-pii.md
---

# 3. PII Vault, niezmienny log audytowy i prawo do usunięcia w lokalnym RAG

## Informacje o module

- **Poziom trudności:** Zaawansowany.
- **Wymagania wstępne:** [Lekcja 2: Weryfikacja cytowań, lokalny sędzia i wersjonowanie dokumentów](02-weryfikacja-cytowan-sedzia-i-wersje.md) oraz [Moduł 4, Lekcja 4: Bezpieczeństwo, Guardrails i PII](../04-inzynieria-wyjscia-i-bezpieczenstwo/04-bezpieczenstwo-guardrails-pii.md). Nie musisz znać przepisów RODO — omawiamy wyłącznie **mechanizmy techniczne** (maskowanie, łańcuch skrótów, usuwanie z indeksów i cache). Ocena zgodności prawnej konkretnego wdrożenia należy zawsze do prawnika lub inspektora ochrony danych (IOD).
- **Cele nauki:** Po tej lekcji potrafisz:
  1. Zbudować w Go **PII Vault** wykrywający polskie identyfikatory (NRB/IBAN mod 97, karty płatnicze algorytmem Luhna, PESEL z sumą kontrolną i zakresem daty, NIP mod 11, e-mail) bez fałszywych alarmów na zwykłych numerach zamówień oraz z kontrolą ról przy odtwarzaniu (*role-gated unmasking*).
  2. Zaimplementować niezmienny **log audytowy** (*append-only*) oparty na łańcuchu skrótów SHA-256, który zapisuje kontekst każdego zapytania (kto, kiedy, digest modelu, adapter, użyte fragmenty, zamaskowana odpowiedź) i wykrywa ręczną edycję lub usunięcie wpisu.
  3. Zrealizować **prawo do usunięcia** oraz **idempotentną reindeksację przyrostową** po skrócie SHA-256 — tak, by usunięty dokument zniknął z indeksu wektorowego, FTS i cache zapytań, nie niszcząc przy tym integralności logu audytowego.

---

W [Lekcji 1](01-acl-rbac-prefiltering-i-middleware.md) zamknęliśmy dostęp do dokumentów przed osobami bez uprawnień, a w [Lekcji 2](02-weryfikacja-cytowan-sedzia-i-wersje.md) zablokowaliśmy halucynacje cytowań i konflikty wersji. W środowisku B2B na tym jednak nie kończą się pytania działu bezpieczeństwa i audytu. Pierwsze pytanie brzmi: czy w indeksie wyszukiwarki i w plikach logów leżą otwartym tekstem numery PESEL, konta bankowe i adresy e-mail pracowników lub kandydatów? Drugie: jeśli za trzy miesiące pojawi się incydent, czy potrafisz udowodnić, kto, kiedy, na jakiej dokładnie wersji modelu i na podstawie których fragmentów otrzymał konkretną odpowiedź — i że nikt po fakcie nie wyedytował tego zapisu? Trzecie: kiedy kandydat lub klient zażąda usunięcia swoich danych, czy naprawdę znikną one również z indeksu pełnotekstowego i pamięci podręcznej (cache)?

W tej lekcji połączymy te trzy mechanizmy w jednym pakiecie w Go (`code/03-pii-audyt-usuniecie/`) i przetestujemy je zestawem testów bezpieczeństwa oraz testów mutacyjnych. *(Wzorzec PII Vault przenosimy tutaj z chmurowego podejścia w [kursie LLM Engineer, Moduł 10](../../llm-engineer-tutorial/12-bezpieczenstwo-i-guardrails/02-pii-vault-i-zgodnosc-b2b-zdr-rodo.md) na lokalny magazyn wiedzy on-premise.)*

## 1. PII Vault z sumami kontrolnymi i kontrolą ról przy odtwarzaniu

W [Module 4](../04-inzynieria-wyjscia-i-bezpieczenstwo/04-bezpieczenstwo-guardrails-pii.md) wprowadziliśmy podstawowy filtr prywatności. W lokalnym RAG B2B stawka jest wyższa, ponieważ dane przechodzą przez indeks wektorowy, indeks słownikowy (FTS), cache zapytań i log audytowy. Jeśli zamaskujesz dane wrażliwe **przed indeksowaniem** (w momencie wczytywania dokumentu do magazynu), żaden z tych czterech komponentów nie przechowuje surowych numerów PESEL ani rachunków bankowych.

Kluczem do użyteczności filtra PII jest unikanie **fałszywych alarmów** (ang. *false positives*). Zwykłe wyrażenie regularne `\b\d{11}\b` zamaskowałoby każdy 11-cyfrowy numer zamówienia lub przesyłki. Dlatego każdy kandydat wyłowiony wyrażeniem regularnym przechodzi w naszym `PIIVault` przez deterministyczną **sumę kontrolną**:
- **Polski NRB / IBAN** (`PL` + 26 cyfr): po przesunięciu `PL` (`2521`) oraz dwóch cyfr kontrolnych na koniec dzielimy całą 30-cyfrową liczbę modulo `97` (`math/big`) — poprawny numer daje resztę dokładnie `1`.
- **Karta płatnicza** (13–19 cyfr): klasyczny algorytm Luhna (podwajanie co drugiej cyfry od prawej, suma podzielna przez `10`).
- **PESEL** (11 cyfr): wagi `(1, 3, 7, 9, 1, 3, 7, 9, 1, 3)`, cyfra kontrolna `(10 - suma%10) % 10` oraz kontrola zakresu miesiąca (`miesiąc % 20` w przedziale `1..12`, co obsługuje stulecia 1900–2299) i dnia (`1..31`).
- **Polski NIP** (10 cyfr po usunięciu myślników): wagi `(6, 5, 7, 2, 3, 4, 5, 6, 7)`, wynik `suma % 11` różny od `10` i równy dziesiątej cyfrze.

Bardzo ważna jest **kolejność detektorów**: zawsze uruchamiamy je od najdłuższych identyfikatorów (26-cyfrowy IBAN, 13–19-cyfrowa karta) do najkrótszych (11-cyfrowy PESEL, 10-cyfrowy NIP, e-mail). Gdyby kolejność była odwrotna, krótszy wzorzec mógłby wyciąć fragment dłuższego numeru konta lub karty.

Drugą cechą produkcyjnego sejfu jest **odtwarzanie warunkowane rolą** (ang. *role-gated unmasking*). Zwykły pracownik czytający podsumowanie umowy widzi bezpieczne tokeny `<PII_PESEL_1>` i `<PII_EMAIL_1>`. Dopiero metoda `vault.Odtworz(tekst, roleUzytkownika)` wywołana przez osobę z uprawnioną rolą (np. `hr_rodo` lub `audytor_pii`) podmienia tokeny na oryginalne wartości — wyłącznie w odpowiedzi zwracanej na ekran, nigdy w indeksie ani w logu.

> **Pułapka:** Reguły z sumami kontrolnymi działają w mikrosekundach i mają niemal zerowy odsetek fałszywych alarmów, ale **nie wykryją** imion, nazwisk ani adresów zamieszkania zapisanych zwykłym tekstem. Tam, gdzie polityka firmy wymaga anonimizacji także nazwisk, dokładasz drugą warstwę lokalnego modelu NER lub dedykowanego małego klasyfikatora (kosztem dodatkowych kilkunastu–kilkudziesięciu milisekund na dokument).

## 2. Niezmienny log audytowy (łańcuch skrótów SHA-256)

Zwykły plik tekstowy z logami można otworzyć w edytorze i po cichu zmienić jedną linijkę — usunąć ślad nieuprawnionego zapytania albo poprawić błędną odpowiedź modelu. W środowisku B2B log audytowy projektujemy jako strukturę **tylko do dopisywania** (ang. *append-only*) z **łańcuchem skrótów** (ang. *hash chain*):

```mermaid
flowchart LR
    W0["Wpis #0<br/>poprzedni: 0000...<br/>hash: H0 = SHA256(W0)"] --> W1["Wpis #1<br/>poprzedni: H0<br/>hash: H1 = SHA256(W1)"]
    W1 --> W2["Wpis #2<br/>poprzedni: H1<br/>hash: H2 = SHA256(W2)"]
```

Każdy wpis `WpisAudytowy` zawiera: kolejny numer `Indeks`, czas UTC, typ zdarzenia (`ZAPYTANIE_RAG` lub `USUNIECIE_DOKUMENTU`), tożsamość (`UserID`, `TenantID`, `Role`), dokładny skrót wag modelu (`ModelDigest`, np. `sha256:7485fe6f...`) i identyfikator adaptera LoRA (`AdapterID`), listę identyfikatorów użytych fragmentów (`FragmentyIDs`), **zamaskowaną** odpowiedź (`OdpowiedzZamaskowana`) oraz skrót poprzedniego wpisu (`PoprzedniHash`). Na końcu liczymy `Hash = SHA256(JSON(wpis bez pola Hash))`.

Co daje taka konstrukcja? Jeśli ktokolwiek zmieni choćby jeden znak w wpisie `#0`, jego przeliczony skrót przestanie pasować do `wpisy[0].Hash` — a gdyby próbował przeliczyć `wpisy[0].Hash`, natychmiast pęknie pole `PoprzedniHash` we wpisie `#1` i każdym kolejnym. Usunięcie wpisu ze środka albo z początku logu również natychmiast zrywa ciągłość numeracji i skrótu początkowego (`0000...`). Funkcja `ZweryfikujLancuch()` w ułamku milisekundy wskazuje dokładny numer uszkodzonego wpisu.

> **W produkcji:** Sam łańcuch skrótów na lokalnym dysku wykrywa przypadkową lub nieumiejętną ingerencję, ale administrator z pełnym dostępem `root` mógłby przeliczyć cały plik od zera. Dlatego w realnych wdrożeniach ostatni skrót dnia („kotwicę”) zapisuje się dodatkowo w osobnym, zewnętrznym magazynie tylko do odczytu (np. zdalny serwer logów WORM lub podpisany plik u audytora).

## 3. Prawo do usunięcia i idempotentna reindeksacja przyrostowa

W systemach RAG pojawia się pozornie nierozwiązywalny konflikt między dwoma wymaganiami: z jednej strony mamy **prawo do usunięcia danych** (mechanizm techniczny wspierający m.in. realizację żądań usunięcia), a z drugiej — **niezmienny log audytowy**, z którego nie wolno wycinać wpisów.

Rozwiązanie jest eleganckie i polega na rozdzieleniu danych osobowych od śladu audytowego:
1. **Maskowanie przed zapisem do logu:** w `LogAudytowy` nigdy nie trafiają surowe numery PESEL, NIP ani treść całego dokumentu — trafiają tam wyłącznie tokeny (`<PII_PESEL_1>`) i identyfikatory fragmentów (`KANDYDAT-77`).
2. **Pełne czyszczenie w `UsunDokument`:** usunięcie dokumentu atomowo czyści cztery miejsca naraz: indeks wektorowy (`indeksWektorowy`), indeks słownikowy (`indeksFTS`), tabelę skrótów treści (`hashTresci`) oraz wszystkie wpisy w pamięci podręcznej zapytań (`cacheOdpowiedzi`), które kiedykolwiek skorzystały z tego dokumentu. Bez czyszczenia cache usunięty dokument nadal wracałby w odpowiedziach na powtarzające się pytania!
3. **Ślad usunięcia w logu:** zamiast łamać łańcuch SHA-256, `UsunDokument` dopisuje nowy wpis `USUNIECIE_DOKUMENTU` z identyfikatorem usuniętego zasobu i informacją, kto i kiedy go usunął. Łańcuch pozostaje w 100% spójny, a dowód usunięcia jest trwały.

Równie ważna dla utrzymania jest **idempotentna reindeksacja przyrostowa**. Dla każdego dokumentu liczymy `SHA-256` jego treści i zapamiętujemy go w `hashTresci[docID]`. Ponowne uruchomienie indeksera na niezmienionym folderze widzi identyczny skrót i zwraca status `"pominieto"` (zero zbędnego liczenia embeddingów!). Dopiero realna zmiana tekstu powoduje usunięcie starych tokenów FTS, unieważnienie powiązanego cache i zapis nowej wersji (`"zaktualizowano"`).

## 4. Kompletny kod w Go, 23 testy bezpieczeństwa i testy mutacyjne

Poniżej znajduje się pełny kod pakietu `code/03-pii-audyt-usuniecie/`. Łącznie wszystkie trzy pakiety Modułu 13 (`01-rag-acl-middleware`, `02-cytowania-sedzia-wersje`, `03-pii-audyt-usuniecie`) zawierają **23 automatyczne testy bezpieczeństwa** obejmujące ACL, izolację najemców, *prompt injection*, cofanie ról, weryfikację cytowań, konflikty wersji, sumy kontrolne PII, role-gated unmasking, łańcuch audytowy, reindeksację przyrostową oraz prawo do usunięcia.

<details>
<summary>Pełny kod: <code>03-pii-audyt-usuniecie/go.mod</code>, <code>main.go</code> i <code>main_test.go</code></summary>

```go
// plik: 03-pii-audyt-usuniecie/go.mod
module pii_audyt_usuniecie

go 1.24
```

```go
// plik: 03-pii-audyt-usuniecie/main.go
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

var (
	reIBAN  = regexp.MustCompile(`\b(?:PL)?\d{2}(?:[ ]?\d{4}){6}\b`)
	reKarta = regexp.MustCompile(`\b(?:\d[ -]?){13,19}\b`)
	rePESEL = regexp.MustCompile(`\b\d{11}\b`)
	reNIP   = regexp.MustCompile(`\b(?:\d{3}-\d{3}-\d{2}-\d{2}|\d{3}-\d{2}-\d{2}-\d{3}|\d{10})\b`)
	reEmail = regexp.MustCompile(`\b[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}\b`)
)

// PoprawnyPESEL weryfikuje 11-cyfrowy PESEL polska suma kontrolna i zakresem dnia/miesiaca.
func PoprawnyPESEL(s string) bool {
	if len(s) != 11 {
		return false
	}
	wagi := [10]int{1, 3, 7, 9, 1, 3, 7, 9, 1, 3}
	suma := 0
	for i := 0; i < 10; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
		suma += int(s[i]-'0') * wagi[i]
	}
	if s[10] < '0' || s[10] > '9' {
		return false
	}
	miesiac := int(s[2]-'0')*10 + int(s[3]-'0')
	dzien := int(s[4]-'0')*10 + int(s[5]-'0')
	miesiacBazowy := miesiac % 20
	if miesiacBazowy < 1 || miesiacBazowy > 12 || dzien < 1 || dzien > 31 {
		return false
	}
	kontrolna := (10 - (suma % 10)) % 10
	return kontrolna == int(s[10]-'0')
}

// PoprawnyNIP weryfikuje polski NIP (10 cyfr po usunieciu myslnikow) suma kontrolna mod 11.
func PoprawnyNIP(s string) bool {
	cyfry := strings.ReplaceAll(s, "-", "")
	if len(cyfry) != 10 {
		return false
	}
	wagi := [9]int{6, 5, 7, 2, 3, 4, 5, 6, 7}
	suma := 0
	for i := 0; i < 9; i++ {
		if cyfry[i] < '0' || cyfry[i] > '9' {
			return false
		}
		suma += int(cyfry[i]-'0') * wagi[i]
	}
	if cyfry[9] < '0' || cyfry[9] > '9' {
		return false
	}
	kontrolna := suma % 11
	return kontrolna != 10 && kontrolna == int(cyfry[9]-'0')
}

// PoprawnaKartaLuhn weryfikuje numer karty platniczej (13-19 cyfr) algorytmem Luhna.
func PoprawnaKartaLuhn(s string) bool {
	var cyfry []int
	for _, r := range s {
		if r >= '0' && r <= '9' {
			cyfry = append(cyfry, int(r-'0'))
		}
	}
	if len(cyfry) < 13 || len(cyfry) > 19 {
		return false
	}
	suma := 0
	for i := len(cyfry) - 1; i >= 0; i-- {
		c := cyfry[i]
		if (len(cyfry)-1-i)%2 == 1 {
			c *= 2
			if c > 9 {
				c -= 9
			}
		}
		suma += c
	}
	return suma%10 == 0
}

// PoprawnyPolskiIBAN weryfikuje 26-cyfrowy polski NRB / IBAN (PL + 26 cyfr) algorytmem mod 97.
func PoprawnyPolskiIBAN(s string) bool {
	czysty := strings.ReplaceAll(strings.ToUpper(s), " ", "")
	czysty = strings.TrimPrefix(czysty, "PL")
	if len(czysty) != 26 {
		return false
	}
	for i := 0; i < 26; i++ {
		if czysty[i] < '0' || czysty[i] > '9' {
			return false
		}
	}
	// Przesuwamy "PL" (2521) + 2 cyfry kontrolne na koniec i liczymy modulo 97.
	przestawiony := czysty[2:] + "2521" + czysty[:2]
	n, ok := new(big.Int).SetString(przestawiony, 10)
	if !ok {
		return false
	}
	reszta := new(big.Int).Mod(n, big.NewInt(97))
	return reszta.Int64() == 1
}

// PIIVault pseudonimizuje dane osobowe i finansowe oraz pozwala odtworzyc je tylko uprawnionym rolom.
type PIIVault struct {
	mu               sync.Mutex
	tokenDoWartosci  map[string]string
	wartoscDoTokenu  map[string]string
	liczniki         map[string]int
	roleOdtwarzania  map[string]struct{}
}

// NowyPIIVault tworzy sejf tokenow z lista rol uprawnionych do odtwarzania oryginalnych wartosci.
func NowyPIIVault(roleOdtwarzania ...string) *PIIVault {
	role := make(map[string]struct{}, len(roleOdtwarzania))
	for _, r := range roleOdtwarzania {
		role[r] = struct{}{}
	}
	return &PIIVault{
		tokenDoWartosci: make(map[string]string),
		wartoscDoTokenu: make(map[string]string),
		liczniki:        make(map[string]int),
		roleOdtwarzania: role,
	}
}

func (v *PIIVault) zarejestruj(typ, oryginal string) string {
	klucz := typ + ":" + oryginal
	if tok, ok := v.wartoscDoTokenu[klucz]; ok {
		return tok
	}
	v.liczniki[typ]++
	tok := fmt.Sprintf("<PII_%s_%d>", typ, v.liczniki[typ])
	v.wartoscDoTokenu[klucz] = tok
	v.tokenDoWartosci[tok] = oryginal
	return tok
}

// Zanonimizuj zastepuje wykryte PII deterministycznymi tokenami (od najdluzszych identyfikatorow do najkrotszych).
func (v *PIIVault) Zanonimizuj(tekst string) string {
	v.mu.Lock()
	defer v.mu.Unlock()

	wynik := reIBAN.ReplaceAllStringFunc(tekst, func(m string) string {
		if PoprawnyPolskiIBAN(m) {
			return v.zarejestruj("IBAN", m)
		}
		return m
	})
	wynik = reKarta.ReplaceAllStringFunc(wynik, func(m string) string {
		if PoprawnaKartaLuhn(m) {
			return v.zarejestruj("KARTA", m)
		}
		return m
	})
	wynik = rePESEL.ReplaceAllStringFunc(wynik, func(m string) string {
		if PoprawnyPESEL(m) {
			return v.zarejestruj("PESEL", m)
		}
		return m
	})
	wynik = reNIP.ReplaceAllStringFunc(wynik, func(m string) string {
		if PoprawnyNIP(m) {
			return v.zarejestruj("NIP", m)
		}
		return m
	})
	wynik = reEmail.ReplaceAllStringFunc(wynik, func(m string) string {
		return v.zarejestruj("EMAIL", m)
	})
	return wynik
}

// Odtworz podmienia tokeny na oryginalne wartosci wylacznie wtedy, gdy uzytkownik posiada uprawniona role.
func (v *PIIVault) Odtworz(tekst string, roleUzytkownika []string) (string, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()

	uprawniony := false
	for _, r := range roleUzytkownika {
		if _, ok := v.roleOdtwarzania[r]; ok {
			uprawniony = true
			break
		}
	}
	if !uprawniony {
		return tekst, false
	}

	wynik := tekst
	for tok, oryginal := range v.tokenDoWartosci {
		wynik = strings.ReplaceAll(wynik, tok, oryginal)
	}
	return wynik, true
}

// WpisAudytowy reprezentuje jeden niezmienny rekord w lancuchu audytowym (append-only).
type WpisAudytowy struct {
	Indeks               int      `json:"indeks"`
	CzasUTC              string   `json:"czas_utc"`
	Zdarzenie            string   `json:"zdarzenie"` // "ZAPYTANIE_RAG" | "USUNIECIE_DOKUMENTU"
	UserID               string   `json:"user_id"`
	TenantID             string   `json:"tenant_id"`
	Role                 []string `json:"role"`
	ModelDigest          string   `json:"model_digest"`
	AdapterID            string   `json:"adapter_id"`
	FragmentyIDs         []string `json:"fragmenty_ids"`
	OdpowiedzZamaskowana string   `json:"odpowiedz_zamaskowana"`
	PoprzedniHash        string   `json:"poprzedni_hash"`
	Hash                 string   `json:"hash"`
}

// LogAudytowy utrzymuje lancuch skrotow SHA-256 wykrywajacy kazda modyfikacje historii.
type LogAudytowy struct {
	mu    sync.Mutex
	wpisy []WpisAudytowy
}

func policzHashWpisu(w WpisAudytowy) string {
	kopia := w
	kopia.Hash = ""
	dane, _ := json.Marshal(kopia)
	suma := sha256.Sum256(dane)
	return hex.EncodeToString(suma[:])
}

// Dopisz tworzy nowy wpis spięty skrotem z poprzednim wpisem.
func (l *LogAudytowy) Dopisz(w WpisAudytowy) WpisAudytowy {
	l.mu.Lock()
	defer l.mu.Unlock()

	w.Indeks = len(l.wpisy)
	if w.Indeks == 0 {
		w.PoprzedniHash = strings.Repeat("0", 64)
	} else {
		w.PoprzedniHash = l.wpisy[w.Indeks-1].Hash
	}
	w.Hash = policzHashWpisu(w)
	l.wpisy = append(l.wpisy, w)
	return w
}

// ZweryfikujLancuch sprawdza ciaglosc i integralnosc wszystkich wpisow w logu.
func (l *LogAudytowy) ZweryfikujLancuch() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	oczekiwanyPoprzedni := strings.Repeat("0", 64)
	for i, w := range l.wpisy {
		if w.Indeks != i {
			return fmt.Errorf("naruszona numeracja w wpisie %d (otrzymano %d)", i, w.Indeks)
		}
		if w.PoprzedniHash != oczekiwanyPoprzedni {
			return fmt.Errorf("zerwany lancuch skrotow przy wpisie %d", i)
		}
		if policzHashWpisu(w) != w.Hash {
			return fmt.Errorf("wykryto modyfikacje tresci w wpisie %d", i)
		}
		oczekiwanyPoprzedni = w.Hash
	}
	return nil
}

// DokumentFirmowy to wejsciowy dokument trafiajacy do lokalnego magazynu wiedzy.
type DokumentFirmowy struct {
	DocID    string
	TenantID string
	Role     []string
	Tresc    string
	Wektor   []float64
}

// MagazynWiedzyRODO laczy indeks wektorowy, indeks slownikowy (FTS), cache odpowiedzi,
// idempotentna reindeksacje po SHA-256, PIIVault oraz LogAudytowy.
type MagazynWiedzyRODO struct {
	mu              sync.RWMutex
	vault           *PIIVault
	audyt           *LogAudytowy
	indeksWektorowy map[string]DokumentFirmowy // docID -> zamaskowany dokument
	indeksFTS       map[string]map[string]bool // slowo -> zbior docID
	hashTresci      map[string]string          // docID -> SHA-256 surowej tresci
	cacheOdpowiedzi map[string]string          // klucz zapytania -> odpowiedz
	cacheZrodla     map[string][]string        // klucz zapytania -> uzyte docID
}

// NowyMagazynWiedzyRODO inicjalizuje magazyn ze wszystkimi warstwami ochronnymi.
func NowyMagazynWiedzyRODO(vault *PIIVault, audyt *LogAudytowy) *MagazynWiedzyRODO {
	return &MagazynWiedzyRODO{
		vault:           vault,
		audyt:           audyt,
		indeksWektorowy: make(map[string]DokumentFirmowy),
		indeksFTS:       make(map[string]map[string]bool),
		hashTresci:      make(map[string]string),
		cacheOdpowiedzi: make(map[string]string),
		cacheZrodla:     make(map[string][]string),
	}
}

func tokenizujSlowa(tekst string) []string {
	var wynik []string
	var buf strings.Builder
	for _, r := range strings.ToLower(tekst) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			buf.WriteRune(r)
		} else if buf.Len() > 0 {
			wynik = append(wynik, buf.String())
			buf.Reset()
		}
	}
	if buf.Len() > 0 {
		wynik = append(wynik, buf.String())
	}
	return wynik
}

func skrotSHA256(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// IndeksujDokument realizuje idempotentna reindeksacje przyrostowa po SHA-256 oraz maskowanie PII.
// Zwraca status: "dodano", "zaktualizowano" lub "pominieto".
func (m *MagazynWiedzyRODO) IndeksujDokument(doc DokumentFirmowy) string {
	m.mu.Lock()
	defer m.mu.Unlock()

	nowyHash := skrotSHA256(doc.Tresc)
	staryHash, istnial := m.hashTresci[doc.DocID]
	if istnial && staryHash == nowyHash {
		return "pominieto"
	}

	// Jesli dokument istnial, usun stare wpisy z FTS i uniewaznij powiazany cache.
	if istnial {
		m.usunZFTSTylko(doc.DocID)
		m.uniewaznijCacheDlaDokumentu(doc.DocID)
	}

	// Maskujemy PII przed zapisaniem tresci do indeksu wektorowego i FTS!
	zamaskowany := doc
	zamaskowany.Tresc = m.vault.Zanonimizuj(doc.Tresc)
	m.indeksWektorowy[doc.DocID] = zamaskowany
	m.hashTresci[doc.DocID] = nowyHash

	for _, slowo := range tokenizujSlowa(zamaskowany.Tresc) {
		if m.indeksFTS[slowo] == nil {
			m.indeksFTS[slowo] = make(map[string]bool)
		}
		m.indeksFTS[slowo][doc.DocID] = true
	}

	if istnial {
		return "zaktualizowano"
	}
	return "dodano"
}

func (m *MagazynWiedzyRODO) usunZFTSTylko(docID string) {
	for slowo, zbior := range m.indeksFTS {
		delete(zbior, docID)
		if len(zbior) == 0 {
			delete(m.indeksFTS, slowo)
		}
	}
}

func (m *MagazynWiedzyRODO) uniewaznijCacheDlaDokumentu(docID string) {
	for klucz, zrodla := range m.cacheZrodla {
		for _, id := range zrodla {
			if id == docID {
				delete(m.cacheOdpowiedzi, klucz)
				delete(m.cacheZrodla, klucz)
				break
			}
		}
	}
}

// SzukajFTS zwraca zamaskowane dokumenty pasujace do slowa kluczowego i zapisuje wynik w cache oraz logu audytowym.
func (m *MagazynWiedzyRODO) SzukajFTS(userID, tenantID string, role []string, slowo, modelDigest, adapterID string, teraz time.Time) ([]DokumentFirmowy, string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	kluczCache := tenantID + "|" + strings.ToLower(slowo)
	if zCache, ok := m.cacheOdpowiedzi[kluczCache]; ok {
		return nil, zCache
	}

	zbiorRol := make(map[string]struct{}, len(role))
	for _, r := range role {
		zbiorRol[r] = struct{}{}
	}

	var znalezione []DokumentFirmowy
	var ids []string
	for docID := range m.indeksFTS[strings.ToLower(slowo)] {
		doc := m.indeksWektorowy[docID]
		if doc.TenantID != tenantID {
			continue
		}
		maRole := false
		for _, dr := range doc.Role {
			if _, ok := zbiorRol[dr]; ok {
				maRole = true
				break
			}
		}
		if !maRole {
			continue
		}
		znalezione = append(znalezione, doc)
		ids = append(ids, doc.DocID)
	}
	sort.Strings(ids)

	odp := "Brak wynikow."
	if len(znalezione) > 0 {
		odp = znalezione[0].Tresc
		m.cacheOdpowiedzi[kluczCache] = odp
		m.cacheZrodla[kluczCache] = ids
	}

	m.audyt.Dopisz(WpisAudytowy{
		CzasUTC:              teraz.UTC().Format(time.RFC3339),
		Zdarzenie:            "ZAPYTANIE_RAG",
		UserID:               userID,
		TenantID:             tenantID,
		Role:                 role,
		ModelDigest:          modelDigest,
		AdapterID:            adapterID,
		FragmentyIDs:         ids,
		OdpowiedzZamaskowana: odp,
	})
	return znalezione, odp
}

// UsunDokument realizuje prawo do usuniecia: usuwa rekord z indeksu wektorowego, FTS,
// tabeli hashy i cache zapytan, a w logu audytowym dopisuje zdarzenie usuniecia bez tresci dokumentu.
func (m *MagazynWiedzyRODO) UsunDokument(docID, ktoUsunal, tenantID string, teraz time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.indeksWektorowy[docID]; !ok {
		return errors.New("dokument nie istnieje")
	}
	delete(m.indeksWektorowy, docID)
	delete(m.hashTresci, docID)
	m.usunZFTSTylko(docID)
	m.uniewaznijCacheDlaDokumentu(docID)

	m.audyt.Dopisz(WpisAudytowy{
		CzasUTC:              teraz.UTC().Format(time.RFC3339),
		Zdarzenie:            "USUNIECIE_DOKUMENTU",
		UserID:               ktoUsunal,
		TenantID:             tenantID,
		Role:                 []string{"admin_rodo"},
		FragmentyIDs:         []string{docID},
		OdpowiedzZamaskowana: "USUNIETO_Z_INDEKSU_FTS_I_CACHE",
	})
	return nil
}

func main() {
	vault := NowyPIIVault("hr_rodo", "audytor_pii")
	audyt := &LogAudytowy{}
	mag := NowyMagazynWiedzyRODO(vault, audyt)

	status := mag.IndeksujDokument(DokumentFirmowy{
		DocID:    "UMOWA-001",
		TenantID: "alfa",
		Role:     []string{"pracownik", "hr_rodo"},
		Tresc:    "Kontrakt z firma NIP 123-456-32-18, opiekun jan.nowak@alfa.example, PESEL 90010100122.",
	})
	fmt.Println("Indeksacja:", status)

	teraz := time.Now().UTC()
	_, odp := mag.SzukajFTS("anna", "alfa", []string{"pracownik"}, "kontrakt", "sha256:7485fe6f", "brak", teraz)
	fmt.Println("Odpowiedz (pracownik — zamaskowana):", odp)
	odtworzona, ok := vault.Odtworz(odp, []string{"hr_rodo"})
	fmt.Printf("Odpowiedz (hr_rodo — odtworzona=%v): %s\n", ok, odtworzona)
	fmt.Println("Weryfikacja lancucha audytowego:", audyt.ZweryfikujLancuch())
}
```

```go
// plik: 03-pii-audyt-usuniecie/main_test.go
package main

import (
	"strings"
	"testing"
	"time"
)

func TestWalidatorySumKontrolnychPII(t *testing.T) {
	// Zmyslone dane testowe z poprawnymi sumami kontrolnymi.
	if !PoprawnyPESEL("90010100122") {
		t.Fatal("poprawny testowy PESEL odrzucony")
	}
	if PoprawnyPESEL("90010100123") {
		t.Fatal("PESEL z bledna cyfra kontrolna przeszedl walidacje")
	}
	if !PoprawnyNIP("123-456-32-18") {
		t.Fatal("poprawny testowy NIP odrzucony")
	}
	if PoprawnyNIP("123-456-32-19") {
		t.Fatal("NIP z bledna suma kontrolna przeszedl walidacje")
	}
	if !PoprawnaKartaLuhn("4532 0151 1283 0366") {
		t.Fatal("poprawny testowy numer karty (Luhn) odrzucony")
	}
	if PoprawnaKartaLuhn("4532 0151 1283 0367") {
		t.Fatal("bledny numer karty przeszedl algorytm Luhna")
	}
	if !PoprawnyPolskiIBAN("PL61 1090 1014 0000 0712 1981 2874") {
		t.Fatal("poprawny testowy polski IBAN (mod 97) odrzucony")
	}
	if PoprawnyPolskiIBAN("PL62 1090 1014 0000 0712 1981 2874") {
		t.Fatal("bledny polski IBAN przeszedl walidacje mod 97")
	}
}

func TestMaskowaniePIINieNiszczyZwyklychNumerowZamowien(t *testing.T) {
	v := NowyPIIVault("hr_rodo")
	wejscie := "Zamowienie 99999999991 (11 cyfr, ale nie PESEL) dla PESEL 90010100122 i NIP 123-456-32-18, konto PL61 1090 1014 0000 0712 1981 2874, mail jan@alfa.example."
	out := v.Zanonimizuj(wejscie)

	if !strings.Contains(out, "99999999991") {
		t.Fatalf("falszywy alarm: zamaskowano zwykly numer zamowienia: %s", out)
	}
	for _, zakazany := range []string{"90010100122", "123-456-32-18", "1090 1014", "jan@alfa.example"} {
		if strings.Contains(out, zakazany) {
			t.Fatalf("WYCIEK PII: w zamaskowanym tekscie pozostalo %q: %s", zakazany, out)
		}
	}
}

func TestOdtwarzaniePIITylkoDlaUprawnionychRol(t *testing.T) {
	v := NowyPIIVault("hr_rodo", "audytor_pii")
	zamaskowany := v.Zanonimizuj("PESEL 90010100122, email anna@alfa.example")

	// Zwykly pracownik nie moze odtworzyc PII.
	dlaPracownika, ok := v.Odtworz(zamaskowany, []string{"pracownik"})
	if ok || strings.Contains(dlaPracownika, "90010100122") {
		t.Fatalf("nieuprawniona rola odtworzyla PII: ok=%v, tekst=%s", ok, dlaPracownika)
	}

	// Rola hr_rodo odtwarza oryginal.
	dlaHR, ok := v.Odtworz(zamaskowany, []string{"pracownik", "hr_rodo"})
	if !ok || !strings.Contains(dlaHR, "90010100122") || !strings.Contains(dlaHR, "anna@alfa.example") {
		t.Fatalf("uprawniona rola hr_rodo nie odtworzyla PII: ok=%v, tekst=%s", ok, dlaHR)
	}
}

func TestDeterministyczneTokenyDlaPowtarzajacegoSiePII(t *testing.T) {
	v := NowyPIIVault("hr_rodo")
	out := v.Zanonimizuj("Nadawca: jan@alfa.example. Kopia do: jan@alfa.example.")
	if strings.Count(out, "<PII_EMAIL_1>") != 2 {
		t.Fatalf("ten sam email powinien otrzymac ten sam token w obu miejscach: %s", out)
	}
}

func TestLogAudytowyWykrywaRecznaModyfikacjeIUsuniecie(t *testing.T) {
	log := &LogAudytowy{}
	log.Dopisz(WpisAudytowy{CzasUTC: "2026-12-29T10:00:00Z", Zdarzenie: "ZAPYTANIE_RAG", UserID: "jan", TenantID: "alfa", ModelDigest: "sha256:abc", OdpowiedzZamaskowana: "OK [1]"})
	log.Dopisz(WpisAudytowy{CzasUTC: "2026-12-29T10:01:00Z", Zdarzenie: "ZAPYTANIE_RAG", UserID: "anna", TenantID: "alfa", ModelDigest: "sha256:abc", OdpowiedzZamaskowana: "OK [2]"})

	if err := log.ZweryfikujLancuch(); err != nil {
		t.Fatalf("poprawny lancuch nie przeszedl weryfikacji: %v", err)
	}

	// Atakujacy zmienia odpowiedz w pierwszym wpisie.
	log.wpisy[0].OdpowiedzZamaskowana = "ZMIENIONA_TRESC"
	if err := log.ZweryfikujLancuch(); err == nil {
		t.Fatal("weryfikator nie wykryl recznej modyfikacji wpisu w logu audytowym!")
	}
}

func TestLogAudytowyWykrywaPodmianePoprzedniegoHasha(t *testing.T) {
	log := &LogAudytowy{}
	log.Dopisz(WpisAudytowy{CzasUTC: "2026-12-29T10:00:00Z", UserID: "jan", OdpowiedzZamaskowana: "A"})
	log.Dopisz(WpisAudytowy{CzasUTC: "2026-12-29T10:01:00Z", UserID: "anna", OdpowiedzZamaskowana: "B"})

	// Atakujacy usuwa pierwszy wpis i przelicza tylko hash drugiego bez zachowania genesis.
	log.wpisy = log.wpisy[1:]
	if err := log.ZweryfikujLancuch(); err == nil {
		t.Fatal("weryfikator nie wykryl usuniecia wpisu z poczatku logu!")
	}
}

func TestIdempotentnaReindeksacjaPrzyrostowaPoSHA256(t *testing.T) {
	mag := NowyMagazynWiedzyRODO(NowyPIIVault("hr_rodo"), &LogAudytowy{})
	doc := DokumentFirmowy{
		DocID: "POL-1", TenantID: "alfa", Role: []string{"pracownik"},
		Tresc: "Regulamin zdalnej pracy: 2 dni w tygodniu.",
	}

	if s := mag.IndeksujDokument(doc); s != "dodano" {
		t.Fatalf("pierwsza indeksacja: oczekiwano dodano, bylo %s", s)
	}
	if s := mag.IndeksujDokument(doc); s != "pominieto" {
		t.Fatalf("ponowna indeksacja bez zmian powinna zwrocic pominieto, bylo %s", s)
	}

	doc.Tresc = "Regulamin zdalnej pracy: 3 dni w tygodniu."
	if s := mag.IndeksujDokument(doc); s != "zaktualizowano" {
		t.Fatalf("zmieniona tresc powinna zwrocic zaktualizowano, bylo %s", s)
	}
}

func TestPrawoDoUsunieciaCzysciIndeksFTSICacheBezUszkodzeniaAudytu(t *testing.T) {
	vault := NowyPIIVault("hr_rodo")
	audyt := &LogAudytowy{}
	mag := NowyMagazynWiedzyRODO(vault, audyt)
	teraz := time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)

	mag.IndeksujDokument(DokumentFirmowy{
		DocID: "KANDYDAT-77", TenantID: "alfa", Role: []string{"hr_rodo"},
		Tresc: "Aplikacja kandydata z unikalnym kodem KANDYDAT77, PESEL 90010100122.",
	})

	// Pierwsze zapytanie trafia do indeksu i wypelnia cache.
	znalezione, odp := mag.SzukajFTS("rekruter", "alfa", []string{"hr_rodo"}, "kandydat77", "sha256:7485fe6f", "lora-v1", teraz)
	if len(znalezione) != 1 || strings.Contains(odp, "90010100122") {
		t.Fatalf("niepoprawny wynik przed usunieciem: len=%d, odp=%s", len(znalezione), odp)
	}

	// Wykonujemy prawo do usuniecia (RODO art. 17 — mechanizm techniczny).
	if err := mag.UsunDokument("KANDYDAT-77", "admin.rodo", "alfa", teraz.Add(time.Minute)); err != nil {
		t.Fatalf("UsunDokument: %v", err)
	}

	// Zapytanie po usunieciu nie moze zwrocic dokumentu ani z indeksu, ani z cache!
	poUsunieciu, odpPo := mag.SzukajFTS("rekruter", "alfa", []string{"hr_rodo"}, "kandydat77", "sha256:7485fe6f", "lora-v1", teraz.Add(2*time.Minute))
	if len(poUsunieciu) != 0 || odpPo != "Brak wynikow." {
		t.Fatalf("dokument nadal wraca po usunieciu (indeks lub cache): len=%d, odp=%q", len(poUsunieciu), odpPo)
	}

	// Log audytowy nadal jest spojny i zawiera 0 surowych danych PII.
	if err := audyt.ZweryfikujLancuch(); err != nil {
		t.Fatalf("lancuch audytowy uszkodzony po usunieciu dokumentu: %v", err)
	}
	for _, w := range audyt.wpisy {
		if strings.Contains(w.OdpowiedzZamaskowana, "90010100122") {
			t.Fatalf("WYCIEK PII w logu audytowym: %+v", w)
		}
	}
}

func TestIzolacjaNajemcowIRolWMagazynieRODO(t *testing.T) {
	mag := NowyMagazynWiedzyRODO(NowyPIIVault("hr_rodo"), &LogAudytowy{})
	teraz := time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)

	mag.IndeksujDokument(DokumentFirmowy{
		DocID: "TAJNE-ALFA", TenantID: "alfa", Role: []string{"zarzad"},
		Tresc: "Tajny raport finansowy kwartalny.",
	})

	// Pracownik firmy beta nie moze zobaczyc dokumentu firmy alfa nawet z rola zarzad.
	wBeta, _ := mag.SzukajFTS("prezes.beta", "beta", []string{"zarzad"}, "raport", "sha256:7485fe6f", "brak", teraz)
	if len(wBeta) != 0 {
		t.Fatalf("wyciek miedzy najemcami: %+v", wBeta)
	}

	// Zwykly pracownik firmy alfa nie moze zobaczyc dokumentu zarzadu.
	wAlfa, _ := mag.SzukajFTS("jan.alfa", "alfa", []string{"pracownik"}, "raport", "sha256:7485fe6f", "brak", teraz)
	if len(wAlfa) != 0 {
		t.Fatalf("wyciek miedzy rolami: %+v", wAlfa)
	}
}

func TestAktualizacjaDokumentuUniewazniaStaryCache(t *testing.T) {
	mag := NowyMagazynWiedzyRODO(NowyPIIVault("hr_rodo"), &LogAudytowy{})
	teraz := time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)

	mag.IndeksujDokument(DokumentFirmowy{
		DocID: "LIM-1", TenantID: "alfa", Role: []string{"pracownik"},
		Tresc: "Limit delegacji wynosi 1000 PLN.",
	})
	_, przed := mag.SzukajFTS("jan", "alfa", []string{"pracownik"}, "delegacji", "sha256:7485fe6f", "brak", teraz)
	if !strings.Contains(przed, "1000 PLN") {
		t.Fatalf("oczekiwano 1000 PLN przed aktualizacja, otrzymano %q", przed)
	}

	// Aktualizacja dokumentu musi uniewaznic wpis w cache.
	mag.IndeksujDokument(DokumentFirmowy{
		DocID: "LIM-1", TenantID: "alfa", Role: []string{"pracownik"},
		Tresc: "Limit delegacji wynosi 1500 PLN.",
	})
	_, po := mag.SzukajFTS("jan", "alfa", []string{"pracownik"}, "delegacji", "sha256:7485fe6f", "brak", teraz.Add(time.Minute))
	if !strings.Contains(po, "1500 PLN") {
		t.Fatalf("cache nie zostal uniewazniony po aktualizacji dokumentu: %q", po)
	}
}

func TestUsuniecieNieistniejacegoDokumentuZwracaBlad(t *testing.T) {
	mag := NowyMagazynWiedzyRODO(NowyPIIVault("hr_rodo"), &LogAudytowy{})
	if err := mag.UsunDokument("BRAK-404", "admin", "alfa", time.Now().UTC()); err == nil {
		t.Fatal("usuniecie nieistniejacego dokumentu powinno zwrocic blad")
	}
}
```

</details>

Uruchomienie z katalogu `13-bezpieczenstwo-wiedzy-firmowej/code/03-pii-audyt-usuniecie/` (w `nix-shell ../../shell.nix`):

```console
go vet ./... && go test -v ./... && go run .
```

```text
# Przykładowe wyjście (Apple M4 Pro, go 1.27.4, darwin/arm64)
=== RUN   TestWalidatorySumKontrolnychPII
--- PASS: TestWalidatorySumKontrolnychPII (0.00s)
=== RUN   TestMaskowaniePIINieNiszczyZwyklychNumerowZamowien
--- PASS: TestMaskowaniePIINieNiszczyZwyklychNumerowZamowien (0.00s)
=== RUN   TestOdtwarzaniePIITylkoDlaUprawnionychRol
--- PASS: TestOdtwarzaniePIITylkoDlaUprawnionychRol (0.00s)
=== RUN   TestDeterministyczneTokenyDlaPowtarzajacegoSiePII
--- PASS: TestDeterministyczneTokenyDlaPowtarzajacegoSiePII (0.00s)
=== RUN   TestLogAudytowyWykrywaRecznaModyfikacjeIUsuniecie
--- PASS: TestLogAudytowyWykrywaRecznaModyfikacjeIUsuniecie (0.00s)
=== RUN   TestLogAudytowyWykrywaPodmianePoprzedniegoHasha
--- PASS: TestLogAudytowyWykrywaPodmianePoprzedniegoHasha (0.00s)
=== RUN   TestIdempotentnaReindeksacjaPrzyrostowaPoSHA256
--- PASS: TestIdempotentnaReindeksacjaPrzyrostowaPoSHA256 (0.00s)
=== RUN   TestPrawoDoUsunieciaCzysciIndeksFTSICacheBezUszkodzeniaAudytu
--- PASS: TestPrawoDoUsunieciaCzysciIndeksFTSICacheBezUszkodzeniaAudytu (0.00s)
=== RUN   TestIzolacjaNajemcowIRolWMagazynieRODO
--- PASS: TestIzolacjaNajemcowIRolWMagazynieRODO (0.00s)
=== RUN   TestAktualizacjaDokumentuUniewazniaStaryCache
--- PASS: TestAktualizacjaDokumentuUniewazniaStaryCache (0.00s)
=== RUN   TestUsuniecieNieistniejacegoDokumentuZwracaBlad
--- PASS: TestUsuniecieNieistniejacegoDokumentuZwracaBlad (0.00s)
PASS
ok  	pii_audyt_usuniecie	0.220s
Indeksacja: dodano
Odpowiedz (pracownik — zamaskowana): Kontrakt z firma NIP <PII_NIP_1>, opiekun <PII_EMAIL_1>, PESEL <PII_PESEL_1>.
Odpowiedz (hr_rodo — odtworzona=true): Kontrakt z firma NIP 123-456-32-18, opiekun jan.nowak@alfa.example, PESEL 90010100122.
Weryfikacja lancucha audytowego: <nil>
```

Obie kluczowe warstwy ochronne przeszły weryfikację mutacyjną: wyłączenie maskowania przed indeksacją (`zamaskowany.Tresc = doc.Tresc`) natychmiast zatrzymało `TestPrawoDoUsunieciaCzysciIndeksFTSICacheBezUszkodzeniaAudytu`, a wyłączenie sprawdzania skrótu w `ZweryfikujLancuch` zatrzymało `TestLogAudytowyWykrywaRecznaModyfikacjeIUsuniecie`. Pełne logi znajdziesz w [dzienniku weryfikacji](weryfikacja/03-pii-vault-audyt-i-prawo-do-usuniecia.md).

## Ćwiczenia

1. **Test mutacyjny pamięci podręcznej:** W funkcji `UsunDokument` w `code/03-pii-audyt-usuniecie/main.go` zakomentuj na chwilę wywołanie `m.uniewaznijCacheDlaDokumentu(docID)` i uruchom `go test -v ./...`. Który test wykrywa ten błąd i dlaczego w produkcji takie przeoczenie bywa trudne do zauważenia ręcznie? Po obserwacji odkomentuj linię.
2. **Kolejność detektorów PII:** Zmień kolejność w `PIIVault.Zanonimizuj` tak, aby `rePESEL` uruchamiał się przed `reKarta`, a następnie dodaj w teście 16-cyfrowy numer karty bez spacji (`4532015112830366`) i sprawdź, czy zachowanie ulegnie zmianie (i dlaczego granice słowa `\b` w wyrażeniu regularnym ratują ciągły numer, ale nie ratują numeru ze spacjami lub myślnikami, gdyby któryś z bloków miał 11 cyfr).

<details>
<summary>Rozwiązania referencyjne</summary>

1. Zakomentowanie `m.uniewaznijCacheDlaDokumentu(docID)` natychmiast powoduje porażkę `TestPrawoDoUsunieciaCzysciIndeksFTSICacheBezUszkodzeniaAudytu`: mimo że indeks wektorowy i FTS zostały wyczyszczone, drugie zapytanie trafia w `m.cacheOdpowiedzi[kluczCache]` i nadal zwraca treść usuniętego dokumentu. Ręcznie łatwo to przeoczyć, bo test na nowym zapytaniu (spoza cache) zwróci „Brak wyników”, podczas gdy powtórzone zapytanie innego użytkownika dalej podaje skasowane dane.
2. Przy 16 cyfrach bez spacji `\b\d{11}\b` nie dopasowuje środka ciągu, bo po 11. cyfrze nie ma granicy słowa. Gdy jednak numer jest rozbity myślnikami lub spacjami (np. `123-456-32-18` wewnątrz dłuższego identyfikatora albo zblokowany numer konta), kolejność od najdłuższych identyfikatorów (IBAN → karta → PESEL → NIP → e-mail) gwarantuje, że krótszy wzorzec nie „zje” fragmentu dłuższego i nie zostawi nieczytelnego strzępka w tekście.

</details>

## Ściągawka

| Mechanizm | Co chroni | Koszt i ograniczenia |
|---|---|---|
| `PIIVault` (sumy kontrolne) | Indeks, cache i logi przed surowym PESEL/NIP/IBAN/kartą | < 0,3 ms; nie łapie imion/nazwisk bez warstwy NER |
| Role-gated `Odtworz()` | Wyświetlanie oryginałów tylko uprawnionym rolom (`hr_rodo`) | Wymaga bezpiecznego przechowywania mapy tokenów |
| `LogAudytowy` (SHA-256) | Integralność śladu audytowego (*append-only*) | W produkcji kotwicz dzienny skrót poza serwerem |
| `UsunDokument()` + SHA-256 | Pełne usunięcie z indeksu/FTS/cache + idempotentne aktualizacje | Wymaga mapy `cacheZrodla` łączącej klucz cache z `docID` |

## Podsumowanie

1. Maskowanie PII z matematycznymi sumami kontrolnymi (mod 97, Luhn, PESEL, NIP mod 11) eliminuje fałszywe alarmy na zwykłych numerach zamówień, a uruchamianie go przed indeksowaniem chroni indeks, cache i logi naraz.
2. Odtwarzanie tokenów PII musi być warunkowane rolą użytkownika (*role-gated unmasking*), dzięki czemu ta sama baza wiedzy obsługuje zarówno zwykłych pracowników, jak i dział kadr.
3. Łańcuch skrótów SHA-256 w logu *append-only* pozwala błyskawicznie wykryć każdą ręczną zmianę lub usunięcie wpisu audytowego.
4. Prawo do usunięcia nie kłóci się z niezmiennym logiem audytowym pod warunkiem, że log nie przechowuje surowego PII ani treści dokumentu, a usunięcie czyści indeks wektorowy, FTS oraz wszystkie wpisy cache powiązane z danym `docID`.

---

**Poprzednia lekcja:** [2. Weryfikacja cytowań, lokalny sędzia i wersjonowanie dokumentów](02-weryfikacja-cytowan-sedzia-i-wersje.md) · **Następna lekcja:** [4. MLS (klauzule tajności), szyfrowanie AES-256-GCM i Crypto-Shredding](04-mls-klauzule-tajnosci-szyfrowanie-i-crypto-shredding.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
