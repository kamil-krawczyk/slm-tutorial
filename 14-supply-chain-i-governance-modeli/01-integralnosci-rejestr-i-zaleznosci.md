---
id: slm-16-01
title: Integralność wag, rejestr modeli, podpisy i kontrola zależności (SBOM)
difficulty: Zaawansowany
section: Faza B2B — Bezpieczeństwo i utrzymanie on-premise
prerequisites:
  - ../12-komercjalizacja-tco-licencje/01-prawo-licencje-i-zgodnosc.md
  - ../13-bezpieczenstwo-wiedzy-firmowej/03-pii-vault-audyt-i-prawo-do-usuniecia.md
---

# 1. Integralność wag, rejestr modeli, podpisy i kontrola zależności (SBOM)

## Informacje o module

- **Poziom trudności:** Zaawansowany.
- **Wymagania wstępne:** [Moduł 12: Komercjalizacja i Licencje](../12-komercjalizacja-tco-licencje/README.md) oraz [Moduł 13: Bezpieczeństwo wiedzy firmowej](../13-bezpieczenstwo-wiedzy-firmowej/README.md). Nie musisz znać zaawansowanej kryptografii — korzystamy z wbudowanych w bibliotekę standardową Go `crypto/sha256` i `crypto/ed25519`.
- **Cele nauki:** Po tej lekcji potrafisz:
  1. Zweryfikować integralność plików wag `.gguf`/`.safetensors` (strumieniowe SHA-256 przy starcie aplikacji) oraz wymusić pinowanie 40-znakowego commitu Hugging Face zamiast ruchomej gałęzi `main`.
  2. Zbudować podpisany kryptograficznie (Ed25519) **rejestr modeli i adapterów LoRA** z automatyczną bramką licencji Commercial-Safe (Apache 2.0 / MIT / BSD / CC0) oraz wyjaśnić, czego podpis kryptograficzny **nie** gwarantuje.
  3. Wygenerować listę składników (**SBOM**) łączącą binarkę Go z wagami ML oraz uruchomić skan podatności zależności (`govulncheck`).

---

W środowisku deweloperskim pobranie modelu sprowadza się zwykle do jednego polecenia wskazującego nazwę repozytorium i gałąź `main`. W produkcji B2B takie podejście jest poważnym ryzykiem bezpieczeństwa łańcucha dostaw (ang. *supply-chain security*): jeśli autor skwantyzowanego repozytorium po cichu nadpisze plik `.gguf`, albo na dysku serwera klienta dojdzie do uszkodzenia lub podmiany choćby jednego bajtu wag, aplikacja wystartuje z nieznanym modelem. Jeszcze groźniejszy bywa błąd ludzki — programista w pośpiechu wrzuci na produkcję model na licencji niekomercyjnej lub adapter LoRA wytrenowany dla innej wersji modelu bazowego.

W tej lekcji budujemy fundament narzędzia `modelctl` (`code/01-modelctl-rejestr/`): strumieniową weryfikację SHA-256 przy starcie aplikacji, podpisany rejestr modeli i adapterów, automatyczną kontrolę licencji oraz generator SBOM wraz ze skanem `govulncheck`.

## 1. Integralność wag, pinowanie rewizji i granice podpisów kryptograficznych

Dobre zabezpieczenie pliku wag opiera się na trzech prostych mechanizmach:
1. **Pinowanie rewizji commitu (nigdy `main` ani `latest`):** funkcja `WalidujWpisModelu` wymaga dokładnie 40-znakowego skrótu commitu Git (`^[0-9a-f]{40}$`), np. `bc640142c66e1fdd12af0bd68f40445458f3869b` dla `Qwen/Qwen3-4B-GGUF`. Dzięki temu za pół roku odtworzysz dokładnie ten sam artefakt.
2. **Strumieniowy SHA-256 przy starcie (`PoliczSHA256Pliku`):** pliki `.gguf` ważą od 2,5 GiB (NEO) do kilkunastu GiB (PRO), więc nigdy nie wczytujemy ich w całości do RAM-u (`os.ReadFile`). Funkcja `io.Copy(sha256.New(), f)` liczy skrót w stałym buforze 32 KiB, a na dysku SSD Apple Silicon przeliczenie pliku 2,5 GiB trwa poniżej 2 sekund. Jeśli wynik różni się choćby o 1 bit od wartości w rejestrze, `ZweryfikujStartAplikacji` blokuje uruchomienie silnika inferencji.
3. **Podpis kryptograficzny rejestru (Ed25519):** samo porównanie SHA-256 nie wystarczy, jeśli atakujący z dostępem do katalogu konfiguracyjnego podmieni jednocześnie plik `.gguf` **i** plik `rejestr.json`. Dlatego rejestr podpisujemy kluczem prywatnym zespołu budującego (`ed25519.Sign`), a aplikacja kliencka ma wkompilowany wyłącznie klucz publiczny (`ed25519.Verify`).

> **Pułapka — czego podpis kryptograficzny NIE dowodzi:** Poprawny podpis Ed25519 i zgodny SHA-256 dowodzą wyłącznie dwóch rzeczy: że plik pochodzi od posiadacza klucza prywatnego oraz że nie został zmieniony w transporcie ani na dysku. Podpis **nie dowodzi**, że model jest wolny od halucynacji, że nie zawiera ukrytego wzorca w danych treningowych (*backdoor*) ani że będzie trzymał format JSON — od tego są testy ewaluacyjne z [Modułu 11](../11-ewaluacja-i-architektura-hybrydowa/README.md) i bramka promocji z Lekcji 2.

## 2. Rejestr modeli i adapterów LoRA z automatyczną kontrolą licencji

Firmowy rejestr (`RejestrModeli`) nie jest listą samych nazw plików, lecz źródłem prawdy dla audytu i zespołu utrzymania. Każdy `WpisModelu` przechowuje: `ID`, profil sprzętowy (`neo`/`pro`), repozytorium HF, przypięty commit, nazwę pliku, 64-znakowy SHA-256, identyfikator licencji SPDX, link do pliku `LICENSE` konkretnego repozytorium, datę weryfikacji, właściciela technicznego oraz status (`zatwierdzony` / `wycofany`).

Automatyczna bramka `DozwoloneLicencje` akceptuje wyłącznie licencje permisywne (`Apache-2.0`, `MIT`, `BSD-2-Clause`, `BSD-3-Clause`, `CC0-1.0`). Próba zarejestrowania modelu z licencją `Llama-Community`, `Gemma-Terms` albo `CC-BY-NC` zostaje odrzucona w kodzie zanim model trafi do testów. Dodatkowo każdy adapter LoRA (`WpisAdapteraLoRA`) musi wskazywać na **istniejący, zatwierdzony model bazowy** (`ModelBazowyID`) oraz posiadać przypisany **zbiór ewaluacyjny** (`ZestawEwaluacyjny`), co eliminuje omyłkowe podpięcie adaptera pod złą bazę.

## 3. Zależności, skan podatności (`govulncheck`) i generator SBOM

Łańcuch dostaw aplikacji SLM to nie tylko plik `.gguf`, ale także sama binarka backendu i jej biblioteki. Dobre praktyki w Go, Flutterze i Pythonie opierają się na trzech filarach:
- **Pinowanie plików blokady:** zawsze commituj `go.sum`, `pubspec.lock` i `uv.lock`, a w CI blokuj budowanie przy rozbieżności sum.
- **Lista składników (SBOM, ang. *Software Bill of Materials*):** nasza funkcja `WygenerujSBOM` odczytuje metadane wbudowane w binarkę Go (`runtime/debug.ReadBuildInfo()`) i łączy je z listą zarejestrowanych modeli ML (nazwa, commit, licencja, SHA-256) w jeden spójny raport JSON, gotowy do przekazania działowi bezpieczeństwa klienta.
- **Skan podatności (`govulncheck` dla Go, `pip-audit` dla Pythona):** narzędzie `govulncheck` analizuje graf wywołań naszego kodu, dzięki czemu odróżnia podatności faktycznie osiągalne w programie od tych, które tylko leżą w nieużywanych funkcjach zależności.

Kiedy uruchomiliśmy `govulncheck ./...` (`govulncheck@1.11.0`) na naszym własnym pakiecie `01-modelctl-rejestr` w środowisku `go1.27.4`, skaner wykrył realną podatność w bibliotece standardowej:

```text
# Prawdziwe wyjście (Apple M4 Pro, go1.27.4, govulncheck@1.11.0, 2026-12-29)
Vulnerability #1: GO-2026-7038
    Excessive memory consumption from unused JSON errors in decoding in encoding/json
  Standard library
    Found in: encoding/json@go1.27.4
    Fixed in: encoding/json@go1.27.5
```

To doskonały przykład wartości automatycznego skanu w CI: mimo że nasz moduł ma **zero** zewnętrznych zależności w `go.mod`, sama wersja kompilatora Go może wymagać aktualizacji łatkowej (`1.27.4 → 1.27.5`) przed wydaniem paczki do klienta.

## 4. Implementacja i weryfikacja

<details>
<summary>Pełny kod: <code>01-modelctl-rejestr/go.mod</code>, <code>main.go</code> i <code>main_test.go</code></summary>

```go
// plik: 01-modelctl-rejestr/go.mod
module modelctl_rejestr

go 1.24
```

```go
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
```

```go
// plik: 01-modelctl-rejestr/main_test.go
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlokadaRewizjiMainILicencjiNiepermisywnej(t *testing.T) {
	bazowy := WpisModelu{
		ID:              "m1",
		Profil:          "neo",
		RepozytoriumHF:  "Qwen/Qwen3-4B-GGUF",
		RewizjaCommit:   "main", // zakazane!
		Plik:            "model.gguf",
		SHA256:          strings.Repeat("a", 64),
		Licencja:        "Apache-2.0",
		LinkLicencji:    "https://example.invalid/license",
		DataWeryfikacji: "2026-12-29",
		Wlasciciel:      "zespol",
		Status:          "zatwierdzony",
	}
	if err := WalidujWpisModelu(bazowy); err == nil {
		t.Fatal("rewizja 'main' powinna zostac zablokowana")
	}

	bazowy.RewizjaCommit = "bc640142c66e1fdd12af0bd68f40445458f3869b"
	bazowy.Licencja = "Llama-Community"
	if err := WalidujWpisModelu(bazowy); err == nil {
		t.Fatal("licencja Llama-Community powinna zostac odrzucona")
	}
}

func TestPodmianaJednegoBajtuWagBlokujeStartAplikacji(t *testing.T) {
	kat := t.TempDir()
	plikWag := filepath.Join(kat, "model-testowy.gguf")
	zawartosc := []byte("GGUF\x03\x00\x00\x00symulowane-wagi-modelu-v1")
	if err := os.WriteFile(plikWag, zawartosc, 0o600); err != nil {
		t.Fatalf("zapis pliku wag: %v", err)
	}
	hash, err := PoliczSHA256Pliku(plikWag)
	if err != nil {
		t.Fatalf("PoliczSHA256Pliku: %v", err)
	}

	r := RejestrModeli{Wersja: "1.0"}
	if err := r.DodajModel(WpisModelu{
		ID:              "test-slm",
		Profil:          "neo",
		RepozytoriumHF:  "Qwen/Qwen3-4B-GGUF",
		RewizjaCommit:   "bc640142c66e1fdd12af0bd68f40445458f3869b",
		Plik:            "model-testowy.gguf",
		SHA256:          hash,
		Licencja:        "Apache-2.0",
		LinkLicencji:    "https://huggingface.co/Qwen/Qwen3-4B-GGUF",
		DataWeryfikacji: "2026-12-29",
		Wlasciciel:      "zespol-ai",
		Status:          "zatwierdzony",
	}); err != nil {
		t.Fatalf("DodajModel: %v", err)
	}

	// 1. Poprawny plik przechodzi weryfikacje startowa.
	if err := r.ZweryfikujStartAplikacji("test-slm", plikWag); err != nil {
		t.Fatalf("poprawny plik wag powinien przejsc weryfikacje: %v", err)
	}

	// 2. Celowa podmiana JEDNEGO bajtu wag — start musi zostac zablokowany!
	zawartosc[len(zawartosc)-1] ^= 0x01
	if err := os.WriteFile(plikWag, zawartosc, 0o600); err != nil {
		t.Fatalf("zapis zmodyfikowanego pliku: %v", err)
	}
	if err := r.ZweryfikujStartAplikacji("test-slm", plikWag); err == nil {
		t.Fatal("podmiana 1 bajtu wag nie zablokowala startu aplikacji!")
	}
}

func TestPowiazanieAdapteraLoRAIZbioruEwaluacyjnego(t *testing.T) {
	r := RejestrModeli{Wersja: "1.0"}
	_ = r.DodajModel(WpisModelu{
		ID: "qwen3-4b-neo", Profil: "neo", RepozytoriumHF: "Qwen/Qwen3-4B-GGUF",
		RewizjaCommit: "bc640142c66e1fdd12af0bd68f40445458f3869b", Plik: "m.gguf",
		SHA256: strings.Repeat("b", 64), Licencja: "Apache-2.0",
		LinkLicencji: "https://example.invalid/lic", DataWeryfikacji: "2026-12-29",
		Wlasciciel: "zespol", Status: "zatwierdzony",
	})

	if err := r.DodajAdapter(WpisAdapteraLoRA{
		ID: "lora-faktury-v1", ModelBazowyID: "nieistniejacy", Plik: "a.gguf",
		SHA256: strings.Repeat("c", 64), ZestawEwaluacyjny: "eval-faktury-50.json", Licencja: "Apache-2.0",
	}); err == nil {
		t.Fatal("adapter wskazujacy na nieistniejacy model bazowy powinien zostac odrzucony")
	}

	if err := r.DodajAdapter(WpisAdapteraLoRA{
		ID: "lora-faktury-v1", ModelBazowyID: "qwen3-4b-neo", Plik: "a.gguf",
		SHA256: strings.Repeat("c", 64), ZestawEwaluacyjny: "eval-faktury-50.json", Licencja: "Apache-2.0",
	}); err != nil {
		t.Fatalf("poprawny adapter powinien zostac zarejestrowany: %v", err)
	}
}

func TestPodpisEd25519WykrywaManipulacjeRejestrem(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	r := RejestrModeli{Wersja: "1.0"}
	podpisany, err := PodpiszRejestr(r, priv)
	if err != nil {
		t.Fatalf("PodpiszRejestr: %v", err)
	}
	if _, err := ZweryfikujPodpisRejestru(podpisany, pub); err != nil {
		t.Fatalf("poprawny podpis odrzucony: %v", err)
	}

	// Manipulacja 1 bajtem payloadu musi uniewaznic podpis.
	podpisany.PayloadJSON[0] ^= 0x01
	if _, err := ZweryfikujPodpisRejestru(podpisany, pub); err == nil {
		t.Fatal("weryfikator Ed25519 nie wykryl manipulacji rejestrem!")
	}
}

func TestWygenerujSBOMZawieraZarejestrowaneModele(t *testing.T) {
	r := RejestrModeli{Wersja: "1.0"}
	_ = r.DodajModel(WpisModelu{
		ID: "qwen3-4b-neo", Profil: "neo", RepozytoriumHF: "Qwen/Qwen3-4B-GGUF",
		RewizjaCommit: "bc640142c66e1fdd12af0bd68f40445458f3869b", Plik: "Qwen3-4B-Q4_K_M.gguf",
		SHA256: strings.Repeat("d", 64), Licencja: "Apache-2.0",
		LinkLicencji: "https://example.invalid/lic", DataWeryfikacji: "2026-12-29",
		Wlasciciel: "zespol", Status: "zatwierdzony",
	})
	sbom := WygenerujSBOM(r)
	znaleziono := false
	for _, s := range sbom {
		if s.Typ == "machine-learning-model" && strings.Contains(s.Nazwa, "Qwen3-4B-Q4_K_M.gguf") {
			znaleziono = true
		}
	}
	if !znaleziono {
		t.Fatalf("SBOM nie zawiera zarejestrowanego modelu ML: %+v", sbom)
	}
}
```

</details>

Uruchomienie z katalogu `14-supply-chain-i-governance-modeli/code/01-modelctl-rejestr/`:

```console
go vet ./... && go test -v ./... && go run .
```

```text
# Przykładowe wyjście (Apple M4 Pro, go 1.27.4, darwin/arm64)
=== RUN   TestBlokadaRewizjiMainILicencjiNiepermisywnej
--- PASS: TestBlokadaRewizjiMainILicencjiNiepermisywnej (0.00s)
=== RUN   TestPodmianaJednegoBajtuWagBlokujeStartAplikacji
--- PASS: TestPodmianaJednegoBajtuWagBlokujeStartAplikacji (0.00s)
=== RUN   TestPowiazanieAdapteraLoRAIZbioruEwaluacyjnego
--- PASS: TestPowiazanieAdapteraLoRAIZbioruEwaluacyjnego (0.00s)
=== RUN   TestPodpisEd25519WykrywaManipulacjeRejestrem
--- PASS: TestPodpisEd25519WykrywaManipulacjeRejestrem (0.00s)
=== RUN   TestWygenerujSBOMZawieraZarejestrowaneModele
--- PASS: TestWygenerujSBOMZawieraZarejestrowaneModele (0.00s)
PASS
ok  	modelctl_rejestr	0.219s
```

## Ćwiczenia

1. **Test mutacyjny weryfikacji SHA-256:** W `code/01-modelctl-rejestr/main.go` zmień warunek `if aktualny != m.SHA256` na `if false && aktualny != m.SHA256` i uruchom `go test -v ./...`. Potwierdź, że `TestPodmianaJednegoBajtuWagBlokujeStartAplikacji` pada, a potem cofnij zmianę.
2. **Rozszerzenie walidatora na status `wycofany`:** Napisz krótki test sprawdzający, że po zmianie `Status` z `"zatwierdzony"` na `"wycofany"` funkcja `ZweryfikujStartAplikacji` blokuje start aplikacji nawet wtedy, gdy plik wag ma w 100% poprawny SHA-256.

<details>
<summary>Rozwiązania referencyjne</summary>

1. Po wyłączeniu porównania SHA-256 test `TestPodmianaJednegoBajtuWagBlokujeStartAplikacji` pada z komunikatem `podmiana 1 bajtu wag nie zablokowala startu aplikacji!`.
2. W `ZweryfikujStartAplikacji` warunek `if m.Status != "zatwierdzony"` stoi przed liczeniem SHA-256 — dzięki temu wycofany model (np. ze względu na wykrytą regresję lub spór licencyjny) jest natychmiast blokowany bez konieczności kasowania pliku z dysku.

</details>

## Ściągawka

| Element | Zasada | Jak weryfikujemy |
|---|---|---|
| Rewizja HF | Wyłącznie 40-znakowy commit SHA-1 | Regex `^[0-9a-f]{40}$` w `WalidujWpisModelu` |
| Wagi `.gguf` | Strumieniowy SHA-256 przy starcie | `PoliczSHA256Pliku` + `ZweryfikujStartAplikacji` |
| Rejestr | Podpisany Ed25519 + licencje Commercial-Safe | `ZweryfikujPodpisRejestru` + `DozwoloneLicencje` |
| Zależności | Pinowanie + SBOM + skan podatności | `WygenerujSBOM` + `govulncheck ./...` |

## Podsumowanie

1. Pinowanie dokładnego commitu HF i weryfikacja SHA-256 przy starcie eliminują ryzyko cichej podmiany lub uszkodzenia wag na serwerze klienta.
2. Podpis kryptograficzny Ed25519 chroni sam rejestr przed manipulacją, ale nigdy nie zastępuje testów jakościowych i ewaluacji.
3. Połączenie generatora SBOM (binarka + wagi ML) z cyklicznym skanem `govulncheck` wychwytuje także podatności w samej bibliotece standardowej kompilatora Go.

---

**Poprzednia lekcja:** [Moduł 13, Lekcja 4: MLS (klauzule tajności), szyfrowanie i Crypto-Shredding](../13-bezpieczenstwo-wiedzy-firmowej/04-mls-klauzule-tajnosci-szyfrowanie-i-crypto-shredding.md) · **Następna lekcja:** [2. Środowiska dev/staging/prod, atomowy rollback i wdrożenia air-gapped (`modelctl`)](02-promocja-rollback-i-airgap.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
