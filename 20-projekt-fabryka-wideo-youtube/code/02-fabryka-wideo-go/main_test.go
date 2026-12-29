// plik: 02-fabryka-wideo-go/main_test.go
package main

import (
	"strings"
	"testing"
)

func TestHashScenyWykrywaZmianeJednejSceny(t *testing.T) {
	s1 := Scena{ID: "s01", Narration: "Pierwsza wersja.", Headline: "SLM", AnimationStyle: "fade"}
	s2 := s1
	s2.Narration = "Poprawiona druga wersja."

	h1 := HashSceny(s1, "marka-v1")
	h1Bis := HashSceny(s1, "marka-v1")
	h2 := HashSceny(s2, "marka-v1")

	if h1 != h1Bis {
		t.Fatalf("hash sceny musi być deterministyczny: %s != %s", h1, h1Bis)
	}
	if h1 == h2 {
		t.Fatalf("zmiana narracji musi unieważnić cache sceny: %s == %s", h1, h2)
	}
}

func TestPetlaSamonaprawczaManim(t *testing.T) {
	niebezpieczny := "import os\nos.system('rm -rf /')\nclass S(Scene):\n def construct(self):\n  self.play(FadeIn(t))"
	if err := WalidujKodManimStatycznie(niebezpieczny); err == nil {
		t.Fatalf("statyczny walidator musi zablokować os.system")
	}

	blednyStart := "class Slajd(Scene):\n    def construct(self):\n        pass"
	naprawiony, proby, err := NaprawKodWPetli(blednyStart, 2, func(_ string, blad string) (string, error) {
		if !strings.Contains(blad, "self.play") {
			t.Errorf("oczekiwano komunikatu o braku self.play, otrzymano: %s", blad)
		}
		return "class Slajd(Scene):\n    def construct(self):\n        self.play(Write(Text('SLM')))", nil
	})
	if err != nil {
		t.Fatalf("pętla samonaprawcza powinna naprawić kod: %v", err)
	}
	if proby != 1 {
		t.Errorf("oczekiwano naprawy w 1 próbie, było %d", proby)
	}
	if !strings.Contains(naprawiony, "self.play") {
		t.Errorf("brak self.play po naprawie: %s", naprawiony)
	}
}

func TestRozdzialyYouTubeIPromptFLUX(t *testing.T) {
	sceny := []WyrenderowanaScena{
		{Scena: Scena{Headline: "Wstęp"}, CzasS: 6.0},
		{Scena: Scena{Headline: "Kwantyzacja"}, CzasS: 8.0},
		{Scena: Scena{Headline: "Podsumowanie"}, CzasS: 5.0},
	}
	roz := GenerujRozdzialyYouTube(sceny)
	if !strings.Contains(roz, "00:00 Wstęp") || !strings.Contains(roz, "00:06 Kwantyzacja") || !strings.Contains(roz, "00:14 Podsumowanie") {
		t.Fatalf("niepoprawne rozdziały YouTube:\n%s", roz)
	}
	// Zakładka xfade 0.4 s na klip gwarantuje, że wideo po (N-1) przejściach jest dłuższe niż audio (zero uciętych końcówek!).
	sumaAudio := 6.0 + 8.0 + 5.0
	sumaWideoPoXfade := DlugoscKlipuSceny(6.0, 0.4) + DlugoscKlipuSceny(8.0, 0.4) + DlugoscKlipuSceny(5.0, 0.4) - 2*0.4
	if sumaWideoPoXfade < sumaAudio {
		t.Fatalf("wideo po xfade (%.2fs) nie może być krótsze niż audio (%.2fs)!", sumaWideoPoXfade, sumaAudio)
	}
	p := FormatujPromptKenBurnsFLUX("laptop with privacy shield")
	if !strings.Contains(p, "#0F172A") || !strings.Contains(p, "no text") {
		t.Errorf("prompt FLUX zgubił stały szablon marki: %s", p)
	}
}

func TestCzyTempoMowyPoprawneWylapujeArtefaktTTS(t *testing.T) {
	zdanie := "Four-bit quantization shrinks model weights four times so it runs smoothly on any laptop."
	if !CzyTempoMowyPoprawne(zdanie, 6.4) {
		t.Errorf("poprawne tempo (14 słów / 6.4s) powinno zostać zaakceptowane")
	}
	if CzyTempoMowyPoprawne(zdanie, 13.2) {
		t.Errorf("artefakt pauzy/chrząknięcia (14 słów / 13.2s) musi wywołać retry TTS")
	}
	if CzyTempoMowyPoprawne(zdanie, 1.5) {
		t.Errorf("ucięte audio (14 słów / 1.5s) musi wywołać retry TTS")
	}
}
