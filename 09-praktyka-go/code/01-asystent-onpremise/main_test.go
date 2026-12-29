// plik: 01-asystent-onpremise/main_test.go
package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestIndeksDokumentow(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "zasady.md"), []byte("# Tytuł\n\nDieta krajowa wynosi 45 PLN.\n\nBlokada ekranu po 5 minutach."), 0o644); err != nil {
		t.Fatal(err)
	}
	idx := &IndeksDokumentow{}
	n, err := idx.ZaindeksujKatalog(dir)
	if err != nil || n != 2 {
		t.Fatalf("oczekiwano 2 fragmentów, otrzymano n=%d err=%v", n, err)
	}
	traf := idx.Szukaj("ile wynosi dieta", 1)
	if len(traf) != 1 || traf[0].ID != "zasady#1" {
		t.Errorf("nieoczekiwane trafienie: %+v", traf)
	}
}

func TestPulaInferencjiBackpressure(t *testing.T) {
	// 1 worker, pojemność kolejki 2 — wysyłamy 1 blokujące zadanie + 2 w kolejce + 1 nadmiarowe.
	odblokuj := make(chan struct{})
	startWorkera := make(chan struct{})
	var raz sync.Once

	pula := NowaPulaInferencji(1, 2, func(ctx context.Context, pyt string, zr []FragmentDok) (string, error) {
		raz.Do(func() { close(startWorkera) })
		<-odblokuj
		return "ok:" + pyt, nil
	})
	defer func() {
		close(odblokuj)
		pula.Zamknij()
	}()

	// Zajmujemy jedynego workera
	go func() {
		if _, err := pula.Zlec(context.Background(), "z1", nil); err != nil {
			t.Errorf("z1 zwróciło błąd: %v", err)
		}
	}()
	<-startWorkera

	// Zapełniamy 2 miejsca w buforze kolejki
	go func() {
		if _, err := pula.Zlec(context.Background(), "z2", nil); err != nil {
			t.Errorf("z2 zwróciło błąd: %v", err)
		}
	}()
	go func() {
		if _, err := pula.Zlec(context.Background(), "z3", nil); err != nil {
			t.Errorf("z3 zwróciło błąd: %v", err)
		}
	}()
	time.Sleep(30 * time.Millisecond)

	// Czwarte zadanie musi zostać odrzucone natychmiast z ErrKolejkaPelna (HTTP 429)
	_, err := pula.Zlec(context.Background(), "z4-nadmiar", nil)
	if !errors.Is(err, ErrKolejkaPelna) {
		t.Errorf("oczekiwano ErrKolejkaPelna przy pełnej kolejce, otrzymano: %v", err)
	}
}
