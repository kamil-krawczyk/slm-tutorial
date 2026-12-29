// plik: sprawdz_srodowisko/main_test.go
package main

import "testing"

func TestWczytajKonfiguracje(t *testing.T) {
	testy := []struct {
		nazwa       string
		env         map[string]string
		chceProfil  string
		chceModel   string
		chceBlad    bool
	}{
		{
			nazwa:      "domyslnie_neo",
			env:        map[string]string{},
			chceProfil: "neo",
			chceModel:  profile["neo"].DomyslnyModel,
		},
		{
			nazwa:      "profil_pro_wielkie_litery",
			env:        map[string]string{"SLM_PROFILE": " PRO "},
			chceProfil: "pro",
			chceModel:  profile["pro"].DomyslnyModel,
		},
		{
			nazwa: "nadpisanie_modelu",
			env: map[string]string{
				"SLM_PROFILE": "neo",
				"SLM_MODEL":   "speakleash/Bielik-1.5B-v3.0-Instruct-GGUF",
			},
			chceProfil: "neo",
			chceModel:  "speakleash/Bielik-1.5B-v3.0-Instruct-GGUF",
		},
		{
			nazwa:    "nieznany_profil",
			env:      map[string]string{"SLM_PROFILE": "ultra"},
			chceBlad: true,
		},
	}

	for _, tc := range testy {
		t.Run(tc.nazwa, func(t *testing.T) {
			konf, err := WczytajKonfiguracje(func(k string) string { return tc.env[k] })
			if tc.chceBlad {
				if err == nil {
					t.Fatalf("oczekiwano błędu dla %v, otrzymano nil", tc.env)
				}
				return
			}
			if err != nil {
				t.Fatalf("nieoczekiwany błąd: %v", err)
			}
			if konf.Profil.Nazwa != tc.chceProfil {
				t.Errorf("profil = %q, oczekiwano %q", konf.Profil.Nazwa, tc.chceProfil)
			}
			if konf.Model != tc.chceModel {
				t.Errorf("model = %q, oczekiwano %q", konf.Model, tc.chceModel)
			}
		})
	}
}

func TestCzyRAMWystarczy(t *testing.T) {
	if CzyRAMWystarczy(8.0, profile["pro"]) {
		t.Errorf("8 GiB nie powinno wystarczyć dla profilu pro")
	}
	if !CzyRAMWystarczy(8.0, profile["neo"]) {
		t.Errorf("8 GiB powinno wystarczyć dla profilu neo")
	}
	if !CzyRAMWystarczy(48.0, profile["pro"]) {
		t.Errorf("48 GiB powinno wystarczyć dla profilu pro")
	}
}
