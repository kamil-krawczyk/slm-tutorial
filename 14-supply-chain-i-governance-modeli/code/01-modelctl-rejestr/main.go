// plik: 01-modelctl-rejestr/main.go
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"runtime/debug"
	"strings"
)

// DozwoloneLicencje zawiera wylacznie permisywne licencje open-source (zasada Commercial-Safe).
var DozwoloneLicencje = map[string]bool{
	"Apache-2.0":   true,
	"MIT":          true,
	"BSD-2-Clause": true,
	"BSD-3-Clause": true,
	"CC0-1.0":      true,
}

var wzorzecCommitSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

// WpisAdapteraLoRA wiaze lekki adapter z konkretnym modelem bazowym i zbiorem ewaluacyjnym.
type WpisAdapteraLoRA struct {
	ID                string `json:"id"`
	ModelBazowyID     string `json:"model_bazowy_id"`
	Plik              string `json:"plik"`
	SHA256            string `json:"sha256"`
	ZestawEwaluacyjny string `json:"zestaw_ewaluacyjny"`
	Licencja          string `json:"licencja"`
}

// WpisModelu opisuje przypiety, zweryfikowany artefakt wag w firmowym rejestrze modeli.
type WpisModelu struct {
	ID              string `json:"id"`
	Profil          string `json:"profil"` // "neo" | "pro"
	RepozytoriumHF  string `json:"repozytorium_hf"`
	RewizjaCommit   string `json:"rewizja_commit"` // 40-znakowy hash commitu, nigdy "main"
	Plik            string `json:"plik"`
	SHA256          string `json:"sha256"`
	Licencja        string `json:"licencja"`
	LinkLicencji    string `json:"link_licencji"`
	DataWeryfikacji string `json:"data_weryfikacji"`
	Wlasciciel      string `json:"wlasciciel"`
	Status          string `json:"status"` // "zatwierdzony" | "wycofany"
}

// RejestrModeli przechowuje zatwierdzone wagi bazowe oraz adaptery LoRA.
type RejestrModeli struct {
	Wersja   string             `json:"wersja"`
	Modele   []WpisModelu       `json:"modele"`
	Adaptery []WpisAdapteraLoRA `json:"adaptery"`
}

// PodpisanyRejestr laczy serializacje JSON rejestru z podpisem kryptograficznym Ed25519.
type PodpisanyRejestr struct {
	PayloadJSON []byte `json:"payload_json"`
	PodpisHex   string `json:"podpis_hex"`
}

// PoliczSHA256Pliku wyznacza strumieniowo skrot SHA-256 dowolnego pliku wag (bez wczytywania calosci do RAM).
func PoliczSHA256Pliku(sciezka string) (string, error) {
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

// WalidujWpisModelu egzekwuje polityke supply-chain:
// 1) przypiety 40-znakowy commit (zakaz "main" i "latest"),
// 2) wylacznie dozwolona licencja Commercial-Safe,
// 3) niepuste pola wlasciciela, linku do licencji i 64-znakowego SHA-256.
func WalidujWpisModelu(w WpisModelu) error {
	if strings.TrimSpace(w.ID) == "" {
		return errors.New("brak ID modelu")
	}
	if !wzorzecCommitSHA.MatchString(w.RewizjaCommit) {
		return fmt.Errorf("rewizja %q nie jest 40-znakowym commitem SHA-1 (zakaz uzywania 'main'/'latest')", w.RewizjaCommit)
	}
	if !DozwoloneLicencje[w.Licencja] {
		return fmt.Errorf("licencja %q nie jest na liscie dozwolonych Commercial-Safe", w.Licencja)
	}
	if len(w.SHA256) != 64 {
		return fmt.Errorf("niepoprawna dlugosc SHA-256 (%d znakow, oczekiwano 64)", len(w.SHA256))
	}
	if strings.TrimSpace(w.Wlasciciel) == "" || strings.TrimSpace(w.LinkLicencji) == "" {
		return errors.New("wymagane pola wlasciciel oraz link_licencji")
	}
	return nil
}

// DodajModel waliduje i rejestruje nowy model bazowy.
func (r *RejestrModeli) DodajModel(w WpisModelu) error {
	if err := WalidujWpisModelu(w); err != nil {
		return err
	}
	r.Modele = append(r.Modele, w)
	return nil
}

// DodajAdapter sprawdza, czy model bazowy istnieje, licencja jest permisywna oraz czy przypieto zbior ewaluacyjny.
func (r *RejestrModeli) DodajAdapter(a WpisAdapteraLoRA) error {
	if !DozwoloneLicencje[a.Licencja] {
		return fmt.Errorf("licencja adaptera %q niedozwolona", a.Licencja)
	}
	if strings.TrimSpace(a.ZestawEwaluacyjny) == "" {
		return errors.New("adapter LoRA musi miec przypisany zestaw_ewaluacyjny")
	}
	znalezionoBaze := false
	for _, m := range r.Modele {
		if m.ID == a.ModelBazowyID && m.Status == "zatwierdzony" {
			znalezionoBaze = true
			break
		}
	}
	if !znalezionoBaze {
		return fmt.Errorf("brak zatwierdzonego modelu bazowego %q dla adaptera %q", a.ModelBazowyID, a.ID)
	}
	r.Adaptery = append(r.Adaptery, a)
	return nil
}

// ZweryfikujStartAplikacji sprawdza przed uruchomieniem silnika inferencji, czy plik na dysku
// ma dokladnie ten sam skrot SHA-256, ktory zapisano w zatwierdzonym rejestrze.
func (r *RejestrModeli) ZweryfikujStartAplikacji(modelID, sciezkaPliku string) error {
	for _, m := range r.Modele {
		if m.ID != modelID {
			continue
		}
		if m.Status != "zatwierdzony" {
			return fmt.Errorf("model %q ma status %q (start zablokowany)", modelID, m.Status)
		}
		if err := WalidujWpisModelu(m); err != nil {
			return err
		}
		aktualny, err := PoliczSHA256Pliku(sciezkaPliku)
		if err != nil {
			return fmt.Errorf("odczyt pliku wag: %w", err)
		}
		if aktualny != m.SHA256 {
			return fmt.Errorf("NARUSZENIE INTEGRALNOSCI wag %q: oczekiwano %s, otrzymano %s", modelID, m.SHA256, aktualny)
		}
		return nil
	}
	return fmt.Errorf("model %q nie istnieje w rejestrze", modelID)
}

// PodpiszRejestr podpisuje zawartosc rejestru kluczem prywatnym Ed25519.
func PodpiszRejestr(r RejestrModeli, priv ed25519.PrivateKey) (PodpisanyRejestr, error) {
	payload, err := json.Marshal(r)
	if err != nil {
		return PodpisanyRejestr{}, err
	}
	sig := ed25519.Sign(priv, payload)
	return PodpisanyRejestr{
		PayloadJSON: payload,
		PodpisHex:   hex.EncodeToString(sig),
	}, nil
}

// ZweryfikujPodpisRejestru sprawdza podpis Ed25519 i zwraca odkodowany rejestr.
func ZweryfikujPodpisRejestru(pr PodpisanyRejestr, pub ed25519.PublicKey) (RejestrModeli, error) {
	sig, err := hex.DecodeString(pr.PodpisHex)
	if err != nil || !ed25519.Verify(pub, pr.PayloadJSON, sig) {
		return RejestrModeli{}, errors.New("niepoprawny podpis Ed25519 rejestru modeli")
	}
	var r RejestrModeli
	if err := json.Unmarshal(pr.PayloadJSON, &r); err != nil {
		return RejestrModeli{}, err
	}
	return r, nil
}

// SkladnikSBOM to pojedynczy wpis w wygenerowanej liscie skladnikow oprogramowania (CycloneDX-like).
type SkladnikSBOM struct {
	Typ      string `json:"type"` // "library" | "machine-learning-model"
	Nazwa    string `json:"name"`
	Wersja   string `json:"version"`
	Licencja string `json:"license,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
}

// WygenerujSBOM tworzy liste skladnikow obejmujaca binarke Go, jej moduly oraz zarejestrowane wagi modeli.
func WygenerujSBOM(r RejestrModeli) []SkladnikSBOM {
	var lista []SkladnikSBOM
	if info, ok := debug.ReadBuildInfo(); ok {
		lista = append(lista, SkladnikSBOM{
			Typ:    "application",
			Nazwa:  info.Main.Path,
			Wersja: info.GoVersion,
		})
		for _, dep := range info.Deps {
			lista = append(lista, SkladnikSBOM{
				Typ:    "library",
				Nazwa:  dep.Path,
				Wersja: dep.Version,
			})
		}
	}
	for _, m := range r.Modele {
		lista = append(lista, SkladnikSBOM{
			Typ:      "machine-learning-model",
			Nazwa:    m.RepozytoriumHF + "/" + m.Plik,
			Wersja:   m.RewizjaCommit,
			Licencja: m.Licencja,
			SHA256:   m.SHA256,
		})
	}
	return lista
}

func main() {
	rejestr := RejestrModeli{Wersja: "1.0"}
	err := rejestr.DodajModel(WpisModelu{
		ID:              "qwen3-4b-neo",
		Profil:          "neo",
		RepozytoriumHF:  "Qwen/Qwen3-4B-GGUF",
		RewizjaCommit:   "bc640142c66e1fdd12af0bd68f40445458f3869b",
		Plik:            "Qwen3-4B-Q4_K_M.gguf",
		SHA256:          "7485fe6f11af29433bc51cab58009521f205840f5b4ae3a32fa7f92e8534fdf5",
		Licencja:        "Apache-2.0",
		LinkLicencji:    "https://huggingface.co/Qwen/Qwen3-4B-GGUF",
		DataWeryfikacji: "2026-12-29",
		Wlasciciel:      "zespol-ai-onprem",
		Status:          "zatwierdzony",
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Blad rejestracji: %v\n", err)
		os.Exit(1)
	}
	sbom := WygenerujSBOM(rejestr)
	out, _ := json.MarshalIndent(sbom, "", "  ")
	fmt.Println(string(out))
}
