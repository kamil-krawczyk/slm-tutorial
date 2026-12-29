// plik: 03-tool-use-i-mcp/main_test.go
package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestObsluzZapytanieMCP(t *testing.T) {
	// 1. Inicjalizacja i lista narzędzi
	odpList := ObsluzZapytanieMCP(zapytanieRPC{JSONRPC: "2.0", ID: 1, Method: "tools/list"})
	if odpList.Error != nil {
		t.Fatalf("tools/list zwróciło błąd: %+v", odpList.Error)
	}

	// 2. Poprawne wywołanie sprawdz_magazyn
	odpMag := ObsluzZapytanieMCP(zapytanieRPC{
		JSONRPC: "2.0",
		ID:      2,
		Method:  "tools/call",
		Params:  json.RawMessage(`{"name":"sprawdz_magazyn","arguments":{"sku":"SKU-303"}}`),
	})
	b, err := json.Marshal(odpMag.Result)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "410") || !strings.Contains(string(b), `"isError":false`) {
		t.Errorf("nieoczekiwany wynik sprawdz_magazyn: %s", string(b))
	}

	// 3. Poprawne wywołanie oblicz_brutto: 3 * 410 * 1.23 = 1512.90
	odpBrutto := ObsluzZapytanieMCP(zapytanieRPC{
		JSONRPC: "2.0",
		ID:      3,
		Method:  "tools/call",
		Params:  json.RawMessage(`{"name":"oblicz_brutto","arguments":{"cena_netto":410,"ilosc":3,"vat_procent":23}}`),
	})
	b2, err := json.Marshal(odpBrutto.Result)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b2), "1512.90") {
		t.Errorf("oczekiwano 1512.90 w wyniku oblicz_brutto, otrzymano: %s", string(b2))
	}

	// 4. Odrzucenie narzędzia spoza białej listy
	odpZle := ObsluzZapytanieMCP(zapytanieRPC{
		JSONRPC: "2.0",
		ID:      4,
		Method:  "tools/call",
		Params:  json.RawMessage(`{"name":"usun_baze","arguments":{}}`),
	})
	b3, err := json.Marshal(odpZle.Result)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b3), `"isError":true`) {
		t.Errorf("nieznane narzędzie powinno zwrócić isError:true, otrzymano: %s", string(b3))
	}
}

func TestUruchomSerwerMCPStdio(t *testing.T) {
	wejscie := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}` + "\n")
	var wyjscie bytes.Buffer
	if err := uruchomSerwerMCP(wejscie, &wyjscie); err != nil {
		t.Fatalf("uruchomSerwerMCP zwróciło błąd: %v", err)
	}
	linie := strings.Split(strings.TrimSpace(wyjscie.String()), "\n")
	if len(linie) != 2 || !strings.Contains(linie[1], "sprawdz_magazyn") {
		t.Errorf("nieoczekiwane wyjście stdio serwera MCP: %s", wyjscie.String())
	}
}
