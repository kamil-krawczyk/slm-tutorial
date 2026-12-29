// plik: 01-audyt-hf/main_test.go
package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOcenRepozytorium(t *testing.T) {
	bezpieczny := OdpowiedzHF{
		ID:   "Qwen/Qwen3-4B-GGUF",
		SHA:  "abc123",
		Tags: []string{"license:apache-2.0"},
		Siblings: []PlikRepo{
			{Nazwa: "README.md", RozmiarB: 1024},
			{Nazwa: "Qwen3-4B-Q4_K_M.gguf", RozmiarB: 2_500_000_000},
		},
	}
	r := OcenRepozytorium(bezpieczny)
	if !r.CommercialSafe || r.Licencja != "apache-2.0" || len(r.PlikiGGUF) != 1 {
		t.Errorf("nieoczekiwany wynik dla Apache 2.0: %+v", r)
	}

	restrykcyjny := OdpowiedzHF{ID: "meta-llama/Llama-3.2-3B-Instruct"}
	restrykcyjny.CardData.License = "llama3.2"
	r2 := OcenRepozytorium(restrykcyjny)
	if r2.CommercialSafe {
		t.Errorf("licencja llama3.2 nie powinna być oznaczona jako Commercial-Safe")
	}

	brak := OdpowiedzHF{ID: "anon/model-bez-licencji"}
	r3 := OcenRepozytorium(brak)
	if r3.CommercialSafe {
		t.Errorf("model bez licencji nie powinien być oznaczony jako Commercial-Safe")
	}
}

func TestPobierzMetadaneHF(t *testing.T) {
	serwer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(`{"id":"test/model","sha":"123","cardData":{"license":"mit"},"siblings":[{"rfilename":"m.gguf","size":1000}]}`))
		if err != nil {
			t.Errorf("błąd zapisu: %v", err)
		}
	}))
	defer serwer.Close()

	odp, err := PobierzMetadaneHF(context.Background(), serwer.Client(), serwer.URL, "test/model")
	if err != nil {
		t.Fatalf("PobierzMetadaneHF zwróciło błąd: %v", err)
	}
	if odp.CardData.License != "mit" || len(odp.Siblings) != 1 {
		t.Errorf("nieoczekiwana odpowiedź: %+v", odp)
	}
}
