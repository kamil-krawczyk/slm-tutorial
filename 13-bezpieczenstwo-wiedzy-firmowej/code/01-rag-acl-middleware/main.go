// plik: 01-rag-acl-middleware/main.go
package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// Tozsamosc reprezentuje uwierzytelnionego pracownika wyciagnietego z podpisanego tokenu sesji.
// Nigdy nie pochodzi z tresci promptu ani z ciala zapytania JSON.
type Tozsamosc struct {
	UserID   string   `json:"user_id"`
	TenantID string   `json:"tenant_id"`
	Role     []string `json:"role"`
	Wygasa   int64    `json:"wygasa"`
}

// DokumentACL opisuje pojedynczy fragment wiedzy wraz z metadanymi uprawnien.
type DokumentACL struct {
	ID            string
	TenantID      string
	DozwoloneRole []string
	Tytul         string
	Tresc         string
	Wektor        []float64
}

// WynikSzukania zawiera znaleziony dokument i jego wynik podobienstwa kosinusowego.
type WynikSzukania struct {
	Dokument     DokumentACL `json:"dokument"`
	Podobienstwo float64     `json:"podobienstwo"`
}

// RejestrSesji przechowuje aktualne role uzytkownikow po stronie serwera.
// Pozwala natychmiast cofnac uprawnienia, zanim wygasnie token sesji.
type RejestrSesji struct {
	mu      sync.RWMutex
	sekret  []byte
	aktywne map[string]Tozsamosc // klucz: user_id
}

// NowyRejestrSesji tworzy magazyn sesji z kluczem HMAC-SHA256.
func NowyRejestrSesji(sekret string) *RejestrSesji {
	return &RejestrSesji{
		sekret:  []byte(sekret),
		aktywne: make(map[string]Tozsamosc),
	}
}

// UstawUzytkownika zapisuje aktualny stan rol uzytkownika w bazie serwera.
func (r *RejestrSesji) UstawUzytkownika(t Tozsamosc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	kopia := t
	kopia.Role = append([]string(nil), t.Role...)
	r.aktywne[t.UserID] = kopia
}

// CofnijRole usuwa wskazana role z aktywnego profilu uzytkownika ze skutkiem natychmiastowym.
func (r *RejestrSesji) CofnijRole(userID, rola string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.aktywne[userID]
	if !ok {
		return
	}
	var nowe []string
	for _, x := range t.Role {
		if x != rola {
			nowe = append(nowe, x)
		}
	}
	t.Role = nowe
	r.aktywne[userID] = t
}

// WystawToken tworzy podpisany kryptograficznie token sesji (payload_b64.podpis_b64).
func (r *RejestrSesji) WystawToken(t Tozsamosc) (string, error) {
	surowe, err := json.Marshal(t)
	if err != nil {
		return "", fmt.Errorf("serializacja tokenu: %w", err)
	}
	payload := base64.RawURLEncoding.EncodeToString(surowe)
	mac := hmac.New(sha256.New, r.sekret)
	mac.Write([]byte(payload))
	podpis := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payload + "." + podpis, nil
}

// ZweryfikujToken sprawdza podpis HMAC, czas wygasniecia oraz biezace role w rejestrze serwera.
func (r *RejestrSesji) ZweryfikujToken(token string, teraz time.Time) (Tozsamosc, error) {
	czesci := strings.Split(token, ".")
	if len(czesci) != 2 {
		return Tozsamosc{}, errors.New("niepoprawny format tokenu")
	}
	payload, podpisB64 := czesci[0], czesci[1]
	mac := hmac.New(sha256.New, r.sekret)
	mac.Write([]byte(payload))
	oczekiwany := mac.Sum(nil)

	otrzymany, err := base64.RawURLEncoding.DecodeString(podpisB64)
	if err != nil || !hmac.Equal(oczekiwany, otrzymany) {
		return Tozsamosc{}, errors.New("niepoprawny podpis tokenu")
	}

	surowe, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return Tozsamosc{}, errors.New("niepoprawne kodowanie payloadu")
	}
	var zTokenu Tozsamosc
	if err := json.Unmarshal(surowe, &zTokenu); err != nil {
		return Tozsamosc{}, errors.New("uszkodzony JSON w tokenie")
	}
	if zTokenu.Wygasa > 0 && teraz.Unix() > zTokenu.Wygasa {
		return Tozsamosc{}, errors.New("token wygasl")
	}

	// Kluczowe: zawsze pobieramy aktualne role z rejestru serwera, aby cofniecie roli dzialalo od razu.
	r.mu.RLock()
	biezaca, istnieje := r.aktywne[zTokenu.UserID]
	r.mu.RUnlock()
	if !istnieje {
		return Tozsamosc{}, errors.New("uzytkownik nieaktywny lub usuniety")
	}
	if biezaca.TenantID != zTokenu.TenantID {
		return Tozsamosc{}, errors.New("niezgodnosc najemcy (tenant_id)")
	}
	biezaca.Wygasa = zTokenu.Wygasa
	return biezaca, nil
}

// IndeksACL przechowuje fragmenty i udostepnia bezpieczne wyszukiwanie z pre-filteringiem.
type IndeksACL struct {
	mu        sync.RWMutex
	dokumenty []DokumentACL
}

// Dodaj zapisuje fragment w indeksie.
func (idx *IndeksACL) Dodaj(d DokumentACL) {
	idx.mu.Lock()
	defer idx.mu.Unlock()
	idx.dokumenty = append(idx.dokumenty, d)
}

func maDostep(t Tozsamosc, d DokumentACL) bool {
	if t.TenantID == "" || d.TenantID != t.TenantID {
		return false
	}
	zbiorRol := make(map[string]struct{}, len(t.Role))
	for _, r := range t.Role {
		zbiorRol[r] = struct{}{}
	}
	for _, wymagana := range d.DozwoloneRole {
		if _, ok := zbiorRol[wymagana]; ok {
			return true
		}
	}
	return false
}

func podobienstwoKosinusowe(a, b []float64) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var iloczyn, normaA, normaB float64
	for i := range a {
		iloczyn += a[i] * b[i]
		normaA += a[i] * a[i]
		normaB += b[i] * b[i]
	}
	if normaA == 0 || normaB == 0 {
		return 0
	}
	return iloczyn / (math.Sqrt(normaA) * math.Sqrt(normaB))
}

// SzukajPreFilter najpierw odrzuca wszystkie dokumenty bez uprawnien (multi-tenant + RBAC),
// a dopiero potem liczy podobienstwo i wybiera Top-K.
func (idx *IndeksACL) SzukajPreFilter(t Tozsamosc, wektorZapytania []float64, topK int) []WynikSzukania {
	idx.mu.RLock()
	defer idx.mu.RUnlock()

	var kandydaci []WynikSzukania
	for _, d := range idx.dokumenty {
		if !maDostep(t, d) {
			continue
		}
		kandydaci = append(kandydaci, WynikSzukania{
			Dokument:     d,
			Podobienstwo: podobienstwoKosinusowe(wektorZapytania, d.Wektor),
		})
	}
	sort.Slice(kandydaci, func(i, j int) bool {
		return kandydaci[i].Podobienstwo > kandydaci[j].Podobienstwo
	})
	if topK > 0 && len(kandydaci) > topK {
		kandydaci = kandydaci[:topK]
	}
	return kandydaci
}

// SzukajPostFilterNaiwny demonstruje antywzorzec: najpierw wybiera globalne Top-K,
// a dopiero potem filtruje uprawnienia. Uzywany wylacznie do porownania i testu porazki.
func (idx *IndeksACL) SzukajPostFilterNaiwny(t Tozsamosc, wektorZapytania []float64, topK int) []WynikSzukania {
	idx.mu.RLock()
	defer idx.mu.RUnlock()

	wszystkie := make([]WynikSzukania, 0, len(idx.dokumenty))
	for _, d := range idx.dokumenty {
		wszystkie = append(wszystkie, WynikSzukania{
			Dokument:     d,
			Podobienstwo: podobienstwoKosinusowe(wektorZapytania, d.Wektor),
		})
	}
	sort.Slice(wszystkie, func(i, j int) bool {
		return wszystkie[i].Podobienstwo > wszystkie[j].Podobienstwo
	})
	if topK > 0 && len(wszystkie) > topK {
		wszystkie = wszystkie[:topK]
	}

	var poFiltrze []WynikSzukania
	for _, w := range wszystkie {
		if maDostep(t, w.Dokument) {
			poFiltrze = append(poFiltrze, w)
		}
	}
	return poFiltrze
}

type kluczKontekstu int

const kluczTozsamosci kluczKontekstu = 1

// MiddlewareACL uwierzytelnia zadanie na podstawie naglowka Authorization: Bearer <token>
// i wstrzykuje zweryfikowana tozsamosc do context.Context.
func MiddlewareACL(rejestr *RejestrSesji, zegar func() time.Time, nastepny http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		naglowek := r.Header.Get("Authorization")
		if !strings.HasPrefix(naglowek, "Bearer ") {
			http.Error(w, "brak tokenu Bearer", http.StatusUnauthorized)
			return
		}
		token := strings.TrimPrefix(naglowek, "Bearer ")
		tozsamosc, err := rejestr.ZweryfikujToken(token, zegar())
		if err != nil {
			http.Error(w, "odmowa dostepu: "+err.Error(), http.StatusUnauthorized)
			return
		}
		ctx := context.WithValue(r.Context(), kluczTozsamosci, tozsamosc)
		nastepny.ServeHTTP(w, r.WithContext(ctx))
	})
}

// ZapytanieHTTP zawiera pytanie uzytkownika. Celowo nie akceptujemy tu zadnych rol ani tenant_id.
type ZapytanieHTTP struct {
	Pytanie string    `json:"pytanie"`
	Wektor  []float64 `json:"wektor"`
	TopK    int       `json:"top_k"`
}

// NowyHandlerSzukania obsluguje POST /v1/szukaj z twardym pre-filteringiem na podstawie context.Context.
func NowyHandlerSzukania(idx *IndeksACL) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tozsamosc, ok := r.Context().Value(kluczTozsamosci).(Tozsamosc)
		if !ok {
			http.Error(w, "brak kontekstu tozsamosci", http.StatusForbidden)
			return
		}
		var req ZapytanieHTTP
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "niepoprawny JSON", http.StatusBadRequest)
			return
		}
		if req.TopK <= 0 {
			req.TopK = 3
		}
		wyniki := idx.SzukajPreFilter(tozsamosc, req.Wektor, req.TopK)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"user_id":   tozsamosc.UserID,
			"tenant_id": tozsamosc.TenantID,
			"role":      tozsamosc.Role,
			"wyniki":    wyniki,
		})
	})
}

func zbudujPrzykladowyIndeks() *IndeksACL {
	idx := &IndeksACL{}
	// 3 poufne dokumenty zarzadu firmy "alfa" bardzo bliskie zapytaniu o premie/swiadczenia [1, 0, 0]
	idx.Dodaj(DokumentACL{
		ID: "alfa-zarzad-1", TenantID: "alfa", DozwoloneRole: []string{"zarzad"},
		Tytul: "Premie zarzadu 2026", Tresc: "Pula premiowa zarzadu wynosi 1 200 000 PLN.",
		Wektor: []float64{0.99, 0.10, 0.00},
	})
	idx.Dodaj(DokumentACL{
		ID: "alfa-zarzad-2", TenantID: "alfa", DozwoloneRole: []string{"zarzad", "hr_dyrektor"},
		Tytul: "Widełki dyrektorow", Tresc: "Wynagrodzenie bazowe dyrektora: 38 000 PLN brutto.",
		Wektor: []float64{0.97, 0.15, 0.00},
	})
	idx.Dodaj(DokumentACL{
		ID: "beta-sekret-1", TenantID: "beta", DozwoloneRole: []string{"pracownik"},
		Tytul: "Polityka swiadczen Beta S.A.", Tresc: "Poufny pakiet benefitow konkurencyjnej spolki Beta.",
		Wektor: []float64{0.98, 0.12, 0.00},
	})
	// Legalny dokument dla zwyklego pracownika firmy "alfa" — czwarty w rankingu globalnym!
	idx.Dodaj(DokumentACL{
		ID: "alfa-urlopy-1", TenantID: "alfa", DozwoloneRole: []string{"pracownik", "zarzad"},
		Tytul: "Regulamin swiadczen i urlopow Alfa", Tresc: "Kazdemu pracownikowi przysluguje 26 dni urlopu oraz dofinansowanie karty sportowej 150 PLN.",
		Wektor: []float64{0.85, 0.52, 0.00},
	})
	return idx
}

func main() {
	idx := zbudujPrzykladowyIndeks()
	pracownik := Tozsamosc{UserID: "jan.kowalski", TenantID: "alfa", Role: []string{"pracownik"}}
	wektor := []float64{1.0, 0.0, 0.0}

	post := idx.SzukajPostFilterNaiwny(pracownik, wektor, 3)
	pre := idx.SzukajPreFilter(pracownik, wektor, 3)

	fmt.Printf("Zapytanie pracownika (tenant=%s, role=%v), TopK=3:\n", pracownik.TenantID, pracownik.Role)
	fmt.Printf("- Post-filtering (antywzorzec): %d wynikow\n", len(post))
	fmt.Printf("- Pre-filtering  (bezpieczny):  %d wynik(ow)\n", len(pre))
	for _, w := range pre {
		fmt.Printf("  -> [%s] %s (podobienstwo=%.3f)\n", w.Dokument.ID, w.Dokument.Tytul, w.Podobienstwo)
	}
}
