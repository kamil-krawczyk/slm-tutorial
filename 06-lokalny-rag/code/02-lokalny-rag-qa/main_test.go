// plik: 02-lokalny-rag-qa/main_test.go
package main

import (
	"testing"
)

func TestWczytajMarkdowny(t *testing.T) {
	chunki, err := WczytajMarkdowny("baza_wiedzy")
	if err != nil {
		t.Fatalf("WczytajMarkdowny zwróciło błąd: %v", err)
	}
	if len(chunki) != 8 {
		t.Errorf("oczekiwano 8 akapitów z 4 plików .md, otrzymano %d", len(chunki))
	}
}

func TestZweryfikujCytowania(t *testing.T) {
	dozw := map[string]bool{"urlopy#1": true, "urlopy#2": true}
	znal, zle := ZweryfikujCytowania("Przysługuje 26 dni [urlopy#1] oraz 4 dni na żądanie [urlopy#2].", dozw)
	if len(znal) != 2 || len(zle) != 0 {
		t.Errorf("poprawne cytowania dały błąd: znal=%v zle=%v", znal, zle)
	}

	_, zle2 := ZweryfikujCytowania("Wg zmyślonego źródła [regulamin#99] przysługuje 50 dni.", dozw)
	if len(zle2) != 1 || zle2[0] != "regulamin#99" {
		t.Errorf("oczekiwano wykrycia zmyślonego cytowania regulamin#99, otrzymano: %v", zle2)
	}
}
