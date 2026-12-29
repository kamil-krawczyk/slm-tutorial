// plik: 01-scenopis-json/main_test.go
package main

import (
	"testing"
)

func przykladowyScenopis() ScenopisOdcinka {
	return ScenopisOdcinka{
		TytulOdcinka: "Prywatne SLM w 60 sekund",
		OpisYouTube:  "Jak małe modele działają offline.",
		PomyslMiniat: "Laptop + kłódka + 0 PLN",
		Sceny: []Scena{
			{
				ID:             "s01",
				Narration:      "Małe modele językowe działają w całości na twoim laptopie bez chmury.",
				Headline:       "SLM w 100% offline",
				BulletPoints:   []string{"Zero chmury", "Pełna prywatność"},
				VisualType:     "slide",
				SvgOrPrompt:    "Ikona laptopa z tarczą prywatności",
				AnimationStyle: "fade",
			},
			{
				ID:             "s02",
				Narration:      "Kwantyzacja czterobitowa zmniejsza pamięć modelu nawet czterokrotnie bez dużej straty.",
				Headline:       "Kwantyzacja Q4_K_M",
				BulletPoints:   []string{"2.3 GiB dla 4B", "Szybkość Metal GPU"},
				VisualType:     "diagram",
				SvgOrPrompt:    "Porównanie słupków FP16 vs Q4_K_M",
				AnimationStyle: "slide_up",
			},
		},
	}
}

func TestWalidujScenopisPoprawny(t *testing.T) {
	if err := WalidujScenopis(przykladowyScenopis()); err != nil {
		t.Fatalf("oczekiwano poprawnego scenopisu, błąd: %v", err)
	}
}

func TestWalidujScenopisOdrzucaBledy(t *testing.T) {
	zly := przykladowyScenopis()
	zly.Sceny[1].ID = "s01" // duplikat ID
	if err := WalidujScenopis(zly); err == nil {
		t.Errorf("duplikat ID sceny powinien zostać odrzucony")
	}

	zlyTyp := przykladowyScenopis()
	zlyTyp.Sceny[0].VisualType = "hologram"
	if err := WalidujScenopis(zlyTyp); err == nil {
		t.Errorf("niedozwolony visual_type powinien zostać odrzucony")
	}

	zaKrotka := przykladowyScenopis()
	zaKrotka.Sceny[0].Narration = "Za krótko."
	if err := WalidujScenopis(zaKrotka); err == nil {
		t.Errorf("narracja poniżej 5 słów powinna zostać odrzucona")
	}
}
