// plik: 02-modelctl-promocja-airgap/main.go
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// WynikBramkiEwaluacyjnej przenosi policzone metryki z Modulu 11 i 15 przed promocja modelu.
type WynikBramkiEwaluacyjnej struct {
	ZestawID        string  `json:"zestaw_id"`
	Accuracy        float64 `json:"accuracy"`
	ZeroWyciekowACL bool    `json:"zero_wyciekow_acl"`
	ZeroBledowJSON  bool    `json:"zero_bledow_json"`
}

// WydanieModelu to niezmienna krotka (model + adapter + prompt + skrot wag) promowana miedzy srodowiskami.
type WydanieModelu struct {
	WersjaWydania string                  `json:"wersja_wydania"`
	ModelID       string                  `json:"model_id"`
	PlikWag       string                  `json:"plik_wag"`
	SHA256Wag     string                  `json:"sha256_wag"`
	AdapterID     string                  `json:"adapter_id"`
	PromptHash    string                  `json:"prompt_hash"`
	Licencja      string                  `json:"licencja"`
	Ewaluacja     WynikBramkiEwaluacyjnej `json:"ewaluacja"`
}

// StanSrodowisk przechowuje aktywne wydania w dev/staging/prod oraz historie prod do atomowego rollbacku.
type StanSrodowisk struct {
	Aktywne      map[string]WydanieModelu `json:"aktywne"` // "dev" | "staging" | "prod"
	HistoriaProd []WydanieModelu          `json:"historia_prod"`
}

// NowyStanSrodowisk inicjalizuje pusty stan srodowisk.
func NowyStanSrodowisk() *StanSrodowisk {
	return &StanSrodowisk{
		Aktywne: make(map[string]WydanieModelu),
	}
}

// ZarejestrujWDev umieszcza nowe wydanie w srodowisku dev po sprawdzeniu licencji i sumy SHA-256.
func (s *StanSrodowisk) ZarejestrujWDev(w WydanieModelu, sciezkaPlikuWag string) error {
	if w.Licencja != "Apache-2.0" && w.Licencja != "MIT" && w.Licencja != "BSD-3-Clause" && w.Licencja != "CC0-1.0" {
		return fmt.Errorf("niedozwolona licencja %q", w.Licencja)
	}
	actual, err := policzSHA256(sciezkaPlikuWag)
	if err != nil {
		return fmt.Errorf("odczyt wag: %w", err)
	}
	if actual != w.SHA256Wag {
		return fmt.Errorf("niezgodny SHA-256 wag: oczekiwano %s, otrzymano %s", w.SHA256Wag, actual)
	}
	s.Aktywne["dev"] = w
	return nil
}

// Promuj przesuwa wydanie dev -> staging lub staging -> prod wylacznie po przejsciu bramki ewaluacyjnej.
func (s *StanSrodowisk) Promuj(z, do string, minAccuracy float64) error {
	if !((z == "dev" && do == "staging") || (z == "staging" && do == "prod")) {
		return fmt.Errorf("niedozwolona sciezka promocji: %s -> %s", z, do)
	}
	kandydat, ok := s.Aktywne[z]
	if !ok {
		return fmt.Errorf("brak aktywnego wydania w srodowisku %q", z)
	}
	if kandydat.Ewaluacja.Accuracy < minAccuracy {
		return fmt.Errorf("bramka ewaluacyjna odrzucona: accuracy=%.2f < %.2f", kandydat.Ewaluacja.Accuracy, minAccuracy)
	}
	if !kandydat.Ewaluacja.ZeroWyciekowACL || !kandydat.Ewaluacja.ZeroBledowJSON {
		return errors.New("bramka ewaluacyjna odrzucona: wykryto wyciek ACL lub blad parsowania JSON")
	}

	if do == "prod" {
		if biezaceProd, istnieje := s.Aktywne["prod"]; istnieje {
			s.HistoriaProd = append(s.HistoriaProd, biezaceProd)
		}
	}
	s.Aktywne[do] = kandydat
	return nil
}

// WycofajProd wykonuje atomowy rollback srodowiska prod do poprzedniego wydania (model + adapter + prompt).
func (s *StanSrodowisk) WycofajProd() (WydanieModelu, error) {
	if len(s.HistoriaProd) == 0 {
		return WydanieModelu{}, errors.New("brak poprzedniego wydania prod do wycofania")
	}
	ostatnieIdx := len(s.HistoriaProd) - 1
	poprzednie := s.HistoriaProd[ostatnieIdx]
	s.HistoriaProd = s.HistoriaProd[:ostatnieIdx]
	s.Aktywne["prod"] = poprzednie
	return poprzednie, nil
}

// ManifestPaczkiOffline opisuje zawartosc paczki air-gapped instalowanej bez dostepu do sieci.
type ManifestPaczkiOffline struct {
	Wydanie   WydanieModelu     `json:"wydanie"`
	SumyPliki map[string]string `json:"sumy_pliki"` // nazwa wzgledna -> SHA-256
}

// ZbudujPaczkeOffline kopiuje wagi oraz manifest z sumami SHA-256 do katalogu docelowego (air-gapped).
func ZbudujPaczkeOffline(katalogDocelowy string, w WydanieModelu, zrodloWag string) error {
	if err := os.MkdirAll(katalogDocelowy, 0o755); err != nil {
		return err
	}
	celWag := filepath.Join(katalogDocelowy, filepath.Base(w.PlikWag))
	dane, err := os.ReadFile(zrodloWag)
	if err != nil {
		return err
	}
	if err := os.WriteFile(celWag, dane, 0o600); err != nil {
		return err
	}
	hashWag, err := policzSHA256(celWag)
	if err != nil {
		return err
	}
	if hashWag != w.SHA256Wag {
		return fmt.Errorf("hash skopiowanych wag %s nie zgadza sie z wydaniem %s", hashWag, w.SHA256Wag)
	}

	manifest := ManifestPaczkiOffline{
		Wydanie: w,
		SumyPliki: map[string]string{
			filepath.Base(w.PlikWag): hashWag,
		},
	}
	surowe, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(katalogDocelowy, "manifest.json"), surowe, 0o600)
}

// ZweryfikujPaczkeOffline sprawdza po stronie klienta (bez sieci) integralnosc wszystkich plikow w paczce.
func ZweryfikujPaczkeOffline(katalogPaczki string) (ManifestPaczkiOffline, error) {
	surowe, err := os.ReadFile(filepath.Join(katalogPaczki, "manifest.json"))
	if err != nil {
		return ManifestPaczkiOffline{}, fmt.Errorf("brak manifest.json: %w", err)
	}
	var m ManifestPaczkiOffline
	if err := json.Unmarshal(surowe, &m); err != nil {
		return ManifestPaczkiOffline{}, err
	}
	for nazwa, oczekiwanyHash := range m.SumyPliki {
		sciezka := filepath.Join(katalogPaczki, nazwa)
		aktualny, err := policzSHA256(sciezka)
		if err != nil {
			return ManifestPaczkiOffline{}, fmt.Errorf("brak pliku %q w paczce: %w", nazwa, err)
		}
		if aktualny != oczekiwanyHash {
			return ManifestPaczkiOffline{}, fmt.Errorf("uszkodzony plik %q: oczekiwano %s, otrzymano %s", nazwa, oczekiwanyHash, aktualny)
		}
	}
	return m, nil
}

// TransportAirGapped to http.RoundTripper wymuszajacy zasade "zero telemetrii i zero pobierania w runtime":
// zezwala wylacznie na petle zwrotna (127.0.0.1 / ::1 / localhost) dla lokalnego sidecara llama-server.
type TransportAirGapped struct {
	Bazowy http.RoundTripper
}

func (t TransportAirGapped) RoundTrip(req *http.Request) (*http.Response, error) {
	host := req.URL.Hostname()
	if host != "localhost" {
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return nil, fmt.Errorf("BLOKADA AIR-GAP: zabronione polaczenie zewnetrzne do %q (brak telemetrii/pobierania w runtime)", req.URL.String())
		}
	}
	bazowy := t.Bazowy
	if bazowy == nil {
		bazowy = http.DefaultTransport
	}
	return bazowy.RoundTrip(req)
}

func policzSHA256(sciezka string) (string, error) {
	f, err := os.Open(sciezka)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func main() {
	komenda := flag.String("cmd", "demo", "Subkomenda modelctl: demo | weryfikuj-paczke")
	sciezka := flag.String("paczka", "", "Sciezka do katalogu paczki offline")
	flag.Parse()

	if *komenda == "weryfikuj-paczke" {
		m, err := ZweryfikujPaczkeOffline(*sciezka)
		if err != nil {
			fmt.Fprintf(os.Stderr, "BLAD WERYFIKACJI: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("OK: paczka zweryfikowana (wydanie=%s, model=%s, plik=%s)\n",
			m.Wydanie.WersjaWydania, m.Wydanie.ModelID, m.Wydanie.PlikWag)
		return
	}

	// Krotkie demo cyklu: rejestracja -> promocja -> rollback -> paczka offline.
	tmp, err := os.MkdirTemp("", "modelctl-demo-*")
	if err != nil {
		os.Exit(1)
	}
	defer os.RemoveAll(tmp)

	wagiV1 := filepath.Join(tmp, "qwen3-4b-v1.gguf")
	if err := os.WriteFile(wagiV1, []byte("GGUF-V1"), 0o600); err != nil {
		fmt.Fprintf(os.Stderr, "Blad zapisu pliku wag: %v\n", err)
		os.Exit(1)
	}
	h1, err := policzSHA256(wagiV1)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Blad liczenia SHA-256: %v\n", err)
		os.Exit(1)
	}

	stan := NowyStanSrodowisk()
	v1 := WydanieModelu{
		WersjaWydania: "2026.12.1", ModelID: "qwen3-4b-neo", PlikWag: "qwen3-4b-v1.gguf",
		SHA256Wag: h1, AdapterID: "brak", PromptHash: "p-v1", Licencja: "Apache-2.0",
		Ewaluacja: WynikBramkiEwaluacyjnej{ZestawID: "golden-50", Accuracy: 0.94, ZeroWyciekowACL: true, ZeroBledowJSON: true},
	}
	for _, krok := range []struct {
		nazwa string
		err   error
	}{
		{"rejestracja dev", stan.ZarejestrujWDev(v1, wagiV1)},
		{"promocja dev->staging", stan.Promuj("dev", "staging", 0.90)},
		{"promocja staging->prod", stan.Promuj("staging", "prod", 0.90)},
	} {
		if krok.err != nil {
			fmt.Fprintf(os.Stderr, "Blad kroku %s: %v\n", krok.nazwa, krok.err)
			os.Exit(1)
		}
	}

	paczkaDir := filepath.Join(tmp, "paczka-offline")
	if err := ZbudujPaczkeOffline(paczkaDir, stan.Aktywne["prod"], wagiV1); err != nil {
		fmt.Fprintf(os.Stderr, "Blad budowy paczki offline: %v\n", err)
		os.Exit(1)
	}
	m, err := ZweryfikujPaczkeOffline(paczkaDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Blad paczki: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("modelctl demo OK: prod=%s (accuracy=%.0f%%), paczka=%s (%d plikow)\n",
		m.Wydanie.WersjaWydania, m.Wydanie.Ewaluacja.Accuracy*100, strings.TrimSpace(m.Wydanie.ModelID), len(m.SumyPliki))
}
