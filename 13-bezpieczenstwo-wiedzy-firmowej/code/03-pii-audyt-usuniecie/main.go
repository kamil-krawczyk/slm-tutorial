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
