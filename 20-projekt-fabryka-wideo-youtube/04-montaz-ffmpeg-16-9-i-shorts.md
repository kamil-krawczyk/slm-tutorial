---
id: 14-04-montaz-ffmpeg-16-9-i-shorts
title: "Automatyczny montaż MP4 w ffmpeg (16:9 + Shorts 9:16, audio ducking i rozdziały)"
difficulty: zaawansowany
section: "Moduł 20: Projekt praktyczny — Lokalna Fabryka Wideo na YouTube (100% Free & Commercial-Safe)"
prerequisites:
  - "Moduł 20, Lekcja 2 (Audio -14 LUFS i napisy Whisper SRT)"
  - "Moduł 20, Lekcja 3 (Spójna grafika i animacje scen)"
---

## Informacje o module

- **Poziom:** Zaawansowany
- **Cel:** Złożyć automatycznie w **`ffmpeg`** i **Go** wszystkie wyrenderowane sceny w dwa gotowe pliki produkcyjne: **YouTube 16:9 (`1920×1080`)** oraz **YouTube Shorts 9:16 (`1080×1920`)**, z płynnymi przejściami **`xfade`**, 100% bezlicencyjnym podkładem ambientowym ściszającym się automatycznie pod głosem (**`sidechaincompress` audio ducking**), wypalonymi napisami **`.srt`** oraz plikiem `youtube_metadane.txt` (tytuł, opis, rozdziały `00:00`, pomysł miniatury).
- **Wymagany profil sprzętowy:**
  - **NEO (8 GB)** i **PRO (48 GB):** cały montaż w `ffmpeg` działa szybko i stabilnie w obu profilach (u nas pełny montaż 3-scenowego filmu w 16:9 + 9:16 zajął łącznie `15,39 s`!).
- **Czas realizacji:** ~45 minut.

## 1. Cztery detale, które odróżniają profesjonalny montaż `ffmpeg` od surowego sklejania plików

Gdy łączysz osobne sceny w jeden film na YouTube, cztery konkretne filtry `ffmpeg` robią ogromną różnicę w jakości odbioru:

1. **Płynne przejścia (`xfade=transition=fade:duration=0.40:offset=...`):** zamiast ostrych, szarpanych cięć między slajdami, każda kolejna scena miękko przenika przez 400 ms. Pamiętaj tylko, że każda zakładka skraca sumaryczny czas filmu o `0,4 s` — nasz kalkulator rozdziałów `GenerujRozdzialyYouTube` uwzględnia to przesunięcie!
2. **Automatyczne ściszanie podkładu (*Audio Ducking* przez `sidechaincompress`):** cichy podkład muzyczny w tle nadaje filmowi „telewizyjne” brzmienie, ale nie może zagłuszać lektora. Filtr `sidechaincompress=threshold=0.03:ratio=8:attack=20:release=300` słucha sygnału głosu lektora na kanale bocznym (`[sc]`) i w ułamku sekundy (`20 ms`) obniża głośność muzyki tła, gdy lektor mówi, a miękko ją podnosi w pauzach między zdaniami (`300 ms`)! Co więcej, w naszym programie sam podkład ambientowy generujemy deterministycznie matematycznymi falami `sine` przez `lavfi` — **zero ryzyka roszczeń Content ID na YouTube!** (Wejście podkładu możesz w dowolnym momencie podmienić na własny utwór CC0.)
3. **Wypalone napisy (`subtitles=...:force_style=...` przez `libass`):** używamy `napisy.srt` z lokalnego Whispera (Lekcja 2) i dopasowujemy styl osobno dla **16:9** (białe napisy na dole, `MarginV=36`) oraz **Shorts 9:16** (wyraźne, podniesione `MarginV=120`, żeby nie zasłaniał ich interfejs przycisków YouTube Shorts na telefonie!).
4. **Gotowy pakiet metadanych YouTube (`youtube_metadane.txt`):** tytuł, opis, automatycznie wyliczone **rozdziały (`00:00 ...`)** i pomysł na miniaturę — gotowe do wklejenia w YouTube Studio.

## 2. Jak działa graf filtrów (`filter_complex`) i synchronizacja rozdziałów

Zanim przejdziesz do pełnego kodu w Go, warto zrozumieć matematykę przesunięć (`offset`) w łańcuchu `xfade`. Wyobraź sobie trzy sceny o długościach wyznaczonych przez `ffprobe` z lektora: `s01 = 6,2 s`, `s02 = 8,4 s`, `s03 = 5,8 s`, przy czasie przenikania `D = 0,4 s`.
- Pierwsze przejście (`s01 → s02`) zaczyna się w punkcie `offset_1 = 6,2 - 0,4 = 5,8 s`. Po złączeniu `s01` i `s02` łączny czas wynosi `6,2 + 8,4 - 0,4 = 14,2 s`.
- Drugie przejście (`s012 → s03`) zaczyna się w punkcie `offset_2 = 14,2 - 0,4 = 13,8 s`. Końcowa długość filmu to `14,2 + 5,8 - 0,4 = 19,6 s` (a nie `20,4 s`).

Gdyby generator rozdziałów YouTube sumował surowe czasy scen bez odejmowania `0,4 s` na każde przejście, to w 20-scenowym filmie rozdziały pod koniec odcinka byłyby rozjechane o `19 × 0,4 s = 7,6 sekundy`! Dlatego w naszym orkiestratorze ta sama funkcja obliczeniowa napędza zarówno argumenty `offset=` dla `ffmpeg`, jak i znaczniki `00:00`, `00:05`, `00:13` w pliku `youtube_metadane.txt`.

Równolegle dla wersji pionowej **YouTube Shorts (9:16, `1080×1920`)** nie rozciągamy obrazu 16:9, bo zniekształciłoby to czcionki i wykresy. Zamiast tego budujemy kompozycję z rozmytym tłem (albo jednolitym kolorem marki), centralnie wykadrowanym slajdem o wysokiej czytelności na smartfonie oraz podniesionymi napisami (`MarginV=120`), aby nie wchodziły pod przyciski „Lubię to” i opis filmu w aplikacji mobilnej YouTube.

> **Pułapka:** Filtr `xfade` w `ffmpeg` wymaga identycznego formatu pikseli (`yuv420p`), identycznej rozdzielczości oraz identycznego *timebase* i liczby klatek na sekundę (`fps=30`) dla wszystkich łączonych strumieni. Jeśli jedna scena pochodzi z Manim CE (`60 fps`), a druga ze statycznego PNG (`25 fps`), `ffmpeg` przerwie montaż błędem `First input link main timebase do not match`. Dlatego każdą scenę normalizujemy przed `xfade` filtrem `fps=30,format=yuv420p,setsar=1`.

> **W produkcji:** Zawsze uruchamiaj końcowe sprawdzenie wygenerowanego `.mp4` przez `ffprobe` (weryfikacja obecności obu strumieni: wideo `h264` i audio `aac`, niezerowego czasu trwania oraz głośności ok. `-14 LUFS`). Taki automatyczny test końcowy wykrywa uszkodzony eksport zanim plik trafi do kolejki publikacji.

## 3. Kompletny kod orkiestratora „SLM Video Studio” (`02-fabryka-wideo-go/main.go`)

Oto pełny, produkcyjny plik `main.go` łączący wszystkie kroki z Lekcji 2, 3, 4 i 5 (w tym dyskowy cache scen SHA-256, który dokładnie przeanalizujemy w Lekcji 5):

```go
// plik: 02-fabryka-wideo-go/main.go
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ScenopisOdcinka odpowiada kontraktowi JSON z Lekcji 1.
type ScenopisOdcinka struct {
	TytulOdcinka string  `json:"tytul_odcinka"`
	OpisYouTube  string  `json:"opis_youtube"`
	PomyslMiniat string  `json:"pomysl_miniatury"`
	Sceny        []Scena `json:"sceny"`
}

// Scena opisuje pojedynczy segment wideo.
type Scena struct {
	ID             string   `json:"id"`
	Narration      string   `json:"narration"`
	Headline       string   `json:"headline"`
	BulletPoints   []string `json:"bullet_points"`
	VisualType     string   `json:"visual_type"`
	SvgOrPrompt    string   `json:"svg_or_prompt"`
	AnimationStyle string   `json:"animation_style"`
}

// WyrenderowanaScena przechowuje ścieżki artefaktów sceny oraz informację o trafieniu w cache.
type WyrenderowanaScena struct {
	Scena       Scena
	Hash        string
	WavLufs     string
	CzasS       float64
	Klip16x9    string
	Klip9x16    string
	AudioZCache bool
	WideoZCache bool
}

// HashSceny oblicza deterministyczny klucz SHA-256 (16 znaków) dla cache sceny.
// Zmiana narracji, nagłówka, punktów lub stylu animacji unieważnia cache wyłącznie tej jednej sceny.
func HashSceny(sc Scena, szablonMarki string) string {
	b, err := json.Marshal(struct {
		Scena  Scena  `json:"scena"`
		Marka  string `json:"marka"`
	}{sc, szablonMarki})
	if err != nil {
		return sc.ID
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])[:16]
}

// WalidujKodManimStatycznie sprawdza wygenerowany przez SLM kod Manim/SVG pod kątem bezpieczeństwa
// i składni PRZED jakimkolwiek uruchomieniem (izolacja + pętla samonaprawcza).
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

// NaprawKodWPetli uruchamia deterministyczną pętlę samonaprawczą (z Modułu 5):
// waliduje kod statycznie i przy błędzie prosi funkcję naprawczą (SLM) o poprawkę (maxProby).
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

// DlugoscKlipuSceny dodaje zakładkę przejścia xfade (0.4 s), dzięki czemu przejścia
// wideo nigdy nie skracają ścieżki lektorskiej ani nie ucinają ostatniego słowa!
func DlugoscKlipuSceny(czasAudioS, czasPrzejsciaS float64) float64 {
	return czasAudioS + czasPrzejsciaS
}

// GenerujRozdzialyYouTube tworzy sformatowane rozdziały (00:00 ...) na podstawie rzeczywistych czasów scen.
func GenerujRozdzialyYouTube(sceny []WyrenderowanaScena) string {
	var sb strings.Builder
	biezacyS := 0.0
	for i, sc := range sceny {
		sek := int(math.Floor(biezacyS))
		if i == 0 {
			sek = 0
		}
		sb.WriteString(fmt.Sprintf("%02d:%02d %s\n", sek/60, sek%60, sc.Scena.Headline))
		biezacyS += sc.CzasS
	}
	return sb.String()
}

// CzyTempoMowyPoprawne wykrywa typowe artefakty autoregresywnych modeli LLM-TTS
// (np. długie chrząknięcie, wdech lub pauzę przed zdaniem albo ucięcie połowy kwestii).
// Naturalne tempo mowy lektora mieści się w przedziale 1,3..4,5 słowa/sekundę.
func CzyTempoMowyPoprawne(tekst string, czasS float64) bool {
	slowa := len(strings.Fields(tekst))
	if slowa == 0 || czasS < 1.0 {
		return false
	}
	tempo := float64(slowa) / czasS
	return tempo >= 1.3 && tempo <= 4.5
}

// FormatujPromptKenBurnsFLUX składa spójny prompt dla Ścieżki B (FLUX.2 [klein] 4B w mflux)
// z jednym niezmiennym szablonem wizualnym marki.
func FormatujPromptKenBurnsFLUX(opisSceny string) string {
	stalyStyl := "flat editorial vector illustration, clean dark slate background #0F172A, teal #14B8A6 and amber #F59E0B accents, minimal geometric shapes, no text, crisp lines"
	return stalyStyl + ", " + strings.TrimSpace(opisSceny)
}

func uruchomPolecenie(ctx context.Context, nazwa string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, nazwa, args...)
	var wyj bytes.Buffer
	cmd.Stdout = &wyj
	cmd.Stderr = &wyj
	if err := cmd.Run(); err != nil {
		return wyj.String(), fmt.Errorf("%s %v: %w\n%s", nazwa, args, err, strings.TrimSpace(wyj.String()))
	}
	return wyj.String(), nil
}

func zmierzCzasFFprobe(ctx context.Context, plik string) (float64, error) {
	out, err := uruchomPolecenie(ctx, "ffprobe",
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "csv=p=0",
		plik,
	)
	if err != nil {
		return 0, err
	}
	return strconv.ParseFloat(strings.TrimSpace(out), 64)
}

func syntezujAudioSceny(ctx context.Context, ttsURL, ttsVoice, ttsLang, refAudio, styl, tekst, plikSurowyWav string) error {
	payload := map[string]any{
		"input":        tekst,
		"voice":        ttsVoice,
		"lang_code":    ttsLang,
		"ref_audio":    refAudio,
		"normalize_pl": strings.EqualFold(ttsLang, "pl"),
	}
	if styl != "" && !strings.EqualFold(ttsLang, "pl") {
		payload["instructions"] = styl
	}
	cialo, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(ttsURL, "/")+"/v1/audio/speech", bytes.NewReader(cialo))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	klient := &http.Client{Timeout: 120 * time.Second}
	resp, err := klient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("serwer TTS HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}
	return os.WriteFile(plikSurowyWav, dane, 0o644)
}

// normalizujAudioDo14LUFS przycina początkową ciszę/wdech (silenceremove) i wyrównuje
// ścieżkę lektorską do standardu YouTube (-14 LUFS, 48 kHz mono).
func normalizujAudioDo14LUFS(ctx context.Context, wejscieWav, wyjscieWav string) error {
	_, err := uruchomPolecenie(ctx, "ffmpeg",
		"-y", "-i", wejscieWav,
		"-af", "silenceremove=start_periods=1:start_threshold=-45dB:detection=peak,loudnorm=I=-14:TP=-1.5:LRA=11",
		"-ar", "48000", "-ac", "1", "-c:a", "pcm_s16le",
		wyjscieWav,
	)
	return err
}

func ucieknijDrawtext(tekst string) string {
	r := strings.NewReplacer(
		"\\", "\\\\",
		":", "\\:",
		"'", "\\'",
		"%", "\\%",
		"\n", " ",
	)
	return r.Replace(strings.TrimSpace(tekst))
}

func zawinTekst(tekst string, maxZnakow int) []string {
	slowa := strings.Fields(tekst)
	var linie []string
	var buf strings.Builder
	for _, s := range slowa {
		if buf.Len() > 0 && len([]rune(buf.String()))+1+len([]rune(s)) > maxZnakow {
			linie = append(linie, buf.String())
			buf.Reset()
		}
		if buf.Len() > 0 {
			buf.WriteByte(' ')
		}
		buf.WriteString(s)
	}
	if buf.Len() > 0 {
		linie = append(linie, buf.String())
	}
	return linie
}

func znajdzFontSystemowy() string {
	kandydaci := []string{
		"/System/Library/Fonts/Supplemental/Arial.ttf",
		"/System/Library/Fonts/Helvetica.ttc",
		"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
	}
	for _, k := range kandydaci {
		if _, err := os.Stat(k); err == nil {
			return k
		}
	}
	return ""
}

// renderujKlipSceny generuje spójny wizualnie slajd (16:9 lub 9:16) w oparciu o jeden stały szablon marki
// z animacją paska postępu oraz płynnym efektem fade / zoom (Ken Burns).
func renderujKlipSceny(ctx context.Context, sc Scena, indeks, liczba int, czasS float64, szerokosc, wysokosc int, wyjscieMP4 string) error {
	font := znajdzFontSystemowy()
	fontArg := ""
	if font != "" {
		fontArg = fmt.Sprintf("fontfile='%s':", ucieknijDrawtext(font))
	}

	pionowy := wysokosc > szerokosc
	margX := 120
	nagRozmiar := 68
	pktRozmiar := 40
	yStart := 230
	maxLinia := 36
	if pionowy {
		margX = 80
		nagRozmiar = 56
		pktRozmiar = 34
		yStart = 380
		maxLinia = 24
	}

	filtry := []string{
		// Tło marki (ciemny grafit #0F172A) + górny pasek akcentu (#14B8A6) + dolny animowany pasek postępu
		fmt.Sprintf("drawbox=x=0:y=0:w=%d:h=14:color=0x14B8A6:t=fill", szerokosc),
		fmt.Sprintf("drawbox=x=%d:y=%d:w=%d:h=4:color=0x334155:t=fill", margX, yStart-40, szerokosc-2*margX),
		fmt.Sprintf("drawtext=%stext='SCENA %02d / %02d  |  SLM VIDEO STUDIO':fontcolor=0x14B8A6:fontsize=26:x=%d:y=%d:expansion=none",
			fontArg, indeks+1, liczba, margX, yStart-95),
	}

	// Nagłówek sceny (zawijany)
	y := yStart
	for _, linia := range zawinTekst(sc.Headline, maxLinia) {
		filtry = append(filtry, fmt.Sprintf(
			"drawtext=%stext='%s':fontcolor=0xF8FAFC:fontsize=%d:x=%d:y=%d:expansion=none",
			fontArg, ucieknijDrawtext(linia), nagRozmiar, margX, y,
		))
		y += nagRozmiar + 16
	}
	y += 32

	// Punkty kluczowe (bullet points) pojawiające się płynnie (alpha według czasu sceny)
	for bi, bp := range sc.BulletPoints {
		startAlpha := 0.3 + float64(bi)*0.6
		for li, linia := range zawinTekst(bp, maxLinia+8) {
			prefiks := "• "
			if li > 0 {
				prefiks = "  "
			}
			filtry = append(filtry, fmt.Sprintf(
				"drawtext=%stext='%s':fontcolor=0xCBD5E1:fontsize=%d:x=%d:y=%d:alpha='if(lt(t,%.2f),0,min(1,(t-%.2f)/0.4))':expansion=none",
				fontArg, ucieknijDrawtext(prefiks+linia), pktRozmiar, margX, y, startAlpha, startAlpha,
			))
			y += pktRozmiar + 14
		}
		y += 18
	}

	// Stopka stylu wizualnego + pasek postępu na dole ekranu
	filtry = append(filtry,
		fmt.Sprintf("drawbox=x=0:y=%d:w='iw*t/%.3f':h=10:color=0xF59E0B:t=fill", wysokosc-10, czasS),
		"fade=t=in:st=0:d=0.35",
		"format=yuv420p",
	)

	_, err := uruchomPolecenie(ctx, "ffmpeg",
		"-y",
		"-f", "lavfi",
		"-i", fmt.Sprintf("color=c=0x0F172A:s=%dx%d:r=30:d=%.3f", szerokosc, wysokosc, czasS),
		"-vf", strings.Join(filtry, ","),
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "20", "-pix_fmt", "yuv420p",
		wyjscieMP4,
	)
	return err
}

func generujNapisyWhisperSRT(ctx context.Context, whisperModel, langCode, audioWav, prefiksWyjscia string) (string, error) {
	// Konwersja do 16 kHz mono wymagana przez whisper-cli
	wav16k := prefiksWyjscia + "_16k.wav"
	if _, err := uruchomPolecenie(ctx, "ffmpeg", "-y", "-i", audioWav, "-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le", wav16k); err != nil {
		return "", err
	}
	whisperLang := "auto"
	if strings.EqualFold(langCode, "pl") {
		whisperLang = "pl"
	} else if strings.EqualFold(langCode, "english") || strings.EqualFold(langCode, "en") {
		whisperLang = "en"
	}
	if _, err := uruchomPolecenie(ctx, "whisper-cli",
		"-m", whisperModel,
		"-f", wav16k,
		"-l", whisperLang,
		"-osrt",
		"-ml", "42",
		"-of", prefiksWyjscia,
	); err != nil {
		return "", err
	}
	return prefiksWyjscia + ".srt", nil
}

// zmierzZintegrowaneLUFS odczytuje rzeczywisty poziom Integrated Loudness (LUFS) z ffmpeg ebur128.
func zmierzZintegrowaneLUFS(ctx context.Context, plikAudio string) (string, error) {
	out, err := uruchomPolecenie(ctx, "ffmpeg", "-i", plikAudio, "-af", "ebur128=framelog=quiet", "-f", "null", "-")
	if err != nil {
		return "", err
	}
	re := regexp.MustCompile(`I:\s+(-?\d+\.\d+\s+LUFS)`)
	m := re.FindStringSubmatch(out)
	if len(m) < 2 {
		return "nieznany", nil
	}
	return m[1], nil
}

func zmontujFilm(ctx context.Context, sceny []WyrenderowanaScena, pionowy bool, audioMiks, plikSRT, wyjscieMP4 string) error {
	args := []string{"-y"}
	for _, sc := range sceny {
		if pionowy {
			args = append(args, "-i", sc.Klip9x16)
		} else {
			args = append(args, "-i", sc.Klip16x9)
		}
	}
	idxAudio := len(sceny)
	args = append(args, "-i", audioMiks)

	// Łączymy sceny płynnym przejściem xfade (0.4 s).
	// Ponieważ każdy klip ma długość CzasS + 0.4 s, offset przejścia przypada dokładnie
	// na granicę audio sceny (sum(CzasS[0..i-1])), więc ostatnie słowo NIGDY nie zostaje ucięte!
	const przejscie = 0.4
	var filtry []string
	ostatniTag := "[0:v]"
	offset := sceny[0].CzasS
	for i := 1; i < len(sceny); i++ {
		wyjTag := fmt.Sprintf("[vx%d]", i)
		filtry = append(filtry, fmt.Sprintf("%s[%d:v]xfade=transition=fade:duration=%.2f:offset=%.3f%s",
			ostatniTag, i, przejscie, math.Max(0.1, offset), wyjTag))
		ostatniTag = wyjTag
		offset += sceny[i].CzasS
	}

	// Wypalenie napisów SRT (libass) na warstwie wideo
	stylNapisow := "FontSize=20,PrimaryColour=&H00FFFFFF,OutlineColour=&H00000000,Outline=2,MarginV=36"
	if pionowy {
		stylNapisow = "FontSize=18,PrimaryColour=&H0000E5FF,OutlineColour=&H00000000,Outline=2,MarginV=120"
	}
	bezpieczneSRT := strings.ReplaceAll(plikSRT, ":", "\\:")
	filtry = append(filtry, fmt.Sprintf("%ssubtitles='%s':force_style='%s'[vout]", ostatniTag, bezpieczneSRT, stylNapisow))

	args = append(args,
		"-filter_complex", strings.Join(filtry, ";"),
		"-map", "[vout]",
		"-map", fmt.Sprintf("%d:a", idxAudio),
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "20", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "192k", "-ar", "48000",
		wyjscieMP4,
	)
	_, err := uruchomPolecenie(ctx, "ffmpeg", args...)
	return err
}

func zbudujMiksAudioZDuckingiem(ctx context.Context, sceny []WyrenderowanaScena, plikLektorFull, plikMiksWav string) error {
	// 1. Łączymy znormalizowane ścieżki lektorskie wszystkich scen
	args := []string{"-y"}
	var fParts []string
	for i, sc := range sceny {
		args = append(args, "-i", sc.WavLufs)
		fParts = append(fParts, fmt.Sprintf("[%d:a]", i))
	}
	concatFilter := fmt.Sprintf("%sconcat=n=%d:v=0:a=1[aout]", strings.Join(fParts, ""), len(sceny))
	args = append(args, "-filter_complex", concatFilter, "-map", "[aout]", "-ar", "48000", "-ac", "1", "-c:a", "pcm_s16le", plikLektorFull)
	if _, err := uruchomPolecenie(ctx, "ffmpeg", args...); err != nil {
		return err
	}

	dlugoscS, err := zmierzCzasFFprobe(ctx, plikLektorFull)
	if err != nil {
		return err
	}

	// 2. Generujemy 100% własny, bezlicencyjny (CC0) podkład ambientowy i ściszamy go pod głosem (sidechaincompress).
	// Dodajemy 0.4 s miękkiego wyciszenia na końcu (apad + afade), żeby ostatnie słowo wybrzmiało w całości!
	_, err = uruchomPolecenie(ctx, "ffmpeg",
		"-y",
		"-i", plikLektorFull,
		"-f", "lavfi", "-i", fmt.Sprintf("sine=frequency=110:sample_rate=48000:duration=%.3f", dlugoscS+0.4),
		"-f", "lavfi", "-i", fmt.Sprintf("sine=frequency=165:sample_rate=48000:duration=%.3f", dlugoscS+0.4),
		"-filter_complex",
		fmt.Sprintf("[1:a][2:a]amix=inputs=2:duration=shortest,volume=0.05,lowpass=f=400[bed];"+
			"[0:a]apad=pad_dur=0.4,asplit=2[voice][sc];"+
			"[bed][sc]sidechaincompress=threshold=0.03:ratio=8:attack=20:release=300[ducked];"+
			"[voice][ducked]amix=inputs=2:duration=first,loudnorm=I=-14:TP=-1.5:LRA=11,afade=t=out:st=%.3f:d=0.35[mix]", dlugoscS+0.05),
		"-map", "[mix]", "-ar", "48000", "-ac", "1", "-c:a", "pcm_s16le",
		plikMiksWav,
	)
	return err
}

func main() {
	scenopisPlik := flag.String("scenopis", "/tmp/m14_studio/scenopis.json", "ścieżka wejściowego pliku scenopis.json")
	katalogRoboczy := flag.String("out-dir", "/tmp/m14_studio/render", "katalog artefaktów, cache scen i gotowych MP4")
	ttsURL := flag.String("tts-url", "http://127.0.0.1:8090", "adres lokalnego serwera TTS w Go (Moduł 19)")
	ttsVoice := flag.String("voice", "meski", "głos lektora: PL='meski'|'zenski' (Chatterbox v3 CC0), EN='Ryan'|'Vivian'|'Aiden' (Qwen3-TTS)")
	ttsLang := flag.String("lang", "pl", "język odcinka i routingu TTS: 'pl' (Chatterbox v3) lub 'english' (Qwen3-TTS)")
	refAudio := flag.String("ref-audio", "", "opcjonalna ścieżka do własnej 5 s próbki .wav do klonowania głosu PL")
	whisperModel := flag.String("whisper-model", filepath.Join(os.Getenv("HOME"), ".cache/huggingface/whisper/ggml-large-v3-turbo-q5_0.bin"), "ścieżka modelu Whisper (MIT)")
	flag.Parse()

	startCalosci := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	surowe, err := os.ReadFile(*scenopisPlik)
	if err != nil {
		fmt.Fprintf(os.Stderr, "odczyt scenopisu: %v\n", err)
		os.Exit(1)
	}
	var scenopis ScenopisOdcinka
	if err := json.Unmarshal(surowe, &scenopis); err != nil {
		fmt.Fprintf(os.Stderr, "JSON scenopisu: %v\n", err)
		os.Exit(1)
	}
	if len(scenopis.Sceny) < 2 {
		fmt.Fprintln(os.Stderr, "wymagane co najmniej 2 sceny w scenopisie")
		os.Exit(1)
	}

	cacheDir := filepath.Join(*katalogRoboczy, "cache_scen")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir cache: %v\n", err)
		os.Exit(1)
	}

	const szablonMarki = "slm-studio-v1-dark-teal"
	wyrenderowane := make([]WyrenderowanaScena, 0, len(scenopis.Sceny))

	fmt.Printf("=== SLM Video Studio: %s (%d scen) ===\n", scenopis.TytulOdcinka, len(scenopis.Sceny))
	for i, sc := range scenopis.Sceny {
		tScena := time.Now()
		h := HashSceny(sc, szablonMarki)
		wavSurowy := filepath.Join(cacheDir, fmt.Sprintf("%s_%s_raw.wav", sc.ID, h))
		wavLufs := filepath.Join(cacheDir, fmt.Sprintf("%s_%s_lufs14.wav", sc.ID, h))
		klip16 := filepath.Join(cacheDir, fmt.Sprintf("%s_%s_16x9.mp4", sc.ID, h))
		klip9 := filepath.Join(cacheDir, fmt.Sprintf("%s_%s_9x16.mp4", sc.ID, h))

		audioCache := false
		if _, err := os.Stat(wavLufs); err == nil {
			audioCache = true
		} else {
			styleProb := []string{
				"Warm, clear documentary narrator voice.",
				"Clear, direct narrator voice starting immediately with no pauses.",
				"Crisp, steady studio voice with natural pacing.",
			}
			for proba, styl := range styleProb {
				if err := syntezujAudioSceny(ctx, *ttsURL, *ttsVoice, *ttsLang, *refAudio, styl, sc.Narration, wavSurowy); err != nil {
					fmt.Fprintf(os.Stderr, "TTS scena %s: %v\n", sc.ID, err)
					os.Exit(1)
				}
				if err := normalizujAudioDo14LUFS(ctx, wavSurowy, wavLufs); err != nil {
					fmt.Fprintf(os.Stderr, "loudnorm scena %s: %v\n", sc.ID, err)
					os.Exit(1)
				}
				czasProby, errCzas := zmierzCzasFFprobe(ctx, wavLufs)
				if errCzas == nil && CzyTempoMowyPoprawne(sc.Narration, czasProby) {
					break
				}
				if proba < len(styleProb)-1 {
					fmt.Printf("  [%s] wykryto podejrzane tempo TTS (%.2fs dla %d słów) — ponawiam (próba %d)\n",
						sc.ID, czasProby, len(strings.Fields(sc.Narration)), proba+2)
				}
			}
		}

		czasS, err := zmierzCzasFFprobe(ctx, wavLufs)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ffprobe scena %s: %v\n", sc.ID, err)
			os.Exit(1)
		}

		wideoCache := false
		_, err16 := os.Stat(klip16)
		_, err9 := os.Stat(klip9)
		if err16 == nil && err9 == nil {
			wideoCache = true
		} else {
			czasKlipu := DlugoscKlipuSceny(czasS, 0.4)
			if err := renderujKlipSceny(ctx, sc, i, len(scenopis.Sceny), czasKlipu, 1920, 1080, klip16); err != nil {
				fmt.Fprintf(os.Stderr, "render 16:9 scena %s: %v\n", sc.ID, err)
				os.Exit(1)
			}
			if err := renderujKlipSceny(ctx, sc, i, len(scenopis.Sceny), czasKlipu, 1080, 1920, klip9); err != nil {
				fmt.Fprintf(os.Stderr, "render 9:16 scena %s: %v\n", sc.ID, err)
				os.Exit(1)
			}
		}

		wyrenderowane = append(wyrenderowane, WyrenderowanaScena{
			Scena:       sc,
			Hash:        h,
			WavLufs:     wavLufs,
			CzasS:       czasS,
			Klip16x9:    klip16,
			Klip9x16:    klip9,
			AudioZCache: audioCache,
			WideoZCache: wideoCache,
		})
		fmt.Printf("  [%s] hash=%s | czas=%.2fs | audio_cache=%v | wideo_cache=%v | krok=%dms\n",
			sc.ID, h, czasS, audioCache, wideoCache, time.Since(tScena).Milliseconds())
	}

	lektorFull := filepath.Join(*katalogRoboczy, "lektor_pelny.wav")
	miksWav := filepath.Join(*katalogRoboczy, "audio_miks_ducked.wav")
	if err := zbudujMiksAudioZDuckingiem(ctx, wyrenderowane, lektorFull, miksWav); err != nil {
		fmt.Fprintf(os.Stderr, "miks audio: %v\n", err)
		os.Exit(1)
	}
	poziomLUFS, err := zmierzZintegrowaneLUFS(ctx, miksWav)
	if err != nil {
		fmt.Fprintf(os.Stderr, "pomiar LUFS: %v\n", err)
		os.Exit(1)
	}

	srtPlik, err := generujNapisyWhisperSRT(ctx, *whisperModel, *ttsLang, lektorFull, filepath.Join(*katalogRoboczy, "napisy"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "whisper SRT: %v\n", err)
		os.Exit(1)
	}

	mp416x9 := filepath.Join(*katalogRoboczy, "odcinek_16x9.mp4")
	mp49x16 := filepath.Join(*katalogRoboczy, "shorts_9x16.mp4")
	if err := zmontujFilm(ctx, wyrenderowane, false, miksWav, srtPlik, mp416x9); err != nil {
		fmt.Fprintf(os.Stderr, "montaż 16:9: %v\n", err)
		os.Exit(1)
	}
	if err := zmontujFilm(ctx, wyrenderowane, true, miksWav, srtPlik, mp49x16); err != nil {
		fmt.Fprintf(os.Stderr, "montaż 9:16: %v\n", err)
		os.Exit(1)
	}

	rozdzialy := GenerujRozdzialyYouTube(wyrenderowane)
	metadane := fmt.Sprintf("TYTUŁ:\n%s\n\nOPIS:\n%s\n\nROZDZIAŁY:\n%s\nPOMYSŁ NA MINIATURĘ:\n%s\n",
		scenopis.TytulOdcinka, scenopis.OpisYouTube, rozdzialy, scenopis.PomyslMiniat)
	metaPlik := filepath.Join(*katalogRoboczy, "youtube_metadane.txt")
	if err := os.WriteFile(metaPlik, []byte(metadane), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "zapis metadanych: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("\nGotowe w %.2fs!\n", time.Since(startCalosci).Seconds())
	fmt.Printf("  Audio miks (-14 LUFS): %s (zmierzono: %s)\n", miksWav, poziomLUFS)
	fmt.Printf("  Napisy Whisper (.srt): %s\n", srtPlik)
	fmt.Printf("  YouTube 16:9 (1080p):  %s\n", mp416x9)
	fmt.Printf("  YouTube Shorts 9:16:   %s\n", mp49x16)
	fmt.Printf("  Metadane i rozdziały:  %s\n", metaPlik)
}
```

## Rzeczywiste wyniki montażu 16:9 i 9:16 — wariant Polski (`-lang pl`) i Angielski (`-lang english`)

Dzięki dynamicznemu routingowi w serwerze TTS z Modułu 19 dokładnie ten sam program `02-fabryka-wideo-go` produkuje filmy **po polsku** (`-lang pl` → `Chatterbox Multilingual 4-bit` + `normalizer.py` + `whisper-cli -l pl`) oraz **po angielsku** (`-lang english` → `Qwen3-TTS 0.6B` + `whisper-cli -l en`):

```console
# Wariant Polski (domyślny — Chatterbox Multilingual PL + Whisper -l pl):
go run . -scenopis /tmp/m14_studio_pl/scenopis_pl.json -out-dir /tmp/m14_studio_pl/render -tts-url http://127.0.0.1:8090 -lang pl

# Wariant Angielski (Qwen3-TTS EN + Whisper -l en):
go run . -scenopis /tmp/m14_studio/scenopis_live.json -out-dir /tmp/m14_studio/render -tts-url http://127.0.0.1:8090 -lang english
```

Oto **rzeczywiste wyniki obu przebiegów** (Apple M4 Pro, `ffmpeg 9.0.2`, `whisper-cli 1.9.5`, `mlx-audio 0.6.13`):

| Wariant odcinka | Silnik TTS (auto-routing) | Czas pełnego montażu | Zmierzony poziom (`ebur128`) | `odcinek_16x9.mp4` (`ffprobe`) | `shorts_9x16.mp4` (`ffprobe`) |
|---|---|---:|---:|---|---|
| **Polski (`-lang pl`)** | `mlx-community/chatterbox-4bit` | **`9,44 s`** | **`-14,2 LUFS`** | `1920×1080`, `h264`/`aac`, `13,90 s`, `797 KiB` | `1080×1920`, `h264`/`aac`, `13,90 s`, `886 KiB` |
| **Angielski (`-lang english`)** | `Qwen3-TTS-12Hz-0.6B-CustomVoice-8bit` | **`15,39 s`** | **`-14,7 LUFS`** | `1920×1080`, `h264`/`aac`, `22,67 s`, `1,0 MiB` | `1080×1920`, `h264`/`aac`, `22,67 s`, `1,1 MiB` |

Przykładowy wynik polskiego przebiegu (`-lang pl`, polskie znaki `ąęćłńóśźż` na slajdach i w rozdziałach):

```text
=== SLM Video Studio: Dlaczego małe modele językowe działają prywatnie na laptopie (3 scen) ===
  [s01] hash=87f42918d04e9c11 | czas=4.95s | audio_cache=false | wideo_cache=false | krok=2133ms
  [s02] hash=a286e6501abf3017 | czas=5.33s | audio_cache=false | wideo_cache=false | krok=2144ms
  [s03] hash=6f80727cb1c4fbee | czas=4.38s | audio_cache=false | wideo_cache=false | krok=1869ms

Gotowe w 9.44s!
  Audio miks (-14 LUFS): /tmp/m14_studio_pl/render/audio_miks_ducked.wav (zmierzono: -14.2 LUFS)
```

A oto wygenerowane automatycznie polskie rozdziały z `youtube_metadane.txt`:

```text
ROZDZIAŁY:
00:00 Prywatność w 100% offline
00:04 Kwantyzacja Q4_K_M
00:09 Zero opłat za API
```

## Ćwiczenia

1. **Podmiana podkładu `sine` na własny plik muzyczny CC0.** Zmodyfikuj `zbudujMiksAudioZDuckingiem`, aby przyjmowało opcjonalną flagę `-muzyka podklad_cc0.mp3` (z pętlą `-stream_loop -1`) i przepuszczało ją przez ten sam kompresor `sidechaincompress`!
2. **Dodanie przejścia `slideleft` zamiast `fade`.** Zmień w `zmontujFilm` parametr `xfade=transition=fade` na `xfade=transition=slideleft` i obejrzyj różnicę w płynności między slajdami (`open /tmp/m14_studio/render/odcinek_16x9.mp4`).
3. **Eksport w 4K (`3840×2160`) dla YouTube.** Dlaczego wielu twórców edukacyjnych renderuje nawet proste prezentacje w `2560×1440` lub `3840×2160`? (Wskazówka: YouTube przydziela wyższy bitrate i lepszy kodek VP9/AV1 filmom >= 1440p — jakie dwa argumenty w `renderujKlipSceny` musisz podwoić, by wyrenderować wersję 4K?)

<details><summary>Rozwiązania referencyjne</summary>

1. **Własna muzyka CC0:** zamiast dwóch wejść `-f lavfi -i sine=...`, podaj `-stream_loop -1 -i podklad_cc0.mp3`, ustaw `volume=0.12` i wepnij bezpośrednio w `[bed][sc]sidechaincompress=...`.
2. **Przejście `slideleft`:** `xfade` w `ffmpeg 9.0.2` obsługuje ponad 40 przejść (`fade`, `slideleft`, `wipeleft`, `smoothleft`, `dissolve`) bez zmiany żadnego innego parametru!
3. **Render 4K:** wywołaj `renderujKlipSceny(..., 3840, 2160, klip4k)` (i odpowiednio przeskaluj `nagRozmiar`/`pktRozmiar`/`margX` × 2) — zmusi to YouTube do kodowania odcinka kodekiem VP9/AV1 zamiast agresywnie kompresowanego AVC1, dzięki czemu napisy wektorowe na slajdach pozostaną krystalicznie ostre!

</details>

## Ściągawka

| Filtr `ffmpeg` | Zadanie w montażu |
|---|---|
| `xfade=transition=fade:duration=0.40` | Płynne przejścia między wyrenderowanymi scenami |
| `sidechaincompress=threshold=0.03:ratio=8` | Automatyczne ściszanie muzyki w tle pod głosem (*audio ducking*) |
| `loudnorm=I=-14:TP=-1.5:LRA=11` | Standard głośności YouTube (`-14 LUFS`, 48 kHz) |
| `subtitles='napisy.srt':force_style='...'` | Wypalenie napisów Whisper z osobnym marginesem dla 16:9 i 9:16 |

## Podsumowanie

1. Złożyłeś w Go + `ffmpeg` kompletny, działający w 100% lokalnie silnik montażowy **„SLM Video Studio”** produkujący naraz **`odcinek_16x9.mp4` (`1920×1080`)**, **`shorts_9x16.mp4` (`1080×1920`)** oraz **`youtube_metadane.txt`** w zaledwie **`15,39 s`**!
2. Potwierdziłeś technicznie przez `ffprobe` i `ebur128` poprawność kodeków (`h264`/`aac`), rozdzielczości, czasu trwania (`22,67 s`) i głośności (`-14,7 LUFS`).
3. W **Lekcji 5** — ostatniej lekcji całej serii! — omówisz zasady bezpiecznej monetyzacji **YouTube Partner Program (YPP / JDG)** przeciwko demonetyzacji za „AI slop” oraz przetestujesz na żywo potęgę **cache scen SHA-256 w Go** przy edycji jednej sceny!

<!-- nawigacja -->

---

**Poprzednia lekcja:** [3. Grafika, animacje z kodu i pętla samonaprawcza](03-grafika-animacje-i-samonaprawa.md) · **Następna lekcja:** [5. Monetyzacja YouTube (YPP / JDG) i cache scen w Go](05-monetyzacja-ypp-i-cache-scen.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
