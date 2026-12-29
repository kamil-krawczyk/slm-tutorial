---
id: "02"
title: "Context Engineering w ciasnym oknie 4k–8k: budżet tokenów, streszczanie i pamięć SQLite"
difficulty: "intermediate"
section: "05-workflow-i-context-engineering"
prerequisites:
  - "05-workflow-i-context-engineering/01-maszyny-stanow-workflows.md"
---

# 2. Context Engineering w ciasnym oknie `4k–8k`: budżet tokenów, streszczanie i pamięć SQLite

## Informacje o module

- **Poziom trudności:** intermediate
- **Wymagania wstępne:** [1. Maszyny stanów (Workflows)](01-maszyny-stanow-workflows.md), `sqlite3` (z `shell.nix`) oraz model `Qwen/Qwen3-4B-GGUF:Q4_K_M` (2,32 GiB).
- **Profile sprzętowe:** oba (szczególnie krytyczne na NEO 8 GB).
- **Cele nauki:**
  1. Zaprojektować **budżet tokenów** dla ciasnego okna kontekstowego `4k–8k` tak, aby nie zapchać RAM-u na Profilu NEO (8 GB) i utrzymać niski TTFT.
  2. Połączyć trzy komplementarne warstwy pamięci długoterminowej: **okno przesuwne (*sliding window*)**, **okresowe streszczanie (*rolling summary*)** oraz **lokalny magazyn faktów w SQLite**.
  3. Zmierzyć na żywym `Qwen3-4B`, jak ustabilizować rozmiar promptu poniżej twardego limitu i dlaczego jakość pamięci długoterminowej zależy bezpośrednio od schematu ekstraktora faktów.

---

## Problem: w dwudziestej turze rozmowy rośnie RAM, spada prędkość, a model zapomina początek

W kartach modeli na Hugging Face często zobaczysz imponujące hasło: *„Context length: 32k / 128k”*. Wielu początkujących twórców aplikacji bierze tę liczbę dosłownie i przy każdej kolejnej turze rozmowy dokleja całą historię czatu do tablicy `messages`, licząc na to, że „model sobie poradzi”.

Na sprzęcie klasy **NEO (8 GB RAM)** — a nawet na większych maszynach przy wielu użytkownikach — takie naiwne podejście psuje aplikację na trzy sposoby jednocześnie:
1. **Koszt pamięci KV Cache:** jak policzyliśmy w Module 2, zwiększenie `--ctx-size` z `4 096` do `32 768` tokenów podnosi rozmiar samego KV Cache ośmiokrotnie — w `Qwen3-4B` w `f16` z `~0,56 GiB` do ponad **`4,5 GiB`** (wypierając system operacyjny w swap!).
2. **Spadek szybkości i degradacja uwagi (*Context Rot*):** im dłuższy, zaszumiony prompt pełen starych dygresji, tym dłuższy TTFT, wolniejszy *decode* i tym większa szansa, że mały model pogubi się w sprzecznych fragmentach sprzed piętnastu wiadomości.
3. **Brutalne ucięcie przez serwer:** gdy historia przekroczy `--ctx-size`, serwer wyrzuca błąd albo po cichu obcina początek rozmowy — czyli dokładnie tę pierwszą wiadomość, w której użytkownik przedstawił się i podał wymagania swojego projektu!

Rozwiązaniem jest **Context Engineering** (inżynieria kontekstu): świadome traktowanie okna `4k–8k` jak **ciasnej pamięci podręcznej CPU**, a nie jak nieskończonego dysku twardego.

## 1. Dlaczego okno `4k–8k` to twardy budżet, a nie ograniczenie do obejścia?

Na Profilu NEO (8 GB) z modelem `Qwen3-4B-Q4_K_M` (`2,32 GiB` wag) bezpieczny rozmiar okna to **`4 096` do `8 192` tokenów**. Zamiast wpychać tam całą historię, podziel budżet `4 096` tokenów jak inżynier systemowy:

| Strefa okna (`4 096` tok) | Rezerwa tokenów | Zawartość |
|---|---:|---|
| **1. Stały prompt systemowy** | `~250–400` tok | Rola, zasady, format (niezmienne → trafia w Prefix Cache!) |
| **2. Trwałe fakty (SQLite)** | `~150–300` tok | Kluczowe preferencje i encje użytkownika wyciągnięte wcześniej |
| **3. Streszczenie (*Rolling Summary*)** | `~200–350` tok | Skondensowany opis starszych tur, które wypadły z okna |
| **4. Okno przesuwne (*Sliding Window*)** | `~1 500–2 200` tok | Ostatnie `2–4` pary `user`/`assistant` w oryginalnym brzmieniu |
| **5. Bieżące pytanie + dokument RAG** | `~500–800` tok | Nowa wiadomość użytkownika (i ewentualne fragmenty z Modułu 6) |
| **6. Rezerwa na odpowiedź (`max_tokens`)** | `~512` tok | Gwarantowane miejsce na generowaną odpowiedź bez ucięcia |

Zauważ jedną kluczową korzyść tej architektury: nawet po **100 turach rozmowy** rozmiar promptu nigdy nie przekracza ustalonego pułapu (np. `3 500` tokenów wejścia), zużycie RAM jest w 100% stałe, a TTFT pozostaje płaski!

## 2. Trzy warstwy pamięci w ciasnym oknie kontekstowym

Żadna z trzech technik pamięci nie wystarcza sama — dopiero razem tworzą odporny system:

1. **Okno przesuwne (*Sliding Window*):** trzyma w pełnej, niezmienionej formie tylko ostatnie `N` wiadomości (np. 2 ostatnie wymiany zdań). Zapewnia płynny, naturalny dialog („a co z tym drugim punktem?”), ale po `N` turach bezlitośnie zapomina wszystko wcześniejsze.
2. **Okresowe streszczanie historii (*Rolling Summary*):** zanim najstarsza para wiadomości wypadnie z okna przesuwnego, mały model w osobnym, krótkim wywołaniu (`max_tokens: 90`) dopisuje jej sens do 2-zdaniowego streszczenia rozmowy. Zachowuje wątek tematyczny, ale przy wielokrotnym streszczaniu może rozmyć konkretne liczby lub nazwy własne (efekt „głuchego telefonu”).
3. **Lokalny magazyn faktów w SQLite (*Structured Memory*):** najważniejsze, twarde fakty o użytkowniku (`imie`, `jezyk_programowania`, `miasto`, `pamiec_ram`) wyodrębniamy przez **JSON Schema** i zapisujemy jako pary `klucz → wartość` w lokalnej bazie **SQLite** (z aktualizacją `ON CONFLICT DO UPDATE`). Te fakty nigdy nie podlegają „głuchemu telefonowi” streszczania i przetrwają nawet restart całej aplikacji!

## 3. Implementacja w Go z lokalną bazą SQLite (`02-context-engineering`)

Nasz program w Go implementuje wszystkie trzy warstwy naraz:
- `MagazynFaktowSQLite` tworzy i odpytuje lokalną bazę SQLite (używając `sqlite3` dostępnego w naszym `shell.nix`, bez konieczności kompilacji CGo ani pobierania zewnętrznych paczek).
- `ZarzadcaKontekstu` pilnuje twardego budżetu tokenów wejścia (`BudzetWejscia: 450` — celowo ciasny próg, żeby wyraźnie zaobserwować działanie mechanizmu już w 6 turach!), składając prompt w kolejności `[system + fakty SQLite + rolling summary] + [okno przesuwne] + [nowe pytanie]` i przycinając najstarsze wiadomości, jeśli przekroczą budżet.
- `wyciagnijFakty` wyodrębnia trwałe fakty z wypowiedzi użytkownika przez `json_schema` i zapisuje je w SQLite.

```go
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
```

## 4. Rzeczywiste wyniki 6-turowej sesji (`Qwen3-4B-Q4_K_M`) i cenna lekcja z pamięci faktów

Uruchomienie w `05-workflow-i-context-engineering/code/02-context-engineering/` (przy działającym `llama-server` na `:8080`):

```console
go test -v ./... && go run . -url http://127.0.0.1:8080 -model Qwen/Qwen3-4B-GGUF:Q4_K_M
```

Rzeczywiste wyjście na Apple M4 Pro:

```text
=== Context Engineering (budżet wejścia=450 tok, okno=4 wiadomości, SQLite) ===
  [SQLite] Zapisano fakty z tury 1: map[imie:Marek jezyk_programowania:Go miasto:Kraków profil_sprzetowy:laptop]
Tura 1 | prompt=144 tok (wiad=2) | odp: Cześć Marek! Zauważylem, że piszesz głównie w Go i korzystasz z laptopa w Krakowie. Jak się masz z pamięcią?
Tura 2 | prompt=220 tok (wiad=4) | odp: Kwantyzacja Q4_K_M redukuje rozmiar danych przez ograniczenie liczby bitów używanych na każdy piksel. To pozwala oszczędzać pamięć RAM, ponieważ dane są reprezentowane z mniejszą dokładnością.
Tura 3 | prompt=311 tok (wiad=6) | odp: GGUF i MLX to różne formaty plików modeli AI. GGUF jest bardziej złożony i oficjalnie wspierany, a MLX jest prostszy, ale może nie działać na wszystkich platformach.
Tura 4 | prompt=356 tok (wiad=6) | odp: Prefix Caching zwiększa szybkość przetwarzania przez reutilizację częściowych wyników. Pozwala również zredukować obciążenie systemu dzięki ograniczeniu obliczeń na długich dokumentach.
Tura 5 | prompt=361 tok (wiad=6) | odp: Najczęstsze błędy to brak ujęcia wszystkich danych w strukturze JSON i niepoprawne typy wartości, np. przypisanie stringa do pola liczbowego.
Tura 6 | prompt=389 tok (wiad=6) | odp: Twój imię to Marek, piszesz na Go, a Twój laptop ma limit RAM wynikający z jego konfiguracji, ale konkretny limit nie został wskazany.
```

Przeanalizuj **trzy** bardzo pouczające obserwacje z tego prawdziwego przebiegu:

1. **Rozmiar promptu ustabilizował się poniżej twardego limitu:** `144 → 220 → 311 → 356 → 361 → 389` tokenów (zawsze `< 450`, liczba wiadomości zamrożona na `6`), mimo że tury 1 i 2 dawno opuściły okno przesuwne!
2. **Pamięć z SQLite przetrwała wypchnięcie tury 1 — ale ujawniła ważną lekcję o schemacie ekstraktora:** w turze 6 model bezbłędnie przypomniał sobie z SQLite imię **`Marek`** oraz język **`Go`**, mimo że oryginalna tura 1 w ogóle nie była już w tablicy `messages`. Jednocześnie uczciwie odpowiedział, że *konkretny limit RAM nie został wskazany* — bo spójrz na linię `[SQLite]` z tury 1: ekstraktor zapisał `profil_sprzetowy: laptop`, gubiąc szczegół `8 GB RAM`! Dlaczego? Bo w prompcie ekstraktora napisaliśmy ogólne `profil_sprzetowy` zamiast osobnego pola `pamiec_ram` (i przykładu *few-shot*: `"laptop z 8 GB RAM" -> pamiec_ram: "8 GB"`). Pamięć długoterminowa jest dokładnie tak precyzyjna, jak schemat ekstrakcji, który do niej zapisuje.
3. **Dodatkowa obserwacja o halucynacji w turze 2:** zwróć uwagę na odpowiedź 4B w turze 2 (*„ograniczenie liczby bitów używanych na każdy piksel”* — pomylenie wag sieci z pikselami obrazu!). To idealne przejście do **Modułu 6 (Lokalny RAG)**: jeśli chcesz, by mały model 4B udzielał w 100% rzetelnych odpowiedzi merytorycznych o kwantyzacji, regulaminach czy dokumentacji, **nie każ mu zgadywać z pamięci wag — dostarcz mu właściwe fragmenty z lokalnej bazy wiedzy!**

> **W produkcji — pamiętaj o Prefix Cache!** Zauważ, że w `ZbudujPrompt` wkleiliśmy `Streszczenie` do wiadomości `system`, która zmienia się co 2 tury. Jeśli twój prompt systemowy jest długi (`> 1 000` tokenów, np. zawiera opis reguł i narzędzi), trzymaj **niezmienny prompt systemowy jako pierwszą wiadomość `system`**, a zmienne `fakty SQLite` oraz `streszczenie` wrzucaj w drugą wiadomość tuż przed oknem przesuwnym — wtedy początek zachowa 100% trafień w **Prefix Cache** z Modułu 3!

## Ćwiczenia

1. **Naprawa pamiętania `8 GB RAM` w ekstraktorze faktów.** W `wyciagnijFakty` w `02-context-engineering/main.go` zmień listę przykładowych kluczy na `(imie, pamiec_ram, urzadzenie, jezyk_programowania, miasto)` i dodaj jeden przykład *few-shot* w prompcie systemowym. Uruchom program ponownie i sprawdź, czy w turze 6 model poprawnie przypomni sobie zarówno `Marek`, `Go`, jak i `8 GB RAM`.
2. **Rozdzielenie stałego i zmiennego prefiksu pod Prefix Caching.** Zmodyfikuj `ZbudujPrompt` w `main.go` tak, aby `systemBazowy` było osobną, pierwszą wiadomością `system`, a fakty z SQLite i streszczenie trafiały do drugiej wiadomości (np. `system` lub `user` z prefiksem `[KONTEKST SESJI]`). Zaktualizuj `TestZarzadcaKontekstuBudzet` w `main_test.go`.
3. **Policzenie budżetu RAM dla 8 GB NEO.** Masz aplikację na MacBooku Neo 8 GB z modelem `Qwen3-4B-Q4_K_M` (`2,32 GiB`), gdzie `1` token KV Cache (`f16`) kosztuje `~144 KiB`. Policz, ile MiB pamięci RAM oszczędzasz, utrzymując ciasne okno `4 096` tokenów z naszym `ZarzadcaKontekstu` zamiast rozciągać okno na `32 768` tokenów bez przycinania historii.

<details><summary>Rozwiązania referencyjne</summary>

1. **Efekt doprecyzowania schematu:** jawne nazwanie klucza `pamiec_ram` w prompcie `wyciagnijFakty` sprawia, że `Qwen3-4B` zapisuje parę `pamiec_ram: 8 GB` do SQLite w turze 1, dzięki czemu w turze 6 model bez wahania odpowiada `8 GB RAM`.
2. **Ochrona Prefix Cache:** rozbicie na `wynik := []Wiadomosc{{Role: "system", Content: systemBazowy}, {Role: "system", Content: kontekstDynamiczny}}` gwarantuje, że prefiks tokenów z `systemBazowy` nie zmienia się nigdy między turami i pozostaje w ciepłym slocie KV Cache.
3. **Oszczędność pamięci KV Cache:**
   - Dla `4 096` tokenów: $4\thinspace 096 \times 144\text{ KiB} \approx 576\text{ MiB}$ (`0,56 GiB`).
   - Dla `32 768` tokenów: $32\thinspace 768 \times 144\text{ KiB} \approx 4\thinspace 608\text{ MiB}$ (`4,50 GiB`).
   - **Oszczędność: ~`4,03 GiB` RAM!** Na laptopie z 8 GB RAM to dosłownie różnica między płynnie działającą aplikacją a całkowitym zamrożeniem systemu przez swapping.

</details>

## Ściągawka

| Warstwa pamięci | Co przechowuje? | Koszt tokenów | Odporność na restart |
|---|---|---:|---|
| **Okno przesuwne (*Sliding Window*)** | Ostatnie `2–4` pary wiadomości dosłownie | Stały limit | Nie |
| **Streszczenie (*Rolling Summary*)** | Skondensowany wątek starszej części sesji | `~100–300` tok | Opcjonalnie (zapis w DB) |
| **Magazyn faktów (SQLite)** | Twarde pary `klucz → wartość` (imiona, sprzęt, preferencje) | `~100–250` tok | **Tak (trwały plik `.db`)** |

## Podsumowanie

1. Ciasne okno `4k–8k` na Profilu NEO (8 GB) oszczędza ponad **4 GiB pamięci RAM** względem `32k`, utrzymuje stały TTFT i chroni mały model przed degradacją uwagi w długich sesjach.
2. Połączenie **okna przesuwnego**, **okresowego streszczania** i **lokalnej bazy faktów SQLite** ustabilizowało prompt w 6-turowej sesji poniżej `390` tokenów przy zachowaniu kluczowych informacji z tury 1.
3. Jakość pamięci długoterminowej zależy bezpośrednio od tego, jak precyzyjnie zdefiniujesz klucze w ekstraktorze faktów (brak jawnego klucza `pamiec_ram` spowodował pominięcie `8 GB` przy zapisie do SQLite).
4. W **Module 6 (Lokalny RAG)** dołożysz do tego czwarty, najważniejszy filar wiedzy: prywatne dokumenty firmy wyszukiwane hybrydowo (**BM25 + wektory + lokalny reranker**) z obowiązkowym cytowaniem źródeł.

<!-- nawigacja -->

---

**Poprzednia lekcja:** [1. Maszyny stanów (Workflows) zamiast wolnych agentów](01-maszyny-stanow-workflows.md) · **Następny moduł:** [Moduł 6: Lokalny RAG (Wiedza własna)](../06-lokalny-rag/README.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
