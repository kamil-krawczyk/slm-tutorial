// plik: 04-mls-i-szyfrowanie/main_test.go
package main

import (
	"strings"
	"testing"
)

func TestBellLaPadulaNoReadUpNoWriteDownIKompartmenty(t *testing.T) {
	analitykPoufne := PoswiadczenieMLS{
		Uzytkownik:   "kpt.kowalski",
		Klauzula:     Poufne,
		Kompartmenty: map[string]bool{"OPS_ALPHA": true},
	}
	dokPoufneAlpha := EtykietaMLS{Klauzula: Poufne, Kompartmenty: []string{"OPS_ALPHA"}}
	dokPoufneBravo := EtykietaMLS{Klauzula: Poufne, Kompartmenty: []string{"OPS_BRAVO"}}
	dokTajneAlpha := EtykietaMLS{Klauzula: Tajne, Kompartmenty: []string{"OPS_ALPHA"}}
	celJawny := EtykietaMLS{Klauzula: Jawne}

	if !MozeCzytac(analitykPoufne, dokPoufneAlpha) {
		t.Fatalf("oczekiwano dostepu do POUFNE/OPS_ALPHA")
	}
	if MozeCzytac(analitykPoufne, dokPoufneBravo) {
		t.Fatalf("BLAD_KOMPARTMENTU: uzytkownik bez OPS_BRAVO nie moze czytac dokumentu")
	}
	if MozeCzytac(analitykPoufne, dokTajneAlpha) {
		t.Fatalf("BLAD_NO_READ_UP: uzytkownik POUFNE nie moze czytac TAJNE")
	}
	if MozeZapisac(analitykPoufne, celJawny) {
		t.Fatalf("BLAD_NO_WRITE_DOWN: sesja POUFNE nie moze zapisywac do domeny JAWNE")
	}
	if !MozeZapisac(analitykPoufne, dokTajneAlpha) {
		t.Fatalf("sesja POUFNE powinna moc zapisywac w gore (do TAJNE)")
	}
}

func TestHighWatermarkEskalujeKlauzuleAdapteraLoRA(t *testing.T) {
	zbior := []EtykietaMLS{
		{Klauzula: Jawne},
		{Klauzula: Poufne, Kompartmenty: []string{"OPS_ALPHA"}},
		{Klauzula: Tajne, Kompartmenty: []string{"SIGINT"}},
	}
	wynik := WyliczHighWatermark(zbior)
	if wynik.Klauzula != Tajne {
		t.Fatalf("oczekiwano eskalacji high-watermark do TAJNE, otrzymano %s", wynik.Klauzula)
	}
	if len(wynik.Kompartmenty) != 2 || wynik.Kompartmenty[0] != "OPS_ALPHA" || wynik.Kompartmenty[1] != "SIGINT" {
		t.Fatalf("niepoprawna suma kompartmentow: %v", wynik.Kompartmenty)
	}
}

func TestEnklawaAESGCMOchronaAADICryptoShredding(t *testing.T) {
	enklawa, err := NowaEnklawaSzyfrowana()
	if err != nil {
		t.Fatalf("NowaEnklawaSzyfrowana: %v", err)
	}

	etykietaTajna := EtykietaMLS{Klauzula: Tajne, Kompartmenty: []string{"CRYPTO"}}
	if err := enklawa.Zapisz("DOC-900", etykietaTajna, []byte("Wspolrzedne wezla zapasowego: 52.22N")); err != nil {
		t.Fatalf("Zapisz: %v", err)
	}

	// 1. Odmowa MLS dla nizszej klauzuli
	nizszy := PoswiadczenieMLS{Uzytkownik: "por.nowak", Klauzula: Poufne, Kompartmenty: map[string]bool{"CRYPTO": true}}
	if _, err := enklawa.Odczytaj(nizszy, "DOC-900"); err == nil || !strings.Contains(err.Error(), "ODMOWA_MLS") {
		t.Fatalf("oczekiwano ODMOWA_MLS, otrzymano: %v", err)
	}

	// 2. Poprawny odczyt dla uprawnionego
	uprawniony := PoswiadczenieMLS{Uzytkownik: "plk.wisniewski", Klauzula: Tajne, Kompartmenty: map[string]bool{"CRYPTO": true}}
	jawny, err := enklawa.Odczytaj(uprawniony, "DOC-900")
	if err != nil || !strings.Contains(string(jawny), "52.22N") {
		t.Fatalf("oczekiwano odszyfrowanej tresci, err=%v, tresc=%q", err, string(jawny))
	}

	// 3. Dowod ochrony AAD: proba cichego obnizenia klauzuli w metadanych psuje weryfikacje GCM
	rek := enklawa.rekordy["DOC-900"]
	rek.Etykieta.Klauzula = Jawne
	enklawa.rekordy["DOC-900"] = rek
	if _, err := enklawa.Odczytaj(uprawniony, "DOC-900"); err == nil {
		t.Fatalf("podmiana klauzuli w metadanych musi zlamac integralnosc AES-GCM AAD!")
	}
	rek.Etykieta.Klauzula = Tajne
	enklawa.rekordy["DOC-900"] = rek

	// 4. Crypto-shredding: zniszczenie klucza TAJNE czyni rekord nieodtwarzalnym natychmiast!
	enklawa.ZniszczKluczKlauzuli(Tajne)
	if _, err := enklawa.Odczytaj(uprawniony, "DOC-900"); err == nil || !strings.Contains(err.Error(), "CRYPTO_SHREDDED") {
		t.Fatalf("oczekiwano CRYPTO_SHREDDED po zniszczeniu klucza, otrzymano: %v", err)
	}
}
