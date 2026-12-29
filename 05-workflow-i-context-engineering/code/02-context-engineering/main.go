// plik: 02-context-engineering/main.go
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Wiadomosc reprezentuje pojedynczą turę rozmowy w oknie kontekstowym.
type Wiadomosc struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// SzacujTokenyPL estymuje liczbę tokenów polskiego tekstu (~3,2 znaku na token + narzut roli).
// Używane jako szybka bramka budżetu, gdy nie chcemy robić dodatkowego RTT na /tokenize.
func SzacujTokenyPL(tekst string) int {
	znaki := len([]rune(tekst))
	if znaki == 0 {
		return 0
	}
	return (znaki*10+31)/32 + 6
}

// PoliczTokenyOkna zwraca szacunkowy koszt całej listy wiadomości w tokenach.
func PoliczTokenyOkna(lista []Wiadomosc) int {
	suma := 0
	for _, w := range lista {
		suma += SzacujTokenyPL(w.Content)
	}
	return suma
}

// MagazynFaktowSQLite przechowuje trwałe fakty o użytkowniku w lokalnej bazie SQLite.
// Używa standardowego narzędzia CLI `sqlite3` (z nix-shell), bez wymagań CGo ani zewnętrznych sterowników.
type MagazynFaktowSQLite struct {
	SciezkaDB string
}

// Inicjalizuj tworzy tabelę faktów, jeśli jeszcze nie istnieje.
func (m *MagazynFaktowSQLite) Inicjalizuj(ctx context.Context) error {
	sql := `CREATE TABLE IF NOT EXISTS fakty (
		klucz TEXT PRIMARY KEY,
		wartosc TEXT NOT NULL,
		zaktualizowano TEXT NOT NULL
	);`
	_, err := m.uruchomSQL(ctx, sql)
	return err
}

func escapujSQL(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

// ZapiszFakt wstawia lub aktualizuje pojedynczy fakt klucz=wartość w SQLite.
func (m *MagazynFaktowSQLite) ZapiszFakt(ctx context.Context, klucz, wartosc string) error {
	klucz = strings.TrimSpace(klucz)
	wartosc = strings.TrimSpace(wartosc)
	if klucz == "" || wartosc == "" {
		return fmt.Errorf("klucz i wartość faktu nie mogą być puste")
	}
	sql := fmt.Sprintf(
		"INSERT INTO fakty(klucz, wartosc, zaktualizowano) VALUES('%s', '%s', '%s') "+
			"ON CONFLICT(klucz) DO UPDATE SET wartosc=excluded.wartosc, zaktualizowano=excluded.zaktualizowano;",
		escapujSQL(klucz), escapujSQL(wartosc), time.Now().UTC().Format(time.RFC3339),
	)
	_, err := m.uruchomSQL(ctx, sql)
	return err
}

// PobierzFakty zwraca wszystkie zapisane fakty z SQLite posortowane po kluczu.
func (m *MagazynFaktowSQLite) PobierzFakty(ctx context.Context) (map[string]string, error) {
	wyj, err := m.uruchomSQL(ctx, "SELECT klucz, wartosc FROM fakty ORDER BY klucz;")
	if err != nil {
		return nil, err
	}
	fakty := make(map[string]string)
	for _, linia := range strings.Split(strings.TrimSpace(wyj), "\n") {
		if linia == "" {
			continue
		}
		czesci := strings.SplitN(linia, "|", 2)
		if len(czesci) == 2 {
			fakty[czesci[0]] = czesci[1]
		}
	}
	return fakty, nil
}

func (m *MagazynFaktowSQLite) uruchomSQL(ctx context.Context, sql string) (string, error) {
	cmd := exec.CommandContext(ctx, "sqlite3", m.SciezkaDB, sql)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("sqlite3 błąd: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// ZarzadcaKontekstu utrzymuje ciasny budżet tokenów (np. 4096 na NEO 8 GB)
// łącząc: [stały system] + [fakty z SQLite] + [streszczenie] + [okno przesuwne ostatnich N tur].
type ZarzadcaKontekstu struct {
	BudzetWejscia int
	OstatnieTury  int
	Streszczenie  string
	Historia      []Wiadomosc
}

// ZbudujPrompt składa finalną listę wiadomości mieszczącą się w budżecie tokenów.
func (z *ZarzadcaKontekstu) ZbudujPrompt(systemBazowy string, fakty map[string]string, nowePytanie string) []Wiadomosc {
	var sys strings.Builder
	sys.WriteString(systemBazowy)
	if len(fakty) > 0 {
		sys.WriteString("\n\nZapamiętane fakty o użytkowniku (z lokalnej bazy SQLite):")
		for k, v := range fakty {
			fmt.Fprintf(&sys, "\n- %s: %s", k, v)
		}
	}
	if strings.TrimSpace(z.Streszczenie) != "" {
		sys.WriteString("\n\nStreszczenie wcześniejszej rozmowy:\n")
		sys.WriteString(strings.TrimSpace(z.Streszczenie))
	}

	wynik := []Wiadomosc{{Role: "system", Content: sys.String()}}
	koniec := len(z.Historia)
	start := koniec - z.OstatnieTury
	if start < 0 {
		start = 0
	}
	okno := append([]Wiadomosc(nil), z.Historia[start:koniec]...)
	pytanie := Wiadomosc{Role: "user", Content: nowePytanie}

	// Jeśli mimo okna przesuwnego przekraczamy budżet tokenów, przycinamy najstarsze tury z okna.
	for len(okno) > 0 && PoliczTokenyOkna(append(append([]Wiadomosc(nil), wynik...), append(okno, pytanie)...)) > z.BudzetWejscia {
		okno = okno[1:]
	}
	wynik = append(wynik, okno...)
	wynik = append(wynik, pytanie)
	return wynik
}

func wywolajSLM(ctx context.Context, klient *http.Client, url, model string, wiad []Wiadomosc, schemat map[string]any, maxTok int) (string, int, error) {
	payload := map[string]any{
		"model":                model,
		"messages":             wiad,
		"temperature":          0,
		"seed":                 42,
		"max_tokens":           maxTok,
		"chat_template_kwargs": map[string]any{"enable_thinking": false},
	}
	if schemat != nil {
		payload["response_format"] = schemat
	}
	cialo, err := json.Marshal(payload)
	if err != nil {
		return "", 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := klient.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", 0, err
	}
	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}
	var odp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens int `json:"prompt_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(dane, &odp); err != nil {
		return "", 0, err
	}
	if len(odp.Choices) == 0 {
		return "", 0, fmt.Errorf("brak choices w odpowiedzi")
	}
	return strings.TrimSpace(odp.Choices[0].Message.Content), odp.Usage.PromptTokens, nil
}

func wyciagnijFakty(ctx context.Context, klient *http.Client, url, model, tekst string) (map[string]string, error) {
	schemat := map[string]any{
		"type": "json_schema",
		"json_schema": map[string]any{
			"name":   "fakty_uzytkownika",
			"strict": true,
			"schema": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"fakty"},
				"properties": map[string]any{
					"fakty": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type":                 "object",
							"additionalProperties": false,
							"required":             []string{"klucz", "wartosc"},
							"properties": map[string]any{
								"klucz":   map[string]any{"type": "string"},
								"wartosc": map[string]any{"type": "string"},
							},
						},
					},
				},
			},
		},
	}
	raw, _, err := wywolajSLM(ctx, klient, url, model, []Wiadomosc{
		{Role: "system", Content: "Wyciągnij z wypowiedzi użytkownika wyłącznie trwałe fakty (np. imie, profil_sprzetowy, jezyk_programowania, miasto). Jeśli nie ma żadnych faktów, zwróć pustą tablicę."},
		{Role: "user", Content: tekst},
	}, schemat, 160)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Fakty []struct {
			Klucz   string `json:"klucz"`
			Wartosc string `json:"wartosc"`
		} `json:"fakty"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, err
	}
	wynik := make(map[string]string)
	for _, f := range parsed.Fakty {
		if strings.TrimSpace(f.Klucz) != "" && strings.TrimSpace(f.Wartosc) != "" {
			wynik[strings.ToLower(strings.TrimSpace(f.Klucz))] = strings.TrimSpace(f.Wartosc)
		}
	}
	return wynik, nil
}

func main() {
	urlFlag := flag.String("url", "", "adres llama-server (domyślnie SLM_URL lub http://127.0.0.1:8080)")
	modelFlag := flag.String("model", "", "nazwa modelu")
	flag.Parse()

	url := strings.TrimSpace(*urlFlag)
	if url == "" {
		url = strings.TrimSpace(os.Getenv("SLM_URL"))
	}
	if url == "" {
		url = "http://127.0.0.1:8080"
	}
	model := strings.TrimSpace(*modelFlag)
	if model == "" {
		if strings.EqualFold(os.Getenv("SLM_PROFILE"), "pro") {
			model = "Qwen/Qwen3-14B-GGUF:Q4_K_M"
		} else {
			model = "Qwen/Qwen3-4B-GGUF:Q4_K_M"
		}
	}

	ctx := context.Background()
	klient := &http.Client{Timeout: 60 * time.Second}

	tmpDir, err := os.MkdirTemp("", "slm-pamiec-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "mktemp: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(tmpDir)

	magazyn := &MagazynFaktowSQLite{SciezkaDB: filepath.Join(tmpDir, "pamiec.db")}
	if err := magazyn.Inicjalizuj(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "init SQLite: %v\n", err)
		os.Exit(1)
	}

	// Symulujemy 6-turową sesję, w której w turze 1 padły kluczowe fakty, a tury 2–5 zapełniają okno.
	zarzadca := &ZarzadcaKontekstu{
		BudzetWejscia: 450, // celowo ciasny budżet wejścia do demonstracji przycinania i streszczania
		OstatnieTury:  4,   // 2 pary user/assistant w oknie przesuwnym
	}
	systemBazowy := "Jesteś lokalnym asystentem technicznym. Korzystaj z zapamiętanych faktów i streszczenia rozmowy. Odpowiadaj krótko po polsku."

	wejscia := []string{
		"Cześć, nazywam się Marek, piszę głównie w Go i pracuję na laptopie z 8 GB RAM w Krakowie.",
		"Wyjaśnij w dwóch zdaniach, dlaczego kwantyzacja Q4_K_M oszczędza RAM.",
		"A czym w skrócie różni się GGUF od MLX? Dwa zdania.",
		"Podaj dwie zalety Prefix Caching dla długich dokumentów.",
		"Jakie dwa błędy najczęściej psują JSON bez Structured Outputs?",
		"Przypomnij mi na koniec: jak mam na imię, w jakim języku piszę i jaki limit RAM ma mój laptop?",
	}

	fmt.Printf("=== Context Engineering (budżet wejścia=%d tok, okno=%d wiadomości, SQLite) ===\n",
		zarzadca.BudzetWejscia, zarzadca.OstatnieTury)

	for i, pyt := range wejscia {
		// 1. Ekstrakcja trwałych faktów z wypowiedzi użytkownika (np. tylko tura 1 lub gdy tekst wygląda na deklarację)
		if i == 0 {
			faktyNowe, err := wyciagnijFakty(ctx, klient, url, model, pyt)
			if err != nil {
				fmt.Fprintf(os.Stderr, "ekstrakcja faktów: %v\n", err)
				os.Exit(1)
			}
			for k, v := range faktyNowe {
				if err := magazyn.ZapiszFakt(ctx, k, v); err != nil {
					fmt.Fprintf(os.Stderr, "zapis faktu %s: %v\n", k, err)
					os.Exit(1)
				}
			}
			fmt.Printf("  [SQLite] Zapisano fakty z tury 1: %v\n", faktyNowe)
		}

		// 2. Jeśli historia przekracza okno przesuwne, streszczamy najstarszą parę tur (rolling summary)
		if len(zarzadca.Historia) > zarzadca.OstatnieTury {
			doStreszczenia := zarzadca.Historia[:2]
			tekstStary := fmt.Sprintf("Dotychczasowe streszczenie: %s\nNowe wypowiedzi do dodania:\nUżytkownik: %s\nAsystent: %s",
				zarzadca.Streszczenie, doStreszczenia[0].Content, doStreszczenia[1].Content)
			streszcz, _, err := wywolajSLM(ctx, klient, url, model, []Wiadomosc{
				{Role: "system", Content: "Zaktualizuj zwięzłe streszczenie rozmowy po polsku w maksymalnie 2 krótkich zdaniach."},
				{Role: "user", Content: tekstStary},
			}, nil, 90)
			if err != nil {
				fmt.Fprintf(os.Stderr, "streszczanie: %v\n", err)
				os.Exit(1)
			}
			zarzadca.Streszczenie = streszcz
			zarzadca.Historia = zarzadca.Historia[2:]
		}

		fakty, err := magazyn.PobierzFakty(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "odczyt SQLite: %v\n", err)
			os.Exit(1)
		}

		prompt := zarzadca.ZbudujPrompt(systemBazowy, fakty, pyt)
		odp, realneTok, err := wywolajSLM(ctx, klient, url, model, prompt, nil, 96)
		if err != nil {
			fmt.Fprintf(os.Stderr, "tura %d: %v\n", i+1, err)
			os.Exit(1)
		}
		zarzadca.Historia = append(zarzadca.Historia,
			Wiadomosc{Role: "user", Content: pyt},
			Wiadomosc{Role: "assistant", Content: odp},
		)

		fmt.Printf("Tura %d | prompt=%3d tok (wiad=%d) | odp: %s\n",
			i+1, realneTok, len(prompt), strings.ReplaceAll(odp, "\n", " "))
	}
}
