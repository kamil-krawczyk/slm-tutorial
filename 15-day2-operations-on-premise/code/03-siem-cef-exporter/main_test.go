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
