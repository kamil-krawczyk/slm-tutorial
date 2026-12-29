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
