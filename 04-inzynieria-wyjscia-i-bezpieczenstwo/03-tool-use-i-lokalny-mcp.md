---
id: "03"
title: "Function Calling / Tool Use i lokalny serwer MCP w Go"
difficulty: "intermediate"
section: "04-inzynieria-wyjscia-i-bezpieczenstwo"
prerequisites:
  - "04-inzynieria-wyjscia-i-bezpieczenstwo/02-structured-outputs-gbnf.md"
---

# 3. Function Calling / Tool Use i lokalny serwer MCP w Go

## Informacje o module

- **Poziom trudności:** intermediate
- **Wymagania wstępne:** [2. Structured Outputs: JSON Schema i GBNF](02-structured-outputs-gbnf.md) oraz model `Qwen/Qwen3-4B-GGUF:Q4_K_M` (2,32 GiB).
- **Profile sprzętowe:** oba (NEO 8 GB / PRO 48 GB).
- **Cele nauki:**
  1. Zrozumieć mechanizm **wywoływania narzędzi (*Function Calling / Tool Use*)**: model nigdy sam nie uruchamia kodu, lecz zwraca ustrukturyzowaną prośbę, którą waliduje i wykonuje twoja aplikacja.
  2. Zbudować od zera w czystym Go działający **lokalny serwer MCP (*Model Context Protocol*)** po protokole JSON-RPC 2.0 na `stdio` (`initialize`, `tools/list`, `tools/call`).
  3. Połączyć klienta/hosta MCP w Go z lokalnym `llama-server` oraz uniknąć realnej pułapki małych modeli: **zmyślania argumentów przy równoległym wywoływaniu narzędzi** (`parallel_tool_calls: false`).

---

## Problem: model nie zna stanu twojego magazynu i nie powinien liczyć VAT-u w pamięci

Mały model językowy zna gramatykę języka polskiego i podstawy programowania, ale **nie ma dostępu do aktualnych danych twojej firmy**: nie wie, ile stacji dokujących `SKU-303` leży dziś na magazynie ani ile wynosi ich aktualna cena netto. Co więcej, modele językowe są słabymi kalkulatorami — przy mnożeniu i podatkach łatwo o drobną pomyłkę arytmetyczną.

Jeśli po prostu poprosisz mały model o odpowiedź, włączy się mechanizm halucynacji z Modułu 1: model zmyśli cenę albo pomyli kwotę brutto. Rozwiązaniem jest **wywoływanie narzędzi (*Function Calling / Tool Use*)** — a gdy narzędzi przybywa i chcesz je współdzielić między backendem, aplikacją desktopową i lokalnym edytorem, standardem łączącym te światy jest **MCP (*Model Context Protocol*)**.

## 1. Jak działa Tool Use i czym jest lokalny MCP?

Wbrew mylącej nazwie *Function Calling*, **model językowy nigdy sam niczego nie wykonuje**. Cała pętla to zwykła wymiana JSON-ów pod pełną kontrolą twojego kodu:

```text
1. Host (Go)  ──▶ Serwer MCP (stdio):  initialize, tools/list
2. Serwer MCP ──▶ Host (Go):           lista narzędzi + ich JSON Schema (inputSchema)
3. Host (Go)  ──▶ llama-server:        wiadomość użytkownika + lista tools
4. llama-server ─▶ Host (Go):          tool_calls: [{name: "sprawdz_magazyn", arguments: "{\"sku\":\"SKU-303\"}"}]
5. Host (Go)  ──▶ Serwer MCP (stdio):  tools/call ("sprawdz_magazyn", {"sku":"SKU-303"})
6. Serwer MCP ──▶ Host (Go):           {"sku":"SKU-303","sztuk":7,"cena_netto":410}
7. Host (Go)  ──▶ llama-server:        wiadomość role="tool" z wynikiem -> kolejny krok lub odpowiedź końcowa
```

Dlaczego warto rozdzielić **Hosta MCP** (kod rozmawiający z `llama-server`) od **Serwera MCP** (osobny proces komunikujący się po `stdin`/`stdout` ramkami **JSON-RPC 2.0**)?
- **Standaryzacja:** ten sam lokalny serwer MCP (np. dostęp tylko-do-odczytu do firmowej bazy SQLite, magazynu albo katalogu faktur) podepniesz bez zmian pod swój backend, pod aplikację desktopową albo pod dowolnego klienta wspierającego MCP.
- **Izolacja procesu i uprawnień:** serwer MCP działa jako oddzielny proces z własną białą listą narzędzi — jeśli narzędzie nie istnieje na liście (`usun_baze`), serwer zwraca kontrolowany błąd `"isError": true`, a sam Host zawsze narzuca twardy limit iteracji (np. maks. `4` kroki), żeby mały model nigdy nie wpadł w nieskończoną pętlę wywołań.

### Jak projektować definicje narzędzi pod małe modele (1.5B–8B)?

Schematy narzędzi wysyłane w tablicy `tools` trafiają wprost do okna kontekstowego modelu (w postaci wstrzykniętego bloku instrukcji w szablonie czatu). Jeśli wyślesz do 4-miliardowego modelu czterdzieści rozbudowanych endpointów REST z kilkudziesięcioma opcjonalnymi parametrami, zużyjesz połowę budżetu kontekstu, a model zacznie mylić nazwy funkcji i typy argumentów.

W projektach na SLM sprawdzają się cztery proste zasady projektowania narzędzi MCP:
1. **Mało narzędzi o wyrazistych granicach:** trzymaj od `2` do `7` narzędzi na konkretny etap aplikacji; jeśli masz ich więcej, użyj routera (Moduł 5), żeby dobrać mały zestaw narzędzi właściwy dla bieżącej intencji.
2. **Płaskie, jednoznaczne `inputSchema`:** preferuj proste typy (`string`, `integer`, `number`, `enum`) zamiast głęboko zagnieżdżonych obiektów i unii `anyOf`. W polu `description` podawaj konkretny przykład formatu (np. `"Kod produktu, np. SKU-101"`).
3. **Semantyczne komunikaty błędów zamiast kodów HTTP:** jeśli model poda zły kod produktu, nie zwracaj suchego `404`; zwróć z serwera MCP czytelny komunikat `nie znaleziono produktu o kodzie "SKU-999"` — mały model potrafi wtedy przeprosić użytkownika albo spróbować poprawnego kodu.
4. **Domyślnie tylko odczyt (*read-only*):** każde narzędzie mutujące stan (zapis do bazy, przelew, wysłanie maila) powinno być odseparowane od narzędzi odczytu i chronione twardą bramką uprawnień po stronie kodu aplikacji.

## 2. Pułapka małych modeli: zmyślone argumenty w równoległym Tool Calling

Zanim pokażemy finalny, działający kod, zatrzymaj się przy **prawdziwym błędzie**, który złapaliśmy na naszym lokalnym `Qwen3-4B-Q4_K_M` podczas pierwszego testu tej lekcji!

W pierwszej wersji wysłaliśmy pytanie: *„Sprawdź czy mamy na stanie 3 sztuki SKU-303 i policz łączną kwotę brutto z 23% VAT”*, nie wyłączając równoległych wywołań narzędzi. Co zrobił `Qwen3-4B` w pierwszym kroku? Zwrócił **dwa `tool_calls` naraz w tej samej turze**:

```text
[Krok 1 -> MCP tools/call] sprawdz_magazyn({"sku": "SKU-303"})
[Krok 1 <- MCP wynik]      {"cena_netto":410,"nazwa":"Stacja dokująca USB-C","sku":"SKU-303","sztuk":7}
[Krok 1 -> MCP tools/call] oblicz_brutto({"cena_netto": 100, "ilosc": 3, "vat_procent": 23})
[Krok 1 <- MCP wynik]      {"brutto_pln":"369.00","netto_pln":"300.00"}
```

Zauważyłeś, co się stało? Model nie znał jeszcze ceny netto z `sprawdz_magazyn`, ale ponieważ próbował wywołać oba narzędzia równolegle, **zmyślił `cena_netto: 100`**, policzył z tego `369,00 PLN` i bez zająknięcia napisał klientowi, że produkt kosztujący `410 PLN` netto za sztukę kosztuje w 3 sztukach `369,00 PLN` brutto!

**Lekcja produkcyjna dla SLM (1.5B–8B):** gdy wynik narzędzia B zależy od wyniku narzędzia A, **zawsze ustawiaj `"parallel_tool_calls": false`** w żądaniu do API oraz dodaj w prompcie systemowym jednoznaczny nakaz wywoływania narzędzi **krok po kroku, po jednym na turę**. Zobaczysz za chwilę, jak ta jedna zmiana całkowicie eliminuje błąd i daje dokładne `1 512,90 PLN`.

## 3. Lokalny serwer i host MCP w czystym Go (`03-tool-use-i-mcp`)

Nasz program w Go pełni dwie role (sterowane flagą `-serwer-mcp`):
- Uruchomiony z `-serwer-mcp` działa jako prawdziwy serwer **MCP JSON-RPC 2.0 na `stdio`**, obsługujący metody `initialize`, `tools/list` oraz `tools/call` dla dwóch deterministycznych narzędzi (`sprawdz_magazyn` i `oblicz_brutto`) z twardą walidacją argumentów i białą listą.
- Uruchomiony normalnie działa jako **Host MCP**: startuje sam siebie jako podproces `-serwer-mcp` z potokami `stdin`/`stdout`, pobiera schematy narzędzi przez `tools/list`, konwertuje je do formatu `tools` API OpenAI (`KonwertujNarzedziaNaOpenAI`) i prowadzi bezpieczną, maksymalnie 4-krokową pętlę z `llama-server`.

```go
// plik: 03-tool-use-i-mcp/main.go
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

// --- 1. Warstwa protokołu MCP (JSON-RPC 2.0 po stdio) ---

type zapytanieRPC struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type bladRPC struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type odpowiedzRPC struct {
	JSONRPC string   `json:"jsonrpc"`
	ID      int      `json:"id"`
	Result  any      `json:"result,omitempty"`
	Error   *bladRPC `json:"error,omitempty"`
}

// NarzedzieMCP opisuje pojedyncze narzędzie udostępniane przez serwer MCP.
type NarzedzieMCP struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// StanMagazynu to lokalna baza danych (tylko do odczytu) udostępniana przez serwer MCP.
var StanMagazynu = map[string]struct {
	Nazwa     string
	Sztuk     int
	CenaNetto float64
}{
	"SKU-101": {Nazwa: "Klawiatura mechaniczna PL", Sztuk: 14, CenaNetto: 320.00},
	"SKU-202": {Nazwa: "Monitor 27 cali 4K", Sztuk: 0, CenaNetto: 1450.00},
	"SKU-303": {Nazwa: "Stacja dokująca USB-C", Sztuk: 7, CenaNetto: 410.00},
}

// ObsluzZapytanieMCP przetwarza pojedyncze wywołanie JSON-RPC 2.0 serwera MCP.
func ObsluzZapytanieMCP(req zapytanieRPC) odpowiedzRPC {
	odp := odpowiedzRPC{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		odp.Result = map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "lokalny-magazyn-mcp", "version": "1.0.0"},
		}
	case "tools/list":
		odp.Result = map[string]any{
			"tools": []NarzedzieMCP{
				{
					Name:        "sprawdz_magazyn",
					Description: "Zwraca stan magazynowy i cenę netto produktu na podstawie kodu SKU (np. SKU-101, SKU-202, SKU-303).",
					InputSchema: map[string]any{
						"type":                 "object",
						"additionalProperties": false,
						"required":             []string{"sku"},
						"properties": map[string]any{
							"sku": map[string]any{"type": "string", "description": "Kod produktu, np. SKU-101"},
						},
					},
				},
				{
					Name:        "oblicz_brutto",
					Description: "Oblicza łączną kwotę brutto w PLN dla podanej ceny netto, liczby sztuk i stawki VAT (w procentach, np. 23).",
					InputSchema: map[string]any{
						"type":                 "object",
						"additionalProperties": false,
						"required":             []string{"cena_netto", "ilosc", "vat_procent"},
						"properties": map[string]any{
							"cena_netto":  map[string]any{"type": "number"},
							"ilosc":       map[string]any{"type": "integer"},
							"vat_procent": map[string]any{"type": "number"},
						},
					},
				},
			},
		}
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			odp.Error = &bladRPC{Code: -32602, Message: "niepoprawne parametry tools/call"}
			return odp
		}
		wynik, err := wykonajNarzedzie(p.Name, p.Arguments)
		if err != nil {
			odp.Result = map[string]any{
				"isError": true,
				"content": []map[string]string{{"type": "text", "text": err.Error()}},
			}
			return odp
		}
		odp.Result = map[string]any{
			"isError": false,
			"content": []map[string]string{{"type": "text", "text": wynik}},
		}
	default:
		odp.Error = &bladRPC{Code: -32601, Message: fmt.Sprintf("nieznana metoda MCP: %s", req.Method)}
	}
	return odp
}

func wykonajNarzedzie(nazwa string, argJSON json.RawMessage) (string, error) {
	switch nazwa {
	case "sprawdz_magazyn":
		var a struct {
			SKU string `json:"sku"`
		}
		if err := json.Unmarshal(argJSON, &a); err != nil {
			return "", fmt.Errorf("błąd argumentów sprawdz_magazyn: %w", err)
		}
		klucz := strings.ToUpper(strings.TrimSpace(a.SKU))
		pozycja, ok := StanMagazynu[klucz]
		if !ok {
			return "", fmt.Errorf("nie znaleziono produktu o kodzie %q", klucz)
		}
		b, err := json.Marshal(map[string]any{
			"sku":        klucz,
			"nazwa":      pozycja.Nazwa,
			"sztuk":      pozycja.Sztuk,
			"cena_netto": pozycja.CenaNetto,
		})
		return string(b), err
	case "oblicz_brutto":
		var a struct {
			CenaNetto  float64 `json:"cena_netto"`
			Ilosc      int     `json:"ilosc"`
			VatProcent float64 `json:"vat_procent"`
		}
		if err := json.Unmarshal(argJSON, &a); err != nil {
			return "", fmt.Errorf("błąd argumentów oblicz_brutto: %w", err)
		}
		if a.CenaNetto < 0 || a.Ilosc <= 0 || a.VatProcent < 0 || a.VatProcent > 100 {
			return "", fmt.Errorf("argumenty poza dozwolonym zakresem")
		}
		netto := a.CenaNetto * float64(a.Ilosc)
		brutto := netto * (1.0 + a.VatProcent/100.0)
		b, err := json.Marshal(map[string]any{
			"netto_pln":  fmt.Sprintf("%.2f", netto),
			"brutto_pln": fmt.Sprintf("%.2f", brutto),
		})
		return string(b), err
	default:
		return "", fmt.Errorf("narzędzie %q nie jest na białej liście serwera", nazwa)
	}
}

func uruchomSerwerMCP(in io.Reader, out io.Writer) error {
	skaner := bufio.NewScanner(in)
	skaner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	enc := json.NewEncoder(out)
	for skaner.Scan() {
		linia := strings.TrimSpace(skaner.Text())
		if linia == "" {
			continue
		}
		var req zapytanieRPC
		if err := json.Unmarshal([]byte(linia), &req); err != nil {
			if errEnc := enc.Encode(odpowiedzRPC{JSONRPC: "2.0", Error: &bladRPC{Code: -32700, Message: "błąd składni JSON"}}); errEnc != nil {
				return errEnc
			}
			continue
		}
		if req.Method == "notifications/initialized" {
			continue
		}
		if err := enc.Encode(ObsluzZapytanieMCP(req)); err != nil {
			return err
		}
	}
	return skaner.Err()
}

// --- 2. Klient/Host MCP w Go łączący serwer MCP z lokalnym llama-server ---

type klientMCP struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	skaner *bufio.Scanner
	nextID int
}

func startKlientMCP(ctx context.Context, sciezkaBinarki string) (*klientMCP, error) {
	cmd := exec.CommandContext(ctx, sciezkaBinarki, "-serwer-mcp")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	s := bufio.NewScanner(stdout)
	s.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	return &klientMCP{cmd: cmd, stdin: stdin, skaner: s, nextID: 1}, nil
}

func (k *klientMCP) wywolaj(metoda string, params any) (json.RawMessage, error) {
	var rawParams json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return nil, err
		}
		rawParams = b
	}
	req := zapytanieRPC{JSONRPC: "2.0", ID: k.nextID, Method: metoda, Params: rawParams}
	k.nextID++

	linia, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	if _, err := k.stdin.Write(append(linia, '\n')); err != nil {
		return nil, err
	}
	if !k.skaner.Scan() {
		if err := k.skaner.Err(); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("serwer MCP zamknął strumień wyjściowy")
	}
	var odp struct {
		Result json.RawMessage `json:"result"`
		Error  *bladRPC        `json:"error"`
	}
	if err := json.Unmarshal(k.skaner.Bytes(), &odp); err != nil {
		return nil, err
	}
	if odp.Error != nil {
		return nil, fmt.Errorf("błąd MCP (%d): %s", odp.Error.Code, odp.Error.Message)
	}
	return odp.Result, nil
}

func (k *klientMCP) zamknij() error {
	_ = k.stdin.Close()
	return k.cmd.Wait()
}

type wywolanieNarzedziaLLM struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type wiadomoscLLM struct {
	Role       string                  `json:"role"`
	Content    string                  `json:"content,omitempty"`
	ToolCallID string                  `json:"tool_call_id,omitempty"`
	ToolCalls  []wywolanieNarzedziaLLM `json:"tool_calls,omitempty"`
}

// KonwertujNarzedziaNaOpenAI przekłada definicje z MCP tools/list na format API /v1/chat/completions.
func KonwertujNarzedziaNaOpenAI(narzedzia []NarzedzieMCP) []map[string]any {
	wynik := make([]map[string]any, 0, len(narzedzia))
	for _, n := range narzedzia {
		wynik = append(wynik, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        n.Name,
				"description": n.Description,
				"parameters":  n.InputSchema,
			},
		})
	}
	return wynik
}

func wyslijDoLLM(ctx context.Context, klient *http.Client, url, model string, historia []wiadomoscLLM, narzedzia []map[string]any) (wiadomoscLLM, error) {
	cialo, err := json.Marshal(map[string]any{
		"model":                model,
		"messages":             historia,
		"tools":                narzedzia,
		"tool_choice":          "auto",
		"parallel_tool_calls":  false,
		"temperature":          0,
		"seed":                 42,
		"max_tokens":           256,
		"chat_template_kwargs": map[string]any{"enable_thinking": false},
	})
	if err != nil {
		return wiadomoscLLM{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return wiadomoscLLM{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := klient.Do(req)
	if err != nil {
		return wiadomoscLLM{}, err
	}
	defer resp.Body.Close()

	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return wiadomoscLLM{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return wiadomoscLLM{}, fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}
	var odp struct {
		Choices []struct {
			Message wiadomoscLLM `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(dane, &odp); err != nil {
		return wiadomoscLLM{}, err
	}
	if len(odp.Choices) == 0 {
		return wiadomoscLLM{}, fmt.Errorf("pusta lista choices")
	}
	return odp.Choices[0].Message, nil
}

func main() {
	trybSerwer := flag.Bool("serwer-mcp", false, "uruchamia proces w trybie serwera MCP na stdin/stdout")
	urlFlag := flag.String("url", "", "adres llama-server (domyślnie SLM_URL lub http://127.0.0.1:8080)")
	modelFlag := flag.String("model", "", "nazwa modelu")
	pytanieFlag := flag.String("pytanie", "Sprawdź czy mamy na stanie 3 sztuki SKU-303 i policz łączną kwotę brutto z 23% VAT.", "pytanie użytkownika")
	flag.Parse()

	if *trybSerwer {
		if err := uruchomSerwerMCP(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "błąd serwera MCP: %v\n", err)
			os.Exit(1)
		}
		return
	}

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

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	// Uruchamiamy ten sam program jako osobny proces serwera MCP po stdio.
	binarka, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "nie udało się ustalić ścieżki programu: %v\n", err)
		os.Exit(1)
	}
	mcp, err := startKlientMCP(ctx, binarka)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start serwera MCP nie powiódł się: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = mcp.zamknij() }()

	if _, err := mcp.wywolaj("initialize", map[string]any{"protocolVersion": "2024-11-05"}); err != nil {
		fmt.Fprintf(os.Stderr, "initialize MCP: %v\n", err)
		os.Exit(1)
	}
	rawTools, err := mcp.wywolaj("tools/list", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tools/list MCP: %v\n", err)
		os.Exit(1)
	}
	var lista struct {
		Tools []NarzedzieMCP `json:"tools"`
	}
	if err := json.Unmarshal(rawTools, &lista); err != nil {
		fmt.Fprintf(os.Stderr, "dekodowanie listy narzędzi MCP: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Połączono z serwerem MCP (stdio). Dostępne narzędzia (%d): ", len(lista.Tools))
	for i, t := range lista.Tools {
		if i > 0 {
			fmt.Print(", ")
		}
		fmt.Print(t.Name)
	}
	fmt.Println()

	narzedziaOpenAI := KonwertujNarzedziaNaOpenAI(lista.Tools)
	historia := []wiadomoscLLM{
		{Role: "system", Content: "Jesteś asystentem magazynu. Korzystaj z dostępnych narzędzi krok po kroku (po jednym narzędziu na turę) — najpierw sprawdź stan i cenę netto, a dopiero po otrzymaniu wyniku oblicz kwotę brutto. Nie zgaduj cen. Odpowiadaj zwięźle po polsku."},
		{Role: "user", Content: *pytanieFlag},
	}
	klientHTTP := &http.Client{Timeout: 60 * time.Second}

	// Maksymalnie 4 iteracje wywołań narzędzi — twardy bezpiecznik przeciw pętli nieskończonej!
	for krok := 1; krok <= 4; krok++ {
		odp, err := wyslijDoLLM(ctx, klientHTTP, url, model, historia, narzedziaOpenAI)
		if err != nil {
			fmt.Fprintf(os.Stderr, "krok %d (LLM): %v\n", krok, err)
			os.Exit(1)
		}
		historia = append(historia, odp)
		if len(odp.ToolCalls) == 0 {
			fmt.Printf("\nOdpowiedź końcowa (krok %d):\n%s\n", krok, strings.TrimSpace(odp.Content))
			return
		}
		for _, tc := range odp.ToolCalls {
			fmt.Printf("  [Krok %d -> MCP tools/call] %s(%s)\n", krok, tc.Function.Name, tc.Function.Arguments)
			var argRaw json.RawMessage = json.RawMessage(tc.Function.Arguments)
			rawWynik, err := mcp.wywolaj("tools/call", map[string]any{
				"name":      tc.Function.Name,
				"arguments": argRaw,
			})
			tekstWyniku := ""
			if err != nil {
				tekstWyniku = fmt.Sprintf(`{"blad": %q}`, err.Error())
			} else {
				var res struct {
					Content []struct {
						Text string `json:"text"`
					} `json:"content"`
				}
				if err := json.Unmarshal(rawWynik, &res); err == nil && len(res.Content) > 0 {
					tekstWyniku = res.Content[0].Text
				}
			}
			fmt.Printf("  [Krok %d <- MCP wynik]      %s\n", krok, tekstWyniku)
			historia = append(historia, wiadomoscLLM{
				Role:       "tool",
				ToolCallID: tc.ID,
				Content:    tekstWyniku,
			})
		}
	}
	fmt.Fprintln(os.Stderr, "przekroczono limit 4 kroków wywołań narzędzi")
	os.Exit(1)
}
```

## 4. Uruchomienie i rzeczywisty ślad protokołu (`Qwen3-4B-Q4_K_M`)

Z katalogu `04-inzynieria-wyjscia-i-bezpieczenstwo/code/03-tool-use-i-mcp/` (przy uruchomionym `llama-server` na porcie `8080`):

```console
go test -v ./... && go run . -url http://127.0.0.1:8080 -model Qwen/Qwen3-4B-GGUF:Q4_K_M
```

Rzeczywiste wyjście na Apple M4 Pro:

```text
Połączono z serwerem MCP (stdio). Dostępne narzędzia (2): sprawdz_magazyn, oblicz_brutto
  [Krok 1 -> MCP tools/call] sprawdz_magazyn({"sku": "SKU-303"})
  [Krok 1 <- MCP wynik]      {"cena_netto":410,"nazwa":"Stacja dokująca USB-C","sku":"SKU-303","sztuk":7}
  [Krok 2 -> MCP tools/call] oblicz_brutto({"cena_netto":410,"ilosc":3,"vat_procent":23})
  [Krok 2 <- MCP wynik]      {"brutto_pln":"1512.90","netto_pln":"1230.00"}

Odpowiedź końcowa (krok 3):
3 sztuki produktu SKU-303 (Stacja dokująca USB-C) kosztują 1230,00 PLN netto, co odpowiada 1512,90 PLN brutto z 23% VAT.
```

Zwróć uwagę na czystość tej pętli:
- **Krok 1:** model zapytał o stan `SKU-303` przez nasz serwer MCP po `stdio` i dostał prawdziwe `410 PLN` oraz `7` sztuk na stanie.
- **Krok 2:** dopiero po zobaczeniu `410` wywołał kalkulator `oblicz_brutto` i otrzymał bezbłędne `1 512,90 PLN`.
- **Krok 3:** nie potrzebował już narzędzi — złożył zwięzłą, prawdziwą odpowiedź po polsku.

> **W produkcji:** pamiętaj, że samo `llama-server 1.1.1` udostępnia również eksperymentalne flagi `--mcp-servers-config` oraz `--tools`, jednak w aplikacjach komercyjnych (backendy serwerowe, aplikacje desktopowe) **zdecydowanie bezpieczniej jest trzymać pętlę narzędzi i hosta MCP w twoim własnym kodzie aplikacji**. Dzięki temu masz pełne logowanie audytowe każdego `tools/call`, twarde limity liczby iteracji, kontrolę uprawnień (następna lekcja!) oraz brak ryzyka przypadkowego wystawienia wbudowanych narzędzi systemowych serwera.

## Ćwiczenia

1. **Test błędu produktu spoza magazynu i braków na stanie.** Uruchom program z flagą `-pytanie "Czy możemy od ręki wysłać 2 sztuki SKU-202 oraz 1 sztukę SKU-999?"`. Jak serwer MCP sygnalizuje brak kodu `SKU-999` (`isError: true`) i czy model poprawnie rozróżnia `0` sztuk na stanie (`SKU-202`) od nieistniejącego kodu (`SKU-999`)?
2. **Dodanie trzeciego narzędzia MCP (tylko do odczytu).** Dodaj w `ObsluzZapytanieMCP` i `wykonajNarzedzie` narzędzie `lista_dostepnych` (bez argumentów), które zwraca wszystkie pozycje ze `StanMagazynu` o `Sztuk > 0`. Dopisz dla niego test w `main_test.go` i sprawdź, czy host automatycznie wykryje je w `tools/list` bez żadnej zmiany w kliencie HTTP.
3. **Ręczne odpytanie serwera MCP z terminala.** Zbuduj binarkę (`go build -o /tmp/mcp_demo .`) i wyślij dwie ramki JSON-RPC 2.0 bezpośrednio na standardowe wejście serwera (`printf '{"jsonrpc":"2.0","id":1,"method":"initialize"}\n{"jsonrpc":"2.0","id":2,"method":"tools/list"}\n' | /tmp/mcp_demo -serwer-mcp | jq .`). Zobaczysz czysty transport `stdio`, z którego korzystają wszystkie współczesne klienty MCP.

<details><summary>Rozwiązania referencyjne</summary>

1. **Zachowanie na brakach:** dla `SKU-202` serwer zwraca `{"sztuk":0,...}` z `"isError": false`, a dla `SKU-999` zwraca komunikat `nie znaleziono produktu o kodzie "SKU-999"` z `"isError": true`. Dzięki temu model informuje użytkownika, że `SKU-202` jest wyprzedany (`0` sztuk), a kod `SKU-999` nie istnieje w katalogu.
2. **Rozszerzalność MCP:** dodanie `lista_dostepnych` wyłącznie po stronie serwera MCP (w `tools/list` i `wykonajNarzedzie`) natychmiast udostępnia je modelowi w Hoscie, bo Host nie ma zakodowanej na sztywno listy narzędzi — pobiera ją dynamicznie przez `tools/list` i mapuje przez `KonwertujNarzedziaNaOpenAI`.
3. **Transport `stdio`:** polecenie wypisuje dwie sformatowane odpowiedzi JSON-RPC 2.0 — pierwszą z `protocolVersion: "2024-11-05"` i `serverInfo`, a drugą z pełną tablicą `tools` i ich `inputSchema`.

</details>

## Ściągawka

| Element Tool Use / MCP | Dobra praktyka dla małych modeli (1.5B–8B) |
|---|---|
| Liczba narzędzi w jednym wywołaniu | Maksymalnie **3–7 prostych narzędzi** (większa liczba gubi mały model i zjada kontekst) |
| Kolejność zależnych narzędzi | Ustaw `"parallel_tool_calls": false` i opisz kolejność w prompcie systemowym |
| Transport lokalnego MCP | JSON-RPC 2.0 po `stdio` (`initialize` → `tools/list` → `tools/call`) |
| Bezpieczniki w Hoscie MCP | Twardy limit kroków (`<= 4`), timeout żądania (np. `context.WithTimeout` w Go), biała lista po stronie serwera MCP |

## Podsumowanie

1. **Tool Use** pozwala małym modelom korzystać z aktualnych danych i deterministycznych obliczeń aplikacji zamiast halucynować ceny i rachunki.
2. **MCP (Model Context Protocol)** standaryzuje komunikację z narzędziami przez JSON-RPC 2.0 (`stdio`), oddzielając kod serwera danych od kodu Hosta rozmawiającego z `llama-server`.
3. W naszym teście na `Qwen3-4B` równoległe wywołanie zależnych narzędzi spowodowało zmyślenie `cena_netto: 100` (`369,00 PLN`), a wymuszenie `"parallel_tool_calls": false` i wywołań krok po kroku dało bezbłędną ścieżkę `sprawdz_magazyn → oblicz_brutto → 1 512,90 PLN`.
4. Dając modelowi narzędzia, otwierasz jednak ryzyko **Prompt Injection** — w Lekcji 4 pokażemy prawdziwy atak na narzędzie przelewu i zbudujemy trzywarstwową obronę oraz lokalny **Privacy Proxy** dla danych PII.

<!-- nawigacja -->

---

**Poprzednia lekcja:** [2. Structured Outputs: JSON Schema i GBNF](02-structured-outputs-gbnf.md) · **Następna lekcja:** [4. Bezpieczeństwo SLM: Prompt Injection, Guardrails i lokalny Privacy Proxy (PII)](04-bezpieczenstwo-guardrails-pii.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
