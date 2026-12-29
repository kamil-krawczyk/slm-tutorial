// plik: procesor-dokumentow/sovereign_mls_siem_test.go
package main

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestFlagowySovereignMLSNoReadUpIKompartmenty(t *testing.T) {
	komp := map[string]bool{"OPS": true}
	if !SprawdzDostepMLS(MLSPoufne, komp, MLSPoufne, []string{"OPS"}) {
		t.Fatalf("oczekiwano zgody MLS dla POUFNE/OPS")
	}
	if SprawdzDostepMLS(MLSPoufne, komp, MLSTajne, []string{"OPS"}) {
		t.Fatalf("No Read Up musi zablokowac TAJNE dla sesji POUFNE")
	}
	if SprawdzDostepMLS(MLSTajne, komp, MLSPoufne, []string{"CRYPTO"}) {
		t.Fatalf("brak kompartmentu CRYPTO musi zablokowac dostep")
	}
}

func TestFlagowySIEMCEFIBlokadaAirGapEgress(t *testing.T) {
	linia := FormatujAlertSIEMCEF(
		time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC),
		"AI_MLS_VIOLATION",
		"operator\nFAKE=1",
		MLSPoufne,
		"TAJNA_TRESC_DOKUMENTU_XYZ",
		"Odmowa dostepu do dokumentu TAJNE",
	)
	if strings.Contains(linia, "TAJNA_TRESC_DOKUMENTU_XYZ") || strings.Contains(linia, "\n") {
		t.Fatalf("wyciek tresci lub CRLF w rekordzie CEF: %s", linia)
	}
	if !strings.Contains(linia, "CEF:0|ProcesorDokumentow|SovereignGuard|2.0|AI_MLS_VIOLATION|") {
		t.Fatalf("niepoprawny naglowek CEF: %s", linia)
	}

	klient := &http.Client{Transport: TransportAirGappedFlagowy{}}
	if _, err := klient.Get("https://api.openai.com/v1/models"); err == nil || !strings.Contains(err.Error(), "BLOKADA_AIRGAP") {
		t.Fatalf("oczekiwano BLOKADA_AIRGAP przy probie wyjscia do internetu, otrzymano: %v", err)
	}
}
