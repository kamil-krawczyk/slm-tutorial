---
id: 14-03-grafika-animacje-i-samonaprawa
title: "Spójna grafika i animacje z kodu (Wektor / Manim + samonaprawa) i FLUX + Ken Burns"
difficulty: zaawansowany
section: "Moduł 20: Projekt praktyczny — Lokalna Fabryka Wideo na YouTube (100% Free & Commercial-Safe)"
prerequisites:
  - "Moduł 5 (Pętle samonaprawcze — Retry with Error Feedback)"
  - "Moduł 20, Lekcja 2 (Audio-First Timing i napisy SRT)"
---

## Informacje o module

- **Poziom:** Zaawansowany
- **Cel:** Zbudować dwa komercyjnie bezpieczne sposoby generowania spójnej warstwy wizualnej z `scenopis.json`: **Ścieżkę A** (100% wektor/kod — jednolity szablon marki 16:9 i 9:16 + generator scen **Manim CE [MIT]** chroniony statyczną walidacją bezpieczeństwa i **pętlą samonaprawczą SLM**) oraz **Ścieżkę B** (ilustracje *flat vector / whiteboard* z **FLUX.2 [klein] 4B** [Apache 2.0] w `mflux` + ruch kamery **Ken Burns** w `ffmpeg`).
- **Wymagany profil sprzętowy:**
  - **NEO (8 GB):** Ścieżka A działa błyskawicznie (~1–2 s na scenę, < 300 MiB RAM!) zarówno w 1080p (16:9), jak i Shorts (9:16).
  - **PRO (48 GB):** Ścieżka A + pełna Ścieżka B z `black-forest-labs/FLUX.2-klein-4B` (Apache 2.0) przez `mflux 0.25.0` (MIT).
- **Czas realizacji:** ~45 minut.

## Dlaczego „jeden stały szablon marki” bije na głowę losowe obrazy AI

Jeśli generujesz każdą scenę filmu wideo losowym generatorem obrazów bez narzuconej tożsamości wizualnej, widz po 5 sekundach czuje chaos: inne fonty, inne kolory, zniekształcone napisy na grafikach i wrażenie masowego „AI slopu”. Natomiast największe kanały edukacyjne i technologiczne na YouTube mają **jedną rozpoznawalną paletę, stałą siatkę marginesów i czytelne, zwięzłe punkty pojawiające się w rytm głosu lektora**.

W naszym studiu rozdzielamy grafikę na dwie czyste, uzupełniające się ścieżki:

| Kryterium | **Ścieżka A: Wektor / Kod (szablon `ffmpeg` + Manim CE / SVG)** | **Ścieżka B: Ilustracje (`FLUX.2 [klein] 4B` + Ken Burns)** |
|---|---|---|
| **Licencja** | **MIT** (`Manim CE 0.22.1`) / **LGPL** (`ffmpeg`) | **Apache 2.0** (`FLUX.2-klein-4B`, SHA `e7b7dc27`) + **MIT** (`mflux 0.25.0`) |
| **Wymagany RAM** | **< 500 MiB** (idealne na **NEO 8 GB**!) | **~6–12 GiB** (rekomendowane na **PRO 48 GB**, na NEO w 4-bit) |
| **Czytelność tekstu** | **100% ostrości wektorowej** (zero literówek na slajdach!) | Generuj **bez tekstu** (`no text`), napisy nakładaj w kodzie! |
| **Czas renderu sceny** | **~1–2 sekundy** (30 FPS, 1080p) | ~8–20 s na klatkę FLUX + 1 s na ruch kamery `zoompan` |

## Ścieżka A: 100% wektor/kod dla NEO (8 GB) i PRO (48 GB)

### 1. Deterministyczny szablon marki w Go + `ffmpeg` (16:9 oraz 9:16)

W `02-fabryka-wideo-go/main.go` funkcja `renderujKlipSceny` bierze pojedynczą `Scena` z `scenopis.json` oraz zmierzony czas `czasS` z `ffprobe` i renderuje z jednego niezmiennego szablonu wizualnego (**ciemny grafit `#0F172A`**, **turkusowy akcent `#14B8A6`**, **bursztynowy pasek postępu `#F59E0B`**) gotowy klip H.264 30 FPS — automatycznie dostosowując marginesy, wielkość czcionki i łamanie wierszy do proporcji **1920×1080 (YouTube)** lub **1080×1920 (Shorts)**:

- Każdy punkt z `BulletPoints` pojawia się płynnie w czasie (`alpha='if(lt(t,start),0,min(1,(t-start)/0.4))'`), dzięki czemu slajd żyje razem z mową lektora zamiast być martwym obrazkiem.
- U dołu kadru biegnie animowany pasek postępu sceny (`w='iw*t/czasS'`), zwiększający retencję widza.
- Zawsze ustawiamy `expansion=none` w filtrze `drawtext` (pamiętasz nasz błąd `Stray %` z Modułu 7? Flaga `expansion=none` gwarantuje, że znaki `%`, jak `100% Offline Privacy`, nigdy nie wyłożą `ffmpeg`!).

### 2. Generowanie animacji Manim CE (MIT) + izolacja i pętla samonaprawcza SLM

Gdy w scenie masz `visual_type: "diagram"` (np. animowany wykres porównujący zużycie pamięci `FP16` vs `Q4_K_M`, strzałki przepływu architektury RAG), możesz poprosić lokalnego SLM (`Qwen3-4B` lub `Qwen3-14B`) o wygenerowanie krótkiej klasy w **Manim CE (`0.22.1`, MIT)**.

**Krytyczna zasada bezpieczeństwa (Moduł 4 + Moduł 5):** nigdy nie uruchamiaj w ciemno kodu Pythona wygenerowanego przez model językowy! Zanim przekażesz plik do `manim -qh scena.py` (najlepiej w odizolowanym katalogu / kontenerze bez sieci), przepuść go przez **twardy walidator statyczny** i **pętlę samonaprawczą (`Retry with Error Feedback`)**:

```go
// WalidujKodManimStatycznie sprawdza kod przed uruchomieniem (blokada niebezpiecznych wywołań + kontrakt Manim).
func WalidujKodManimStatycznie(kod string) error {
	zakazane := []string{"os.system", "subprocess", "eval(", "exec(", "__import__", "open(", "shutil."}
	for _, z := range zakazane {
		if strings.Contains(kod, z) {
			return fmt.Errorf("wykryto niedozwoloną operację systemową w kodzie sceny: %s", z)
		}
	}
	if !strings.Contains(kod, "class ") || !strings.Contains(kod, "def construct(self)") {
		return errors.New("kod Manim musi definiować klasę z metodą def construct(self)")
	}
	if !strings.Contains(kod, "self.play(") && !strings.Contains(kod, "self.add(") {
		return errors.New("kod Manim nie dodaje ani nie animuje żadnego obiektu (brak self.play / self.add)")
	}
	return nil
}

// NaprawKodWPetli oddaje dokładny komunikat błędu walidatora z powrotem do SLM (maks. maxProby).
func NaprawKodWPetli(kodStartowy string, maxProby int, naprawiacz func(kod, blad string) (string, error)) (string, int, error) {
	kod := kodStartowy
	for proba := 0; proba <= maxProby; proba++ {
		err := WalidujKodManimStatycznie(kod)
		if err == nil {
			return kod, proba, nil
		}
		if proba == maxProby {
			return "", proba, fmt.Errorf("nie udało się naprawić kodu po %d próbach: %w", maxProby, err)
		}
		poprawiony, errNap := naprawiacz(kod, err.Error())
		if errNap != nil {
			return "", proba + 1, errNap
		}
		kod = poprawiony
	}
	return "", maxProby, errors.New("przekroczono limit prób naprawy")
}
```

W naszym teście jednostkowym (`TestPetlaSamonaprawczaManim`) oraz teście mutacyjnym udowodniliśmy dwie kluczowe właściwości:
1. Kod z przemyconym `os.system('rm -rf /')` zostaje **natychmiast zablokowany** jeszcze przed dotknięciem interpretera Pythona (a mutacja wyłączająca tę blokadę została natychmiast zabita przez test!).
2. Kod Manim bez `self.play(...)` zostaje automatycznie odesłany do funkcji naprawczej z dokładnym komunikatem błędu i poprawiony w **1 próbie**!

## Ścieżka B: Spójne ilustracje lokalne (`FLUX.2 [klein] 4B` w `mflux`) + Ken Burns

Dla scen oznaczonych `visual_type: "illustration"` (szczególnie na **Profilu PRO 48 GB**) możesz wygenerować lokalnie spójne ilustracje wektorowe/rysunkowe bez płacenia za Midjourney czy DALL-E. Kluczem jest **jeden niezmienny prefiks stylu** (`FormatujPromptKenBurnsFLUX` w naszym Go):

```go
func FormatujPromptKenBurnsFLUX(opisSceny string) string {
	stalyStyl := "flat editorial vector illustration, clean dark slate background #0F172A, teal #14B8A6 and amber #F59E0B accents, minimal geometric shapes, no text, crisp lines"
	return stalyStyl + ", " + strings.TrimSpace(opisSceny)
}
```

1. **Generacja statycznej klatki PNG (100% Apache 2.0 + MIT):**
   ```console
   # wymaga: uv tool install mflux (MIT, 0.25.0) + model black-forest-labs/FLUX.2-klein-4B (Apache 2.0)
   mflux-generate --model flux2-klein-4b --quantize 8 --steps 4 --seed 42 \
     --width 1920 --height 1080 \
     --prompt "flat editorial vector illustration, clean dark slate background #0F172A, teal #14B8A6 and amber #F59E0B accents, minimal geometric shapes, no text, crisp lines, laptop with glowing teal privacy shield" \
     --output scena_01.png
   ```
   *(Zwróć uwagę na `--steps 4` — `FLUX.2 [klein] 4B` jest modelem destylowanym do zaledwie 4 kroków dyfuzji, więc generuje ilustrację w kilka sekund na Apple Silicon!)*

2. **Nałożenie płynnego ruchu kamery Ken Burns (`ffmpeg zoompan`) dopasowanego do czasu audio (`6,32 s`):**
   ```console
   ffmpeg -y -loop 1 -i scena_01.png \
     -vf "zoompan=z='min(zoom+0.0008,1.12)':x='iw/2-(iw/zoom/2)':y='ih/2-(ih/zoom/2)':d=190:s=1920x1080:fps=30,format=yuv420p" \
     -t 6.32 -c:v libx264 -preset veryfast -crf 20 scena_01_kenburns.mp4
   ```
   Liczba klatek `d = round(czasS * 30)` (dla `6,32 s` → `190` klatek) zapewnia idealnie płynne przybliżenie o 12% (`1.00 → 1.12`) bez drgań i dokładnie w rytmie lektora!

## Ćwiczenia

1. **Dodanie animowanego wykresu słupkowego (SVG → PNG) dla `visual_type: "diagram"`.** Zaprojektuj szablon prostego pliku `.svg` (np. dwa słupki porównujące `FP16: 8.0 GiB` kontra `Q4_K_M: 2.3 GiB` w palecie `#0F172A` / `#14B8A6` / `#F59E0B`) i sprawdź, jak zamienić go na obraz lub wideo w `ffmpeg`.
2. **Rozszerzenie pętli samonaprawczej o prawdziwy wywołanie `python3 -m py_compile`.** Dopisz w `WalidujKodManimStatycznie` (po przejściu listy zakazanych wywołań!) weryfikację składni Pythona przez `ast.parse(...)` (bez wykonywania kodu!), żeby wychwycić błędy wcięć lub brakujące nawiasy jeszcze przed wywołaniem Manim.
3. **Wariant Ścieżki B dla Shorts 9:16.** Jakie wymiary `--width` / `--height` przekażesz do `mflux-generate` (oraz do filtru `zoompan` `s=...`), żeby ilustracja `FLUX.2 [klein] 4B` wypełniała pionowy ekran YouTube Shorts bez czarnych pasów?

<details><summary>Rozwiązania referencyjne</summary>

1. **Wykres SVG:** wygeneruj tekstowy plik `<svg viewBox="0 0 1920 1080" ...><rect .../><text .../></svg>` z Go (zero zewnętrznych bibliotek!), a następnie zrasteryzuj go narzędziem `rsvg-convert -w 1920 -h 1080 diagram.svg -o diagram.png` (lub `cairosvg`) i nałóż ruch `zoompan` w `ffmpeg`.
2. **Sprawdzenie AST bez wykonywania kodu:** wywołaj `exec.CommandContext(ctx, "python3", "-c", "import ast, sys; ast.parse(sys.stdin.read())")` przekazując `kod` na `stdin`. `ast.parse` wykrywa każdy `SyntaxError` i `IndentationError`, a nie wykonuje ani jednej instrukcji z pliku!
3. **Wymiary Shorts 9:16:** wygeneruj ilustrację w proporcji 9:16 (`--width 768 --height 1344` lub `--width 1080 --height 1920`), a w `zoompan` ustaw `s=1080x1920:fps=30`.

</details>

## Ściągawka

| Element grafiki i animacji | Narzędzie / Reguła |
|---|---|
| Spójność marki | Jedna stała paleta (`#0F172A`, `#14B8A6`, `#F59E0B`) + stałe marginesy i font |
| Bezpieczny `drawtext` z `%` | Zawsze dodawaj `:expansion=none` w filtrze `ffmpeg drawtext` |
| Izolacja kodu Manim z SLM | Statyczna blokada `os.system`/`subprocess`/`eval`/`open` + `ast.parse` + pętla naprawcza |
| Ilustracje FLUX.2 [klein] 4B | Stały style-prompt z `no text` + `--steps 4` + ruch kamery `ffmpeg zoompan` |

## Podsumowanie

1. Zbudowałeś w Go **Ścieżkę A** renderującą w ~1–2 s na scenę spójne wizualnie klipy 16:9 (`1920×1080`) i 9:16 (`1080×1920`) z animowanymi punktami i paskiem postępu — działającą bez problemu nawet na laptopach NEO 8 GB.
2. Zabezpieczyłeś generowanie animacji **Manim CE (MIT)** statycznym walidatorem i pętlą samonaprawczą (potwierdzoną testem jednostkowym i mutacyjnym) oraz poznałeś komercyjną **Ścieżkę B** z **FLUX.2 [klein] 4B (Apache 2.0)** i ruchem Ken Burns.
3. W **Lekcji 4** złożysz wszystkie sceny, ścieżkę lektorską, podkład z *audio ducking* i napisy `.srt` w gotowe pliki **`odcinek_16x9.mp4`** oraz **`shorts_9x16.mp4`**!

<!-- nawigacja -->

---

**Poprzednia lekcja:** [2. Scenariusz, lektor -14 LUFS i napisy Whisper SRT](02-scenariusz-lektor-lufs-srt.md) · **Następna lekcja:** [4. Automatyczny montaż MP4 w ffmpeg (16:9 + Shorts 9:16)](04-montaz-ffmpeg-16-9-i-shorts.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
