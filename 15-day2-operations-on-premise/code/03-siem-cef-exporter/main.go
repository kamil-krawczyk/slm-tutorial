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
