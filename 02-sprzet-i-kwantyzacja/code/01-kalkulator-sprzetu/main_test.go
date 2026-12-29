// plik: 01-kalkulator-sprzetu/main_test.go
package main

import (
	"math"
	"testing"
)

func TestWczytajProfil(t *testing.T) {
	s, err := WczytajProfil(func(string) string { return "" })
	if err != nil {
		t.Fatalf("domyślny profil zwrócił błąd: %v", err)
	}
	if s.RAMGiB != 8.0 {
		t.Errorf("domyślny profil powinien mieć 8 GiB, ma %.1f", s.RAMGiB)
	}
	if _, err := WczytajProfil(func(string) string { return "serwer" }); err == nil {
		t.Errorf("oczekiwano błędu dla nieznanego profilu")
	}
}

func TestSzacujPamiecIPrzepustowosc(t *testing.T) {
	pro := profileSprzetu["pro"]
	neo := profileSprzetu["neo"]

	// Qwen3-4B Q4_K_M: rzeczywisty plik ma 2.32 GiB, KV przy ctx=2048 FP16 = 0.28125 GiB (288 MiB).
	q4 := katalogModeli[1]
	r4, err := Szacuj(pro, q4, 2048, 1, 2.0, 0.30)
	if err != nil {
		t.Fatalf("Szacuj dla Qwen3-4B zwrócił błąd: %v", err)
	}
	if math.Abs(r4.WagiGiB-2.32) > 0.05 {
		t.Errorf("WagiGiB Qwen3-4B = %.2f, oczekiwano ok. 2.32", r4.WagiGiB)
	}
	if math.Abs(r4.KVCacheGiB-288.0/1024.0) > 1e-6 {
		t.Errorf("KVCacheGiB = %.5f, oczekiwano %.5f", r4.KVCacheGiB, 288.0/1024.0)
	}
	if r4.MaxTeorTPS < 107.0 || r4.MaxTeorTPS > 113.0 {
		t.Errorf("MaxTeorTPS Qwen3-4B na M4 Pro (273 GB/s) = %.1f, oczekiwano ok. 110 tok/s", r4.MaxTeorTPS)
	}
	if r4.SzacowaneTPS >= r4.MaxTeorTPS {
		t.Errorf("szacowane tok/s (%.1f) musi być mniejsze niż sufit fizyczny (%.1f)", r4.SzacowaneTPS, r4.MaxTeorTPS)
	}

	// Qwen3-14B nie mieści się na NEO (8 GiB), ale mieści się na PRO (48 GiB).
	q14 := katalogModeli[4]
	r14Neo, err := Szacuj(neo, q14, 4096, 1, 2.0, 0.30)
	if err != nil {
		t.Fatalf("błąd dla Qwen3-14B na NEO: %v", err)
	}
	if r14Neo.MiesciSie {
		t.Errorf("Qwen3-14B (%.2f GiB) nie powinien mieścić się na profilu NEO", r14Neo.RazemGiB)
	}
	r14Pro, err := Szacuj(pro, q14, 4096, 1, 2.0, 0.30)
	if err != nil {
		t.Fatalf("błąd dla Qwen3-14B na PRO: %v", err)
	}
	if !r14Pro.MiesciSie {
		t.Errorf("Qwen3-14B (%.2f GiB) powinien mieścić się na profilu PRO", r14Pro.RazemGiB)
	}

	// Qwen3-4B z oknem 32768 w FP16 przekracza budżet NEO.
	r4DuzeOkno, err := Szacuj(neo, q4, 32768, 1, 2.0, 0.30)
	if err != nil {
		t.Fatalf("błąd dla dużego okna: %v", err)
	}
	if r4DuzeOkno.MiesciSie {
		t.Errorf("Qwen3-4B z ctx=32768 (%.2f GiB) nie powinien mieścić się w budżecie NEO", r4DuzeOkno.RazemGiB)
	}

	if _, err := Szacuj(neo, q4, 0, 1, 2.0, 0.30); err == nil {
		t.Errorf("oczekiwano błędu dla ctx=0")
	}
}
