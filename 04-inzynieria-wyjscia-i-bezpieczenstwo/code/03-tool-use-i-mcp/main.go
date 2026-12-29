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
