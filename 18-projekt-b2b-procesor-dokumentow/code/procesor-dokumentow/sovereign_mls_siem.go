// plik: procesor-dokumentow/sovereign_mls_siem.go
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

// PoziomMLS reprezentuje klauzule tajnosci w trybie Sovereign / Air-Gapped projektu flagowego.
type PoziomMLS int

const (
	MLSJawne PoziomMLS = iota
	MLSZastrzezone
	MLSPoufne
	MLSTajne
)

func (p PoziomMLS) String() string {
	switch p {
	case MLSJawne:
		return "JAWNE"
	case MLSZastrzezone:
		return "ZASTRZEZONE"
	case MLSPoufne:
		return "POUFNE"
	case MLSTajne:
		return "TAJNE"
	default:
		return "NIEZNANA"
	}
}

// SprawdzDostepMLS egzekwuje zasade Bell-LaPadula (No Read Up) + dopasowanie kompartmentow.
func SprawdzDostepMLS(poziomSesji PoziomMLS, kompSesji map[string]bool, poziomDok PoziomMLS, wymaganeKomp []string) bool {
	if poziomSesji < poziomDok {
		return false
	}
	for _, k := range wymaganeKomp {
		if !kompSesji[k] {
			return false
		}
	}
	return true
}

// FormatujAlertSIEMCEF generuje bezpieczny wpis CEF (bez surowej tresci dokumentu i bez CRLF).
func FormatujAlertSIEMCEF(czas time.Time, kodZdarzenia, uzytkownik string, poziom PoziomMLS, surowyWejscie, opis string) string {
	czysc := func(s string) string {
		s = strings.ReplaceAll(s, `\`, `\\`)
		s = strings.ReplaceAll(s, "|", `\|`)
		s = strings.ReplaceAll(s, "=", `\=`)
		s = strings.ReplaceAll(s, "\r", " ")
		s = strings.ReplaceAll(s, "\n", " ")
		return s
	}
	skrot := sha256.Sum256([]byte(surowyWejscie))
	return fmt.Sprintf(
		"CEF:0|ProcesorDokumentow|SovereignGuard|2.0|%s|%s|9|rt=%d suser=%s cs1Label=MLS cs1=%s cs2Label=InputSHA256 cs2=%s",
		czysc(kodZdarzenia),
		czysc(opis),
		czas.UTC().UnixMilli(),
		czysc(uzytkownik),
		poziom.String(),
		hex.EncodeToString(skrot[:])[:16],
	)
}

// TransportAirGappedFlagowy wymusza lacznosc wylacznie z petla zwrotna (127.0.0.1 / ::1 / localhost).
type TransportAirGappedFlagowy struct {
	Bazowy http.RoundTripper
}

func (t TransportAirGappedFlagowy) RoundTrip(req *http.Request) (*http.Response, error) {
	host := req.URL.Hostname()
	dozwolony := host == "localhost"
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		dozwolony = true
	}
	if !dozwolony {
		return nil, fmt.Errorf("BLOKADA_AIRGAP: zablokowano polaczenie wychodzace do hosta %q", host)
	}
	bazowy := t.Bazowy
	if bazowy == nil {
		bazowy = http.DefaultTransport
	}
	return bazowy.RoundTrip(req)
}
