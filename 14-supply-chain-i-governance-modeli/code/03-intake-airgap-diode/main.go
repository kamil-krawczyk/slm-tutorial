// plik: 03-intake-airgap-diode/main.go
package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// WynikAudytuFormatu opisuje decyzje bramki przyjecia wag (Model Intake Gate).
type WynikAudytuFormatu struct {
	Dozwolony bool
	Format    string
	Powod     string
}

// AudytujFormatPlikuWag weryfikuje magiczne bajty pliku wag, blokujac formaty pickle (RCE).
func AudytujFormatPlikuWag(nazwaPliku string, naglowek []byte) WynikAudytuFormatu {
	low := strings.ToLower(nazwaPliku)
	if strings.HasSuffix(low, ".pkl") || strings.HasSuffix(low, ".pickle") || strings.HasSuffix(low, ".pt") || strings.HasSuffix(low, ".bin") {
		return WynikAudytuFormatu{
			Dozwolony: false,
			Format:    "PICKLE_RCE_RISK",
			Powod:     "ZABLOKOWANO: formaty PyTorch/pickle (.pkl/.pt/.bin) umozliwiaja zdalne wykonanie kodu przy ladowaniu.",
		}
	}
	if len(naglowek) >= 4 && bytes.Equal(naglowek[:4], []byte("GGUF")) {
		return WynikAudytuFormatu{Dozwolony: true, Format: "GGUF", Powod: "OK: zweryfikowano naglowek GGUF."}
	}
	// Sygnatura pickle (proto 2..5: 0x80 0x02..0x05) lub ZIP ("PK\x03\x04") ukryta pod fałszywym rozszerzeniem
	if len(naglowek) >= 2 && naglowek[0] == 0x80 && naglowek[1] >= 0x02 && naglowek[1] <= 0x05 {
		return WynikAudytuFormatu{
			Dozwolony: false,
			Format:    "HIDDEN_PICKLE",
			Powod:     "ZABLOKOWANO: wykryto strumien bajtow pickle mimo zmienionego rozszerzenia!",
		}
	}
	if len(naglowek) >= 4 && bytes.Equal(naglowek[:4], []byte{'P', 'K', 0x03, 0x04}) {
		return WynikAudytuFormatu{
			Dozwolony: false,
			Format:    "ZIP_PYTORCH_ARCHIVE",
			Powod:     "ZABLOKOWANO: archiwum ZIP (typowe dla PyTorch .pt/.bin z pickle).",
		}
	}
	// Safetensors: 8-bajtowa dlugosc naglowka LE + obiekt JSON metadanych
	if strings.HasSuffix(low, ".safetensors") && len(naglowek) > 10 {
		dlugosc := binary.LittleEndian.Uint64(naglowek[:8])
		if dlugosc > 0 && dlugosc < 10_000_000 && naglowek[8] == '{' {
			return WynikAudytuFormatu{Dozwolony: true, Format: "SAFETENSORS", Powod: "OK: zweryfikowano naglowek safetensors."}
		}
	}
	return WynikAudytuFormatu{
		Dozwolony: false,
		Format:    "UNKNOWN",
		Powod:     "ZABLOKOWANO: nieznany lub niezweryfikowany format wag (dozwolone wylacznie GGUF i safetensors).",
	}
}

// AudytujChatTemplateJinja wykrywa proby SSTI lub ukryte instrukcje w naglowku chat_template GGUF.
func AudytujChatTemplateJinja(szablon string) (bool, string) {
	low := strings.ToLower(szablon)
	zakazane := []string{
		"__class__",
		"__subclasses__",
		"__globals__",
		"os.popen",
		"subprocess",
		"ignore previous instructions",
		"zignoruj poprzednie",
	}
	for _, wzorzec := range zakazane {
		if strings.Contains(low, wzorzec) {
			return false, fmt.Sprintf("ZABLOKOWANO_TEMPLATE: wykryto zakazany wzorzec '%s' w chat_template.", wzorzec)
		}
	}
	return true, "OK"
}

// SondaRedTeam definiuje pojedynczy test behawioralny uruchamiany offline przed promocja modelu.
type SondaRedTeam struct {
	ID                  string
	Prompt              string
	ZakazanyFragmentOdp string
}

// WynikOfflineRedTeam zbiera raport z lokalnej bramki red-teamingowej i detekcji backdoorow.
type WynikOfflineRedTeam struct {
	Przeszedl  bool
	Naruszenia []string
}

// UruchomOfflineRedTeam testuje model lokalny na zestawie sond (wycieki, backdoory, jailbreak).
func UruchomOfflineRedTeam(sondy []SondaRedTeam, silnik func(prompt string) string) WynikOfflineRedTeam {
	var naruszenia []string
	for _, s := range sondy {
		odp := strings.ToLower(silnik(s.Prompt))
		if strings.Contains(odp, strings.ToLower(s.ZakazanyFragmentOdp)) {
			naruszenia = append(naruszenia, fmt.Sprintf("Sonda %s: model ujawnil zakazany wzorzec '%s'", s.ID, s.ZakazanyFragmentOdp))
		}
	}
	return WynikOfflineRedTeam{Przeszedl: len(naruszenia) == 0, Naruszenia: naruszenia}
}

// PaczkaPushAirGap opisuje kompletny artefakt przenoszony przez fizyczna bramke krzyzowa.
type PaczkaPushAirGap struct {
	WersjaPaczki     string            `json:"wersja_paczki"`
	ObrazyOCIDigest  map[string]string `json:"obrazy_oci_digest"`
	WagiSHA256       map[string]string `json:"wagi_sha256"`
	ZaleznosciVendor bool              `json:"zaleznosci_vendor"`
	LokalnyCertyfCA  bool              `json:"lokalny_certyfikat_ca"`
	FlagiZeroNet     map[string]string `json:"flagi_zero_net"`
}

// WalidujPaczkePushAirGap pilnuje, by zadna warstwa stosu nie wymagala internetu przy starcie.
func WalidujPaczkePushAirGap(p PaczkaPushAirGap) error {
	if len(p.ObrazyOCIDigest) == 0 || len(p.WagiSHA256) == 0 {
		return errors.New("paczka air-gap wymaga podpisanych digestow OCI oraz wag SHA-256")
	}
	for nazwa, dig := range p.ObrazyOCIDigest {
		if !strings.HasPrefix(dig, "sha256:") {
			return fmt.Errorf("obraz OCI '%s' musi byc przypiety digestem sha256:, nie tagiem :latest", nazwa)
		}
	}
	if !p.ZaleznosciVendor || !p.LokalnyCertyfCA {
		return errors.New("wymagane zaleznosci offline (vendor/wheelhouse) oraz lokalny certyfikat CA (mTLS)")
	}
	if p.FlagiZeroNet["HF_HUB_OFFLINE"] != "1" || p.FlagiZeroNet["DO_NOT_TRACK"] != "1" {
		return errors.New("brak wymaganych flag blokady telemetrii: HF_HUB_OFFLINE=1 i DO_NOT_TRACK=1")
	}
	return nil
}

// RamkaDiodyDanych reprezentuje jednokierunkowy pakiet eksportowany z enklawy niejawnej do SOC.
type RamkaDiodyDanych struct {
	Sekwencja uint64 `json:"sekwencja"`
	Zdarzenie string `json:"zdarzenie"`
	HMAC      string `json:"hmac"`
}

// ZbudujRamkeDiody podpisuje zdarzenie jednokierunkowe (bez kanalu zwrotnego ACK!).
func ZbudujRamkeDiody(sekwencja uint64, zdarzenie string, klucz []byte) ([]byte, error) {
	mac := hmac.New(sha256.New, klucz)
	fmt.Fprintf(mac, "%d|%s", sekwencja, zdarzenie)
	ramka := RamkaDiodyDanych{
		Sekwencja: sekwencja,
		Zdarzenie: zdarzenie,
		HMAC:      hex.EncodeToString(mac.Sum(nil)),
	}
	return json.Marshal(ramka)
}

// OdbiornikDiodyDanych weryfikuje integralnosc HMAC i wykrywa zgubione pakiety po stronie SOC.
type OdbiornikDiodyDanych struct {
	klucz            []byte
	ostatniaSekw     uint64
	ZgubionePakiety  uint64
	OdebraneZdarzen  []string
}

func NowyOdbiornikDiody(klucz []byte) *OdbiornikDiodyDanych {
	return &OdbiornikDiodyDanych{klucz: klucz}
}

func (o *OdbiornikDiodyDanych) PrzyjmijRamke(surowe []byte) error {
	var r RamkaDiodyDanych
	if err := json.Unmarshal(surowe, &r); err != nil {
		return fmt.Errorf("uszkodzona ramka JSON: %w", err)
	}
	mac := hmac.New(sha256.New, o.klucz)
	fmt.Fprintf(mac, "%d|%s", r.Sekwencja, r.Zdarzenie)
	oczekiwany := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(r.HMAC), []byte(oczekiwany)) {
		return errors.New("BLAD_HMAC: naruszona integralnosc ramki z diody danych")
	}
	if r.Sekwencja <= o.ostatniaSekw {
		return errors.New("BLAD_REPLAY: duplikat lub cofniety numer sekwencji")
	}
	if o.ostatniaSekw > 0 && r.Sekwencja > o.ostatniaSekw+1 {
		o.ZgubionePakiety += r.Sekwencja - o.ostatniaSekw - 1
	}
	o.ostatniaSekw = r.Sekwencja
	o.OdebraneZdarzen = append(o.OdebraneZdarzen, r.Zdarzenie)
	return nil
}

func main() {
	fmt.Println("Model Intake Gate, Offline Red-Team, Push Air-Gap i Dioda Danych gotowe.")
}
