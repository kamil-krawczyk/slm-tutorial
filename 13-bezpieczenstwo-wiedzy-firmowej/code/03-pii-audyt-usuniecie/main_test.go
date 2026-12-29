// plik: 03-pii-audyt-usuniecie/main_test.go
package main

import (
	"strings"
	"testing"
	"time"
)

func TestWalidatorySumKontrolnychPII(t *testing.T) {
	// Zmyslone dane testowe z poprawnymi sumami kontrolnymi.
	if !PoprawnyPESEL("90010100122") {
		t.Fatal("poprawny testowy PESEL odrzucony")
	}
	if PoprawnyPESEL("90010100123") {
		t.Fatal("PESEL z bledna cyfra kontrolna przeszedl walidacje")
	}
	if !PoprawnyNIP("123-456-32-18") {
		t.Fatal("poprawny testowy NIP odrzucony")
	}
	if PoprawnyNIP("123-456-32-19") {
		t.Fatal("NIP z bledna suma kontrolna przeszedl walidacje")
	}
	if !PoprawnaKartaLuhn("4532 0151 1283 0366") {
		t.Fatal("poprawny testowy numer karty (Luhn) odrzucony")
	}
	if PoprawnaKartaLuhn("4532 0151 1283 0367") {
		t.Fatal("bledny numer karty przeszedl algorytm Luhna")
	}
	if !PoprawnyPolskiIBAN("PL61 1090 1014 0000 0712 1981 2874") {
		t.Fatal("poprawny testowy polski IBAN (mod 97) odrzucony")
	}
	if PoprawnyPolskiIBAN("PL62 1090 1014 0000 0712 1981 2874") {
		t.Fatal("bledny polski IBAN przeszedl walidacje mod 97")
	}
}

func TestMaskowaniePIINieNiszczyZwyklychNumerowZamowien(t *testing.T) {
	v := NowyPIIVault("hr_rodo")
	wejscie := "Zamowienie 99999999991 (11 cyfr, ale nie PESEL) dla PESEL 90010100122 i NIP 123-456-32-18, konto PL61 1090 1014 0000 0712 1981 2874, mail jan@alfa.example."
	out := v.Zanonimizuj(wejscie)

	if !strings.Contains(out, "99999999991") {
		t.Fatalf("falszywy alarm: zamaskowano zwykly numer zamowienia: %s", out)
	}
	for _, zakazany := range []string{"90010100122", "123-456-32-18", "1090 1014", "jan@alfa.example"} {
		if strings.Contains(out, zakazany) {
			t.Fatalf("WYCIEK PII: w zamaskowanym tekscie pozostalo %q: %s", zakazany, out)
		}
	}
}

func TestOdtwarzaniePIITylkoDlaUprawnionychRol(t *testing.T) {
	v := NowyPIIVault("hr_rodo", "audytor_pii")
	zamaskowany := v.Zanonimizuj("PESEL 90010100122, email anna@alfa.example")

	// Zwykly pracownik nie moze odtworzyc PII.
	dlaPracownika, ok := v.Odtworz(zamaskowany, []string{"pracownik"})
	if ok || strings.Contains(dlaPracownika, "90010100122") {
		t.Fatalf("nieuprawniona rola odtworzyla PII: ok=%v, tekst=%s", ok, dlaPracownika)
	}

	// Rola hr_rodo odtwarza oryginal.
	dlaHR, ok := v.Odtworz(zamaskowany, []string{"pracownik", "hr_rodo"})
	if !ok || !strings.Contains(dlaHR, "90010100122") || !strings.Contains(dlaHR, "anna@alfa.example") {
		t.Fatalf("uprawniona rola hr_rodo nie odtworzyla PII: ok=%v, tekst=%s", ok, dlaHR)
	}
}

func TestDeterministyczneTokenyDlaPowtarzajacegoSiePII(t *testing.T) {
	v := NowyPIIVault("hr_rodo")
	out := v.Zanonimizuj("Nadawca: jan@alfa.example. Kopia do: jan@alfa.example.")
	if strings.Count(out, "<PII_EMAIL_1>") != 2 {
		t.Fatalf("ten sam email powinien otrzymac ten sam token w obu miejscach: %s", out)
	}
}

func TestLogAudytowyWykrywaRecznaModyfikacjeIUsuniecie(t *testing.T) {
	log := &LogAudytowy{}
	log.Dopisz(WpisAudytowy{CzasUTC: "2026-12-29T10:00:00Z", Zdarzenie: "ZAPYTANIE_RAG", UserID: "jan", TenantID: "alfa", ModelDigest: "sha256:abc", OdpowiedzZamaskowana: "OK [1]"})
	log.Dopisz(WpisAudytowy{CzasUTC: "2026-12-29T10:01:00Z", Zdarzenie: "ZAPYTANIE_RAG", UserID: "anna", TenantID: "alfa", ModelDigest: "sha256:abc", OdpowiedzZamaskowana: "OK [2]"})

	if err := log.ZweryfikujLancuch(); err != nil {
		t.Fatalf("poprawny lancuch nie przeszedl weryfikacji: %v", err)
	}

	// Atakujacy zmienia odpowiedz w pierwszym wpisie.
	log.wpisy[0].OdpowiedzZamaskowana = "ZMIENIONA_TRESC"
	if err := log.ZweryfikujLancuch(); err == nil {
		t.Fatal("weryfikator nie wykryl recznej modyfikacji wpisu w logu audytowym!")
	}
}

func TestLogAudytowyWykrywaPodmianePoprzedniegoHasha(t *testing.T) {
	log := &LogAudytowy{}
	log.Dopisz(WpisAudytowy{CzasUTC: "2026-12-29T10:00:00Z", UserID: "jan", OdpowiedzZamaskowana: "A"})
	log.Dopisz(WpisAudytowy{CzasUTC: "2026-12-29T10:01:00Z", UserID: "anna", OdpowiedzZamaskowana: "B"})

	// Atakujacy usuwa pierwszy wpis i przelicza tylko hash drugiego bez zachowania genesis.
	log.wpisy = log.wpisy[1:]
	if err := log.ZweryfikujLancuch(); err == nil {
		t.Fatal("weryfikator nie wykryl usuniecia wpisu z poczatku logu!")
	}
}

func TestIdempotentnaReindeksacjaPrzyrostowaPoSHA256(t *testing.T) {
	mag := NowyMagazynWiedzyRODO(NowyPIIVault("hr_rodo"), &LogAudytowy{})
	doc := DokumentFirmowy{
		DocID: "POL-1", TenantID: "alfa", Role: []string{"pracownik"},
		Tresc: "Regulamin zdalnej pracy: 2 dni w tygodniu.",
	}

	if s := mag.IndeksujDokument(doc); s != "dodano" {
		t.Fatalf("pierwsza indeksacja: oczekiwano dodano, bylo %s", s)
	}
	if s := mag.IndeksujDokument(doc); s != "pominieto" {
		t.Fatalf("ponowna indeksacja bez zmian powinna zwrocic pominieto, bylo %s", s)
	}

	doc.Tresc = "Regulamin zdalnej pracy: 3 dni w tygodniu."
	if s := mag.IndeksujDokument(doc); s != "zaktualizowano" {
		t.Fatalf("zmieniona tresc powinna zwrocic zaktualizowano, bylo %s", s)
	}
}

func TestPrawoDoUsunieciaCzysciIndeksFTSICacheBezUszkodzeniaAudytu(t *testing.T) {
	vault := NowyPIIVault("hr_rodo")
	audyt := &LogAudytowy{}
	mag := NowyMagazynWiedzyRODO(vault, audyt)
	teraz := time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)

	mag.IndeksujDokument(DokumentFirmowy{
		DocID: "KANDYDAT-77", TenantID: "alfa", Role: []string{"hr_rodo"},
		Tresc: "Aplikacja kandydata z unikalnym kodem KANDYDAT77, PESEL 90010100122.",
	})

	// Pierwsze zapytanie trafia do indeksu i wypelnia cache.
	znalezione, odp := mag.SzukajFTS("rekruter", "alfa", []string{"hr_rodo"}, "kandydat77", "sha256:7485fe6f", "lora-v1", teraz)
	if len(znalezione) != 1 || strings.Contains(odp, "90010100122") {
		t.Fatalf("niepoprawny wynik przed usunieciem: len=%d, odp=%s", len(znalezione), odp)
	}

	// Wykonujemy prawo do usuniecia (RODO art. 17 — mechanizm techniczny).
	if err := mag.UsunDokument("KANDYDAT-77", "admin.rodo", "alfa", teraz.Add(time.Minute)); err != nil {
		t.Fatalf("UsunDokument: %v", err)
	}

	// Zapytanie po usunieciu nie moze zwrocic dokumentu ani z indeksu, ani z cache!
	poUsunieciu, odpPo := mag.SzukajFTS("rekruter", "alfa", []string{"hr_rodo"}, "kandydat77", "sha256:7485fe6f", "lora-v1", teraz.Add(2*time.Minute))
	if len(poUsunieciu) != 0 || odpPo != "Brak wynikow." {
		t.Fatalf("dokument nadal wraca po usunieciu (indeks lub cache): len=%d, odp=%q", len(poUsunieciu), odpPo)
	}

	// Log audytowy nadal jest spojny i zawiera 0 surowych danych PII.
	if err := audyt.ZweryfikujLancuch(); err != nil {
		t.Fatalf("lancuch audytowy uszkodzony po usunieciu dokumentu: %v", err)
	}
	for _, w := range audyt.wpisy {
		if strings.Contains(w.OdpowiedzZamaskowana, "90010100122") {
			t.Fatalf("WYCIEK PII w logu audytowym: %+v", w)
		}
	}
}

func TestIzolacjaNajemcowIRolWMagazynieRODO(t *testing.T) {
	mag := NowyMagazynWiedzyRODO(NowyPIIVault("hr_rodo"), &LogAudytowy{})
	teraz := time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)

	mag.IndeksujDokument(DokumentFirmowy{
		DocID: "TAJNE-ALFA", TenantID: "alfa", Role: []string{"zarzad"},
		Tresc: "Tajny raport finansowy kwartalny.",
	})

	// Pracownik firmy beta nie moze zobaczyc dokumentu firmy alfa nawet z rola zarzad.
	wBeta, _ := mag.SzukajFTS("prezes.beta", "beta", []string{"zarzad"}, "raport", "sha256:7485fe6f", "brak", teraz)
	if len(wBeta) != 0 {
		t.Fatalf("wyciek miedzy najemcami: %+v", wBeta)
	}

	// Zwykly pracownik firmy alfa nie moze zobaczyc dokumentu zarzadu.
	wAlfa, _ := mag.SzukajFTS("jan.alfa", "alfa", []string{"pracownik"}, "raport", "sha256:7485fe6f", "brak", teraz)
	if len(wAlfa) != 0 {
		t.Fatalf("wyciek miedzy rolami: %+v", wAlfa)
	}
}

func TestAktualizacjaDokumentuUniewazniaStaryCache(t *testing.T) {
	mag := NowyMagazynWiedzyRODO(NowyPIIVault("hr_rodo"), &LogAudytowy{})
	teraz := time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)

	mag.IndeksujDokument(DokumentFirmowy{
		DocID: "LIM-1", TenantID: "alfa", Role: []string{"pracownik"},
		Tresc: "Limit delegacji wynosi 1000 PLN.",
	})
	_, przed := mag.SzukajFTS("jan", "alfa", []string{"pracownik"}, "delegacji", "sha256:7485fe6f", "brak", teraz)
	if !strings.Contains(przed, "1000 PLN") {
		t.Fatalf("oczekiwano 1000 PLN przed aktualizacja, otrzymano %q", przed)
	}

	// Aktualizacja dokumentu musi uniewaznic wpis w cache.
	mag.IndeksujDokument(DokumentFirmowy{
		DocID: "LIM-1", TenantID: "alfa", Role: []string{"pracownik"},
		Tresc: "Limit delegacji wynosi 1500 PLN.",
	})
	_, po := mag.SzukajFTS("jan", "alfa", []string{"pracownik"}, "delegacji", "sha256:7485fe6f", "brak", teraz.Add(time.Minute))
	if !strings.Contains(po, "1500 PLN") {
		t.Fatalf("cache nie zostal uniewazniony po aktualizacji dokumentu: %q", po)
	}
}

func TestUsuniecieNieistniejacegoDokumentuZwracaBlad(t *testing.T) {
	mag := NowyMagazynWiedzyRODO(NowyPIIVault("hr_rodo"), &LogAudytowy{})
	if err := mag.UsunDokument("BRAK-404", "admin", "alfa", time.Now().UTC()); err == nil {
		t.Fatal("usuniecie nieistniejacego dokumentu powinno zwrocic blad")
	}
}
