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
