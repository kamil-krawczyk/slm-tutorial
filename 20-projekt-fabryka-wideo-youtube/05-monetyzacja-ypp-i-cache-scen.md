---
id: 14-05-monetyzacja-ypp-i-cache-scen
title: "Monetyzacja YouTube (YPP / JDG), ochrona przed „AI slop” i cache scen w Go"
difficulty: zaawansowany
section: "Moduł 20: Projekt praktyczny — Lokalna Fabryka Wideo na YouTube (100% Free & Commercial-Safe)"
prerequisites:
  - "Moduł 12 (Komercjalizacja i prawo)"
  - "Moduł 20, Lekcja 4 (Automatyczny montaż MP4 w ffmpeg)"
---

## Informacje o module

- **Poziom:** Zaawansowany
- **Cel:** Zaprojektować komercyjnie bezpieczny proces publikacji na YouTube (JDG / **YouTube Partner Program** — zasady oznaczania treści syntetycznych i ochrona przed demonetyzacją za *„masowo powtarzalne treści / AI slop”*) oraz wykorzystać **dyskowy cache scen SHA-256 w Go**, który pozwala poprawić jedną scenę w `scenopis.json` i przerenderować odcinek w ułamku pierwotnego czasu.
- **Wymagany profil sprzętowy:** **NEO (8 GB)** oraz **PRO (48 GB)**.
- **Czas realizacji:** ~30 minut.

## Zasady YouTube Partner Program (YPP): jak zarabiać bezpiecznie i nie wpaść w „AI slop”

Posiadanie w 100% darmowego, komercyjnie bezpiecznego stosu (Apache 2.0 / MIT / LGPL) zdejmuje z ciebie ryzyko sporów o prawa autorskie do kodu i modeli. Zostaje jednak drugi, równie ważny warunek zarabiania w ramach **YouTube Partner Program (YPP)** (np. w jednoosobowej działalności gospodarczej — JDG): **polityki jakościowe samego YouTube**.

YouTube nie zakazuje korzystania z narzędzi AI w produkcji wideo — sam udostępnia twórcom narzędzia AI — ale od 2024–2026 roku bardzo rygorystycznie demonetyzuje kanały spełniające definicję **treści nieautentycznych / masowo powtarzalnych (*inauthentic / repetitious content*, potocznie „AI slop”)**.

### Kiedy trzeba zaznaczyć flagę „Zmienione lub syntetyczne treści” w YouTube Studio?
- **Obowiązkowo zaznaczasz**, gdy film zawiera fotorealistyczną, wygenerowaną lub zmanipulowaną scenę mogącą wprowadzić widza w błąd co do rzeczywistości (np. syntetyczna twarz realnej osoby, fałszywe nagranie prawdziwego wydarzenia, sklonowany głos osoby trzeciej udający nagranie na żywo).
- **Nie wymaga specjalnego ostrzeżenia**, gdy używasz AI jako narzędzia wspomagającego produkcję edukacyjną: generowanie szkicu scenariusza, slajdów wektorowych, wykresów Manim, napisów Whisper czy korekty głośności — a samo zaznaczenie opcji w YouTube Studio **nie odbiera monetyzacji**!

### Cztery reguły *Human-in-the-Loop*, które chronią twój kanał przed demonetyzacją

Zamiast w pełni bezobsługowej „farmy spamu” (`temat → auto-upload bez czytania`), nasz pipeline `SLM Video Studio` z rozmysłem zatrzymuje się na czytelnym dla człowieka pliku **`scenopis.json`**:

1. **Własny wkład merytoryczny na wejściu:** nie wpisujesz do SLM jednego hasła *„zrób film o finansach”*. Dajesz mu **własne notatki, własne pomiary, własne przykłady kodu i własne wnioski** — SLM porządkuje strukturę, a nie zmyśla frazesy z pamięci.
2. **Redakcja `scenopis.json` przez człowieka (3 minuty):** pamiętasz z Lekcji 1, jak `Qwen3-4B` w jednym punkcie napisał niezgrabną kalkę *„mniejszy zanieczyszczenie”*? Krótkie przejrzenie pliku `scenopis.json`, dopracowanie puenty i wyrzucenie powtórzeń podnosi jakość odcinka o dwie klasy!
3. **Unikalny, rozpoznawalny szablon wizualny marki:** własna paleta kolorów, własne diagramy (Ścieżka A: Manim/SVG) zamiast losowych stocków i jednakowych szablonów z generatorów chmurowych.
4. **Czystość prawna wszystkich aktywów (JDG):** w katalogu projektu trzymaj krótki plik `LICENCJE.txt` z listą użytych modeli (Apache 2.0 / MIT), własnym lub licencjonowanym głosem (zero nieautoryzowanego klonowania osób trzecich!) oraz własnym/CC0 podkładem muzycznym (nasz syntetyczny ambient `lavfi` daje 0% ryzyka roszczeń Content ID!).

## Cache scen SHA-256 w Go: błyskawiczna iteracja po edycji 1 sceny

Skoro jako redaktor (*human-in-the-loop*) będziesz poprawiać pojedyncze zdania lub punkty na slajdach w `scenopis.json`, cały system musi reagować w sekundach, a nie w minutach. Jeśli 12-minutowy film ma 20 scen i poprawiasz literówkę wyłącznie na scenie nr 7, ponowne generowanie TTS i renderowanie pozostałych 19 scen byłoby czystym marnotrawstwem czasu.

W naszym `02-fabryka-wideo-go/main.go` każda scena dostaje **deterministyczny odcisk palca SHA-256** (`HashSceny`) policzony z jej treści (`Narration`, `Headline`, `BulletPoints`, `VisualType`, `AnimationStyle`, `SvgOrPrompt`) oraz identyfikatora szablonu marki (`slm-studio-v1-dark-teal`). Dopóki hash sceny się nie zmienił, Go odczytuje gotowe pliki `cache_scen/<id>_<hash>_lufs14.wav`, `_16x9.mp4` i `_9x16.mp4` bezpośrednio z dysku!

### Testy jednostkowe całego modułu (`02-fabryka-wideo-go/main_test.go`)

```go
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
```

### Rzeczywisty dowód przyspieszenia przy edycji 1 sceny (`s02`)

Po zimnym przebiegu z Lekcji 4 (`15,39 s`) zmieniliśmy w `/tmp/m14_studio/scenopis_live.json` **wyłącznie scenę `s02`** (nowy nagłówek `Q4_K_M: 4x Smaller RAM` i zmieniona narracja) i uruchomiliśmy dokładnie to samo polecenie `go run .`:

```text
=== 5. INCREMENTAL CACHE REBUILD (edit ONLY scene s02!) ===
  [s01] hash=5ae0c3276cb89137 | czas=6.32s | audio_cache=true  | wideo_cache=true  | krok=52ms
  [s02] hash=903bb6370cf68642 | czas=13.20s| audio_cache=false | wideo_cache=false | krok=3961ms
  [s03] hash=bcc726ca4a133e10 | czas=9.36s | audio_cache=true  | wideo_cache=true  | krok=46ms

Gotowe w 9.67s!
```

Porównaj czasy na pojedynczej scenie:

| Scena | Zimny render (od zera) | Przyrostowy render (po edycji `s02`) | Przyspieszenie sceny |
|---|---:|---:|---:|
| **`s01`** (niezmieniona) | `2 081 ms` | **`52 ms`** (`CACHE HIT`) | **40× szybciej!** |
| **`s02`** (zedytowana) | `2 437 ms` | `3 961 ms` (nowa dłuższa narracja `13,2 s`) | Przerenderowana od nowa |
| **`s03`** (niezmieniona) | `2 865 ms` | **`46 ms`** (`CACHE HIT`) | **62× szybciej!** |

Na 3 krótkich scenach oszczędziłeś prawie 40% całego czasu (`15,39 s → 9,67 s`), a na pełnym 15-scenowym odcinku edukacyjnym poprawienie jednego slajdu skraca czas przebudowy z kilkudziesięciu sekund do **kilku sekund** — dokładnie tak, jak przyrostowa kompilacja w Go!

## Ćwiczenia

1. **Równoległe renderowanie scen w Go (`errgroup` / goroutines).** W `main.go` pętla po scenach renderuje klipy 16:9 i 9:16 sekwencyjnie. Uruchom renderowanie `klip16` oraz `klip9` dla tej samej sceny równolegle w dwóch goroutines (z `sync.WaitGroup` i zbieraniem błędów) i zmierz, o ile procent skróci się zimny przebieg.
2. **Automatyczne sprzątanie nieużywanych plików z `cache_scen/`.** Po udanym montażu zbierz zbiór aktywnych hashy (`aktywne[sc.Hash] = true`) i usuń z `cache_scen/` stare pliki z poprzednich wersji edytowanych scen (lub dodaj flagę `-prune-cache`).
3. **Własna checklista jakościowa przed publikacją na YouTube (JDG).** Przygotuj 5-punktową checklistę, którą przechodzisz ręcznie przed wrzuceniem pliku `odcinek_16x9.mp4` do YouTube Studio (od merytoryki `scenopis.json`, przez odsłuch głośności i napisy `.srt`, aż po sprawdzenie licencji i flagi YPP).

<details><summary>Rozwiązania referencyjne</summary>

1. **Równoległy render 16:9 + 9:16:** w bloku `!wideoCache` odpal dwie goroutines (jedna na `renderujKlipSceny(..., 1920, 1080, klip16)`, druga na `renderujKlipSceny(..., 1080, 1920, klip9)`), zapisując błędy do osobnych zmiennych `err16`, `err9` chronionych `sync.WaitGroup` — na wielordzeniowym Apple Silicon skraca to czas renderu wideo prawie o połowę!
2. **Czyszczenie starego cache'u (`-prune-cache`):** iteruj `os.ReadDir(cacheDir)` i usuwaj pliki, których nazwa nie zawiera żadnego z bieżących 16-znakowych hashy scen z `wyrenderowane`.
3. **Checklista JDG / YPP:** (1) Merytoryczna korekta `scenopis.json` (zero halucynacji i kalek językowych), (2) Odsłuch miksu (głośność ok. `-14 LUFS`, wyraźny głos ponad cichym podkładem), (3) Przegląd `napisy.srt` (poprawne nazwy własne i skróty techniczne), (4) Weryfikacja wizualna obu MP4 (brak uciętych napisów w 9:16), (5) Zgodność z YPP (własne/licencjonowane zasoby Apache 2.0 / MIT / CC0 + właściwe oznaczenie treści syntetycznych, jeśli dotyczy).

</details>

## Ściągawka

| Element produkcji YouTube | Najlepsza praktyka |
|---|---|
| Ochrona przed demonetyzacją („AI slop”) | Własne notatki na wejściu + 3 min redakcji `scenopis.json` + stały szablon marki |
| Flaga YPP (treści syntetyczne) | Zaznaczaj przy realistycznych syntetycznych osobach/zdarzeniach; nie odbiera monetyzacji |
| Bezpieczeństwo prawne (JDG) | Apache 2.0 + MIT + własny/CC0 podkład (zero nieautoryzowanego klonowania głosu) |
| Szybkość iteracji | `HashSceny` (SHA-256) w Go: niezmienione sceny wracają w **`46–52 ms`** (`40–62×` szybciej) |

## Podsumowanie

1. Ukończyłeś **Moduł 20** — w pełni lokalną, bezpłatną i komercyjnie bezpieczną fabrykę wideo **„SLM Video Studio”** (`Qwen3-4B` → `Qwen3-TTS` `-14 LUFS` → `Whisper .srt` → szablon 16:9 & 9:16 + pętla samonaprawcza Manim → `ffmpeg` `xfade` + *audio ducking* + cache scen SHA-256).
2. **Ukończyłeś wszystkie 14 modułów serii „Małe Modele Językowe (SLM) w praktyce”!** Przeszedłeś kompletną drogę od tokenizacji BPE, matematyki RAM i kwantyzacji, przez Structured Outputs, lokalny MCP, RAG, VLM OCR, Whisper STT, fine-tuning LoRA (PRO → NEO), backendy w Go, aplikacje offline we Flutterze, ewaluacje LLM-as-a-Judge i kalkulację TCO/ROI, aż po dwa kompletne projekty końcowe: **Lokalnego Lektora SLM** oraz **Lokalną Fabrykę Wideo YouTube**.
3. Każdy fragment kodu, pomiar i licencja w całej serii zostały zweryfikowane empirycznie i są w 100% gotowe, byś budował na nich własne, komercyjne produkty offline-first!

<!-- nawigacja -->

---

**Poprzednia lekcja:** [4. Automatyczny montaż MP4 w ffmpeg (16:9 + Shorts 9:16)](04-montaz-ffmpeg-16-9-i-shorts.md) · **Koniec serii (20/20 modułów)!** · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
