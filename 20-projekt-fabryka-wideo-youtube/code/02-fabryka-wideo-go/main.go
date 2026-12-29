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
