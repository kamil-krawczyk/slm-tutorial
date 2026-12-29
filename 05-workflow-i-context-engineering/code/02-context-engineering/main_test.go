// plik: 02-context-engineering/main_test.go
package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestMagazynFaktowSQLite(t *testing.T) {
	sciezka := filepath.Join(t.TempDir(), "test.db")
	m := &MagazynFaktowSQLite{SciezkaDB: sciezka}
	ctx := context.Background()

	if err := m.Inicjalizuj(ctx); err != nil {
		t.Fatalf("Inicjalizuj nie powiodło się: %v", err)
	}
	if err := m.ZapiszFakt(ctx, "imie", "Marek"); err != nil {
		t.Fatalf("ZapiszFakt: %v", err)
	}
	if err := m.ZapiszFakt(ctx, "ram", "8 GB"); err != nil {
		t.Fatalf("ZapiszFakt: %v", err)
	}
	// Aktualizacja istniejącego klucza (UPSERT)
	if err := m.ZapiszFakt(ctx, "ram", "48 GB"); err != nil {
		t.Fatalf("aktualizacja faktu: %v", err)
	}

	fakty, err := m.PobierzFakty(ctx)
	if err != nil {
		t.Fatalf("PobierzFakty: %v", err)
	}
	if fakty["imie"] != "Marek" || fakty["ram"] != "48 GB" {
		t.Errorf("nieoczekiwane fakty z SQLite: %+v", fakty)
	}
}

func TestZarzadcaKontekstuBudzet(t *testing.T) {
	z := &ZarzadcaKontekstu{
		BudzetWejscia: 120,
		OstatnieTury:  6,
		Streszczenie:  "Rozmowa o kwantyzacji.",
		Historia: []Wiadomosc{
			{Role: "user", Content: strings.Repeat("Bardzo długi tekst pierwszej wiadomości ", 10)},
			{Role: "assistant", Content: strings.Repeat("Bardzo długa odpowiedź asystenta ", 10)},
			{Role: "user", Content: "Krótkie pytanie."},
		},
	}

	prompt := z.ZbudujPrompt("System.", map[string]string{"imie": "Marek"}, "Nowe pytanie")
	if len(prompt) >= 5 {
		t.Errorf("zarządca powinien przyciąć najstarsze długie wiadomości przekraczające budżet, otrzymano %d wiadomości", len(prompt))
	}
	if !strings.Contains(prompt[0].Content, "imie: Marek") || !strings.Contains(prompt[0].Content, "Streszczenie") {
		t.Errorf("prompt systemowy zgubił fakty lub streszczenie: %s", prompt[0].Content)
	}
}
