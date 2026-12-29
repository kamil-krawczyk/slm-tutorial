// plik: 02-modelctl-promocja-airgap/main_test.go
package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestBramkaEwaluacyjnaBlokujeSlabyModel(t *testing.T) {
	tmp := t.TempDir()
	plik := filepath.Join(tmp, "m.gguf")
	_ = os.WriteFile(plik, []byte("GGUF-SLABY"), 0o600)
	h, _ := policzSHA256(plik)

	s := NowyStanSrodowisk()
	slaby := WydanieModelu{
		WersjaWydania: "v-slaba", ModelID: "qwen3-4b", PlikWag: "m.gguf", SHA256Wag: h,
		Licencja: "Apache-2.0",
		Ewaluacja: WynikBramkiEwaluacyjnej{
			ZestawID: "golden-50", Accuracy: 0.82, ZeroWyciekowACL: true, ZeroBledowJSON: true,
		},
	}
	if err := s.ZarejestrujWDev(slaby, plik); err != nil {
		t.Fatalf("ZarejestrujWDev: %v", err)
	}
	if err := s.Promuj("dev", "staging", 0.90); err == nil {
		t.Fatal("model z accuracy 0.82 nie powinien przejsc bramki 0.90")
	}
}

func TestRollbackPrzywracaDokladniePoprzednieWydanieIWyniki(t *testing.T) {
	tmp := t.TempDir()
	p1 := filepath.Join(tmp, "m1.gguf")
	p2 := filepath.Join(tmp, "m2.gguf")
	_ = os.WriteFile(p1, []byte("GGUF-WERSJA-1"), 0o600)
	_ = os.WriteFile(p2, []byte("GGUF-WERSJA-2"), 0o600)
	h1, _ := policzSHA256(p1)
	h2, _ := policzSHA256(p2)

	s := NowyStanSrodowisk()
	v1 := WydanieModelu{
		WersjaWydania: "2026.12.1", ModelID: "qwen3-4b", PlikWag: "m1.gguf", SHA256Wag: h1,
		AdapterID: "lora-v1", PromptHash: "prompt-sha-1", Licencja: "Apache-2.0",
		Ewaluacja: WynikBramkiEwaluacyjnej{ZestawID: "golden-50", Accuracy: 0.94, ZeroWyciekowACL: true, ZeroBledowJSON: true},
	}
	v2 := WydanieModelu{
		WersjaWydania: "2026.12.2", ModelID: "qwen3-4b", PlikWag: "m2.gguf", SHA256Wag: h2,
		AdapterID: "lora-v2", PromptHash: "prompt-sha-2", Licencja: "Apache-2.0",
		Ewaluacja: WynikBramkiEwaluacyjnej{ZestawID: "golden-50", Accuracy: 0.96, ZeroWyciekowACL: true, ZeroBledowJSON: true},
	}

	// Promocja v1 -> prod, potem v2 -> prod.
	if err := s.ZarejestrujWDev(v1, p1); err != nil {
		t.Fatal(err)
	}
	if err := s.Promuj("dev", "staging", 0.90); err != nil {
		t.Fatal(err)
	}
	if err := s.Promuj("staging", "prod", 0.90); err != nil {
		t.Fatal(err)
	}

	if err := s.ZarejestrujWDev(v2, p2); err != nil {
		t.Fatal(err)
	}
	if err := s.Promuj("dev", "staging", 0.90); err != nil {
		t.Fatal(err)
	}
	if err := s.Promuj("staging", "prod", 0.90); err != nil {
		t.Fatal(err)
	}
	if s.Aktywne["prod"].WersjaWydania != "2026.12.2" {
		t.Fatalf("oczekiwano prod=2026.12.2, otrzymano %s", s.Aktywne["prod"].WersjaWydania)
	}

	// Atomowy rollback jednym wywolaniem przywraca dokladnie v1 (model + adapter + prompt + metryki).
	przywrocone, err := s.WycofajProd()
	if err != nil {
		t.Fatalf("WycofajProd: %v", err)
	}
	if przywrocone != v1 || s.Aktywne["prod"] != v1 {
		t.Fatalf("rollback nie przywrocil dokladnie v1: %+v vs %+v", przywrocone, v1)
	}
}

func TestPaczkaOfflineWykrywaPodmianeJednegoBajtu(t *testing.T) {
	tmp := t.TempDir()
	wagi := filepath.Join(tmp, "qwen3-4b.gguf")
	_ = os.WriteFile(wagi, []byte("GGUF-AIRGAPPED-PAYLOAD"), 0o600)
	h, _ := policzSHA256(wagi)

	v := WydanieModelu{
		WersjaWydania: "2026.12.1", ModelID: "qwen3-4b", PlikWag: "qwen3-4b.gguf",
		SHA256Wag: h, Licencja: "Apache-2.0",
	}
	paczka := filepath.Join(tmp, "paczka")
	if err := ZbudujPaczkeOffline(paczka, v, wagi); err != nil {
		t.Fatalf("ZbudujPaczkeOffline: %v", err)
	}
	if _, err := ZweryfikujPaczkeOffline(paczka); err != nil {
		t.Fatalf("poprawna paczka offline powinna przejsc weryfikacje: %v", err)
	}

	// Celowa podmiana 1 bajtu wag w paczce offline.
	celWag := filepath.Join(paczka, "qwen3-4b.gguf")
	dane, _ := os.ReadFile(celWag)
	dane[0] ^= 0xFF
	_ = os.WriteFile(celWag, dane, 0o600)

	if _, err := ZweryfikujPaczkeOffline(paczka); err == nil {
		t.Fatal("weryfikator paczki offline nie wykryl podmiany 1 bajtu!")
	}
}

func TestTransportAirGappedBlokujeTelemetrieIZewnetrznePobieranie(t *testing.T) {
	// Lokalny serwer na 127.0.0.1 musi dzialac (sidecar llama-server).
	lokalny := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer lokalny.Close()

	klient := &http.Client{Transport: TransportAirGapped{}}

	resp, err := klient.Get(lokalny.URL)
	if err != nil {
		t.Fatalf("polaczenie do lokalnego sidecara 127.0.0.1 powinno byc dozwolone: %v", err)
	}
	resp.Body.Close()

	// Kazda proba wyjscia na zewnatrz (telemetria / pobieranie wag z HF) musi zostac zablokowana!
	if _, err := klient.Get("https://huggingface.co/Qwen/Qwen3-4B-GGUF/resolve/main/model.gguf"); err == nil {
		t.Fatal("TransportAirGapped przepuscil polaczenie zewnetrzne!")
	}
}
