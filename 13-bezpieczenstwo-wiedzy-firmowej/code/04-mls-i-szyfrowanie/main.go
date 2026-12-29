// plik: 04-mls-i-szyfrowanie/main.go
package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
)

// KlauzulaTajnosci reprezentuje hierarchiczny poziom klasyfikacji informacji (MLS).
type KlauzulaTajnosci int

const (
	Jawne KlauzulaTajnosci = iota
	Zastrzezone
	Poufne
	Tajne
)

func (k KlauzulaTajnosci) String() string {
	switch k {
	case Jawne:
		return "JAWNE"
	case Zastrzezone:
		return "ZASTRZEZONE"
	case Poufne:
		return "POUFNE"
	case Tajne:
		return "TAJNE"
	default:
		return "NIEZNANA"
	}
}

// PoswiadczenieMLS opisuje poziom klauzuli oraz zbior kompartmentow (need-to-know).
type PoswiadczenieMLS struct {
	Uzytkownik   string
	Klauzula     KlauzulaTajnosci
	Kompartmenty map[string]bool
}

// EtykietaMLS definiuje wymagania bezpieczenstwa dokumentu, indeksu RAG lub adaptera LoRA.
type EtykietaMLS struct {
	Klauzula     KlauzulaTajnosci
	Kompartmenty []string
}

// MozeCzytac egzekwuje zasade Bell-LaPadula "No Read Up" oraz pelne dopasowanie kompartmentow.
func MozeCzytac(p PoswiadczenieMLS, e EtykietaMLS) bool {
	if p.Klauzula < e.Klauzula {
		return false
	}
	for _, komp := range e.Kompartmenty {
		if !p.Kompartmenty[komp] {
			return false
		}
	}
	return true
}

// MozeZapisac egzekwuje zasade Bell-LaPadula "No Write Down" (zakaz deklasyfikacji w dol).
func MozeZapisac(p PoswiadczenieMLS, cel EtykietaMLS) bool {
	return p.Klauzula <= cel.Klauzula
}

// WyliczHighWatermark zwraca wynikowa klauzule artefaktu AI (indeksu RAG, KV Cache lub LoRA)
// po przetworzeniu listy dokumentow: wystarczy 1 dokument Tajny, by caly artefakt byl Tajny.
func WyliczHighWatermark(dokumenty []EtykietaMLS) EtykietaMLS {
	if len(dokumenty) == 0 {
		return EtykietaMLS{Klauzula: Jawne}
	}
	maxKlauzula := Jawne
	kompZbior := make(map[string]bool)
	for _, d := range dokumenty {
		if d.Klauzula > maxKlauzula {
			maxKlauzula = d.Klauzula
		}
		for _, k := range d.Kompartmenty {
			kompZbior[k] = true
		}
	}
	komp := make([]string, 0, len(kompZbior))
	for k := range kompZbior {
		komp = append(komp, k)
	}
	sort.Strings(komp)
	return EtykietaMLS{Klauzula: maxKlauzula, Kompartmenty: komp}
}

// ZaszyfrowanyRekord przechowuje szyfrogram AES-256-GCM powiazany przez AAD z ID i klauzula.
type ZaszyfrowanyRekord struct {
	DocID      string
	Etykieta   EtykietaMLS
	Nonce      []byte
	Szyfrogram []byte
}

// EnklawaSzyfrowana zarzadza osobnymi kluczami DEK per klauzula (umozliwia crypto-shredding).
type EnklawaSzyfrowana struct {
	kluczeDEK map[KlauzulaTajnosci][]byte
	rekordy   map[string]ZaszyfrowanyRekord
}

// NowaEnklawaSzyfrowana generuje niezalezne 256-bitowe klucze AES-GCM dla kazdej klauzuli.
// W produkcji klucze DEK sa owiniete kluczem KEK przechowywanym w TPM 2.0 lub HSM.
func NowaEnklawaSzyfrowana() (*EnklawaSzyfrowana, error) {
	klucze := make(map[KlauzulaTajnosci][]byte, 4)
	for _, k := range []KlauzulaTajnosci{Jawne, Zastrzezone, Poufne, Tajne} {
		buf := make([]byte, 32)
		if _, err := io.ReadFull(rand.Reader, buf); err != nil {
			return nil, fmt.Errorf("blad generowania klucza DEK dla %s: %w", k, err)
		}
		klucze[k] = buf
	}
	return &EnklawaSzyfrowana{
		kluczeDEK: klucze,
		rekordy:   make(map[string]ZaszyfrowanyRekord),
	}, nil
}

func zbudujAAD(docID string, e EtykietaMLS) []byte {
	return []byte(fmt.Sprintf("%s|%s|%s", docID, e.Klauzula.String(), strings.Join(e.Kompartmenty, ",")))
}

// Zapisz szyfruje dokument kluczem wlasciwej klauzuli (z AAD chroniacym przed podmiana etykiety).
func (e *EnklawaSzyfrowana) Zapisz(docID string, etykieta EtykietaMLS, tresc []byte) error {
	klucz, ok := e.kluczeDEK[etykieta.Klauzula]
	if !ok || len(klucz) == 0 {
		return fmt.Errorf("brak aktywnego klucza DEK dla klauzuli %s (zniszczony?)", etykieta.Klauzula)
	}
	blok, err := aes.NewCipher(klucz)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(blok)
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return err
	}
	szyfrogram := gcm.Seal(nil, nonce, tresc, zbudujAAD(docID, etykieta))
	e.rekordy[docID] = ZaszyfrowanyRekord{
		DocID:      docID,
		Etykieta:   etykieta,
		Nonce:      nonce,
		Szyfrogram: szyfrogram,
	}
	return nil
}

// Odczytaj weryfikuje najpierw MLS (Bell-LaPadula), a nastepnie odszyfrowuje rekord AES-256-GCM.
func (e *EnklawaSzyfrowana) Odczytaj(p PoswiadczenieMLS, docID string) ([]byte, error) {
	rek, ok := e.rekordy[docID]
	if !ok {
		return nil, errors.New("nie znaleziono dokumentu")
	}
	if !MozeCzytac(p, rek.Etykieta) {
		return nil, fmt.Errorf(
			"ODMOWA_MLS: uzytkownik %s (%s) nie ma dostepu do %s (%s)",
			p.Uzytkownik, p.Klauzula, docID, rek.Etykieta.Klauzula,
		)
	}
	klucz, ok := e.kluczeDEK[rek.Etykieta.Klauzula]
	if !ok || len(klucz) == 0 {
		return nil, fmt.Errorf("CRYPTO_SHREDDED: klucz dla klauzuli %s zostal zniszczony", rek.Etykieta.Klauzula)
	}
	blok, err := aes.NewCipher(klucz)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(blok)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, rek.Nonce, rek.Szyfrogram, zbudujAAD(rek.DocID, rek.Etykieta))
}

// ZniszczKluczKlauzuli realizuje natychmiastowy crypto-shredding: zeruje bajty klucza DEK i usuwa go.
func (e *EnklawaSzyfrowana) ZniszczKluczKlauzuli(klauzula KlauzulaTajnosci) {
	if klucz, ok := e.kluczeDEK[klauzula]; ok {
		for i := range klucz {
			klucz[i] = 0
		}
		delete(e.kluczeDEK, klauzula)
	}
}

func main() {
	fmt.Println("Biblioteka MLS (Bell-LaPadula), High-Watermark, AES-256-GCM i Crypto-Shredding gotowa.")
}
