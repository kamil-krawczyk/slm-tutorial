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
