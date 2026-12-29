// plik: 01-indeks-hybrydowy/main_test.go
package main

import (
	"math"
	"strings"
	"testing"
)

func TestPodzielNaChunki(t *testing.T) {
	tekst := strings.Repeat("To jest przykładowe zdanie dokumentu firmowego. ", 15)
	chunki := PodzielNaChunki("dok.md", tekst, 200, 40)
	if len(chunki) < 3 {
		t.Fatalf("oczekiwano co najmniej 3 chunków, otrzymano %d", len(chunki))
	}
	if chunki[0].ID != "dok.md#1" {
		t.Errorf("nieoczekiwane ID pierwszego chunku: %s", chunki[0].ID)
	}
}

func TestSzukajBM25IRRF(t *testing.T) {
	fragi := []Fragment{
		{ID: "A", Tresc: "Błąd ERR-4092 dotyczy puli połączeń PostgreSQL."},
		{ID: "B", Tresc: "Urlop wypoczynkowy wynosi 26 dni."},
	}
	bm := SzukajBM25("kod ERR-4092", fragi)
	if len(bm) != 2 || bm[0].ID != "A" || bm[0].Wynik <= 0 {
		t.Fatalf("BM25 powinien wskazać dokument A na 1. miejscu: %+v", bm)
	}

	wek := []WynikRankingu{{ID: "B", Wynik: 0.55}, {ID: "A", Wynik: 0.50}}
	rrf := PolaczRRF(bm, wek, 60)
	if rrf[0].ID != "A" || rrf[0].Wynik <= rrf[1].Wynik {
		t.Errorf("RRF powinien dać dokumentowi A ściśle wyższy wynik (1. w BM25, 2. w wektorach) niż B (0 w BM25): %+v", rrf)
	}
}

func TestPodobienstwoKosinusowe(t *testing.T) {
	if cos := PodobienstwoKosinusowe([]float64{1, 0}, []float64{1, 0}); math.Abs(cos-1.0) > 1e-9 {
		t.Errorf("oczekiwano 1.0, otrzymano %v", cos)
	}
	if cos := PodobienstwoKosinusowe([]float64{1, 0}, []float64{0, 1}); math.Abs(cos) > 1e-9 {
		t.Errorf("oczekiwano 0.0, otrzymano %v", cos)
	}
}
