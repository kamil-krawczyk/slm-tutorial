// plik: sprawdz_srodowisko/main.go
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Profil opisuje budżet pamięci i domyślny model dla danego sprzętu.
type Profil struct {
	Nazwa           string
	BudzetRAMGiB    string
	DomyslnyModel   string
	MinimalnyRAMGiB float64
}

var profile = map[string]Profil{
	"neo": {
		Nazwa:           "neo",
		BudzetRAMGiB:    "3–4,5 GiB",
		DomyslnyModel:   "Qwen/Qwen3-4B-GGUF (Q4_K_M)",
		MinimalnyRAMGiB: 8,
	},
	"pro": {
		Nazwa:           "pro",
		BudzetRAMGiB:    "32–36 GiB",
		DomyslnyModel:   "Qwen/Qwen3-14B-GGUF (Q4_K_M)",
		MinimalnyRAMGiB: 24,
	},
}

// Konfiguracja trzyma aktywne ustawienia po odczycie zmiennych środowiskowych.
type Konfiguracja struct {
	Profil Profil
	Model  string
}

// WczytajKonfiguracje odczytuje SLM_PROFILE (domyślnie "neo") i opcjonalne SLM_MODEL.
func WczytajKonfiguracje(pobierz func(string) string) (Konfiguracja, error) {
	nazwa := strings.ToLower(strings.TrimSpace(pobierz("SLM_PROFILE")))
	if nazwa == "" {
		nazwa = "neo"
	}
	p, ok := profile[nazwa]
	if !ok {
		return Konfiguracja{}, fmt.Errorf("nieznany SLM_PROFILE=%q (dozwolone: neo, pro)", nazwa)
	}
	model := strings.TrimSpace(pobierz("SLM_MODEL"))
	if model == "" {
		model = p.DomyslnyModel
	}
	return Konfiguracja{Profil: p, Model: model}, nil
}

// CzyRAMWystarczy sprawdza, czy wykryty RAM spełnia próg wybranego profilu.
func CzyRAMWystarczy(wykrytyGiB float64, p Profil) bool {
	if wykrytyGiB <= 0 {
		return true // brak odczytu z systemu nie blokuje uruchomienia
	}
	return wykrytyGiB+0.5 >= p.MinimalnyRAMGiB
}

func wykryjRAMGiB() (float64, error) {
	if runtime.GOOS != "darwin" {
		return 0, fmt.Errorf("automatyczny odczyt RAM zaimplementowany tylko dla macOS")
	}
	out, err := exec.Command("sysctl", "-n", "hw.memsize").Output()
	if err != nil {
		return 0, err
	}
	bajty, err := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return 0, err
	}
	return float64(bajty) / (1024 * 1024 * 1024), nil
}

func sprawdzNarzedzia(nazwy []string) {
	fmt.Println("Narzędzia w PATH:")
	for _, nazwa := range nazwy {
		sciezka, err := exec.LookPath(nazwa)
		if err != nil {
			fmt.Printf("  %-14s brak\n", nazwa)
			continue
		}
		fmt.Printf("  %-14s %s\n", nazwa, sciezka)
	}
}

func sprawdzCache() {
	dom, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "nie udało się ustalić katalogu domowego: %v\n", err)
		return
	}
	katalogi := []string{
		filepath.Join(dom, ".cache", "huggingface"),
		filepath.Join(dom, ".ollama"),
	}
	if runtime.GOOS == "darwin" {
		katalogi = append(katalogi, filepath.Join(dom, "Library", "Caches", "llama.cpp"))
	}
	fmt.Println("Katalogi cache wag:")
	for _, k := range katalogi {
		info, err := os.Stat(k)
		if err != nil {
			fmt.Printf("  %-44s (jeszcze nie istnieje — powstanie przy pierwszym pobraniu)\n", k)
			continue
		}
		if info.IsDir() {
			fmt.Printf("  %-44s OK\n", k)
		}
	}
}

func main() {
	konf, err := WczytajKonfiguracje(os.Getenv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "błąd konfiguracji: %v\n", err)
		os.Exit(1)
	}

	ramGiB, ramErr := wykryjRAMGiB()
	fmt.Printf("System:  %s/%s\n", runtime.GOOS, runtime.GOARCH)
	if ramErr == nil {
		fmt.Printf("RAM:     %.1f GiB\n", ramGiB)
	} else {
		fmt.Printf("RAM:     nieznany (%v)\n", ramErr)
	}
	fmt.Printf("Profil:  %s (budżet na model: %s)\n", konf.Profil.Nazwa, konf.Profil.BudzetRAMGiB)
	fmt.Printf("Model:   %s\n", konf.Model)

	if ramErr == nil && !CzyRAMWystarczy(ramGiB, konf.Profil) {
		fmt.Fprintf(os.Stderr,
			"UWAGA: profil %q wymaga ok. %.0f GiB RAM, a system ma %.1f GiB — rozważ SLM_PROFILE=neo\n",
			konf.Profil.Nazwa, konf.Profil.MinimalnyRAMGiB, ramGiB)
	}

	fmt.Println()
	sprawdzNarzedzia([]string{
		"nix", "go", "uv", "python3", "llama-cli", "llama-server",
		"ollama", "ffmpeg", "sqlite3", "jq", "dart", "flutter",
	})
	fmt.Println()
	sprawdzCache()
}
