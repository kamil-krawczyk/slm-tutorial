// plik: 01-kalkulator-sprzetu/main.go
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
)

const (
	bajtyNaGiB = 1024.0 * 1024.0 * 1024.0
	gibNaGB    = bajtyNaGiB / 1_000_000_000.0 // 1 GiB = 1.073741824 GB (dziesiętne)
)

// SpecSprzetu opisuje budżet pamięci i przepustowość pamięci (GB/s) maszyny.
type SpecSprzetu struct {
	Nazwa            string
	RAMGiB           float64
	BezpiecznyBudzet float64 // bezpieczny limit na model + KV + narzut (GiB)
	PrzepustowoscGBs float64 // katalogowa przepustowość pamięci (GB/s)
	Sprawnosc        float64 // typowy ułamek przepustowości osiągany przy generowaniu (0.70–0.85)
}

// SpecModelu opisuje rozmiar wag i architekturę KV Cache modelu.
type SpecModelu struct {
	Nazwa         string
	ParametryMld  float64 // dokładna liczba parametrów w miliardach (np. 4.02 dla Qwen3-4B)
	BityNaWage    float64 // efektywne bity/parametr (np. 4.95 dla Q4_K_M, 8.5 dla Q8_0)
	Warstwy       int
	GlowiceKV     int
	WymiarGlowicy int
}

// Raport zawiera wyliczony budżet pamięci oraz prognozę szybkości generowania.
type Raport struct {
	WagiGiB       float64
	KVCacheGiB    float64
	NarzutGiB     float64
	RazemGiB      float64
	MiesciSie     bool
	MaxTeorTPS    float64 // twardy sufit fizyczny: bandwidth / rozmiar_wag_GB
	SzacowaneTPS  float64 // realistyczna prognoza: MaxTeorTPS * Sprawnosc
}

var profileSprzetu = map[string]SpecSprzetu{
	"neo": {
		Nazwa:            "Profil NEO (8 GiB RAM, szac. 60 GB/s)",
		RAMGiB:           8.0,
		BezpiecznyBudzet: 4.5,
		PrzepustowoscGBs: 60.0,
		Sprawnosc:        0.75,
	},
	"pro": {
		Nazwa:            "Profil PRO (MacBook Pro M4 Pro 48 GiB, 273 GB/s)",
		RAMGiB:           48.0,
		BezpiecznyBudzet: 36.0,
		PrzepustowoscGBs: 273.0,
		Sprawnosc:        0.78,
	},
}

var katalogModeli = []SpecModelu{
	{Nazwa: "Bielik-1.5B (Q8_0)", ParametryMld: 1.60, BityNaWage: 8.50, Warstwy: 32, GlowiceKV: 2, WymiarGlowicy: 128},
	{Nazwa: "Qwen3-4B (Q4_K_M)", ParametryMld: 4.02, BityNaWage: 4.95, Warstwy: 36, GlowiceKV: 8, WymiarGlowicy: 128},
	{Nazwa: "Qwen3-4B (Q8_0)", ParametryMld: 4.02, BityNaWage: 8.70, Warstwy: 36, GlowiceKV: 8, WymiarGlowicy: 128},
	{Nazwa: "Qwen3-8B (Q8_0)", ParametryMld: 8.19, BityNaWage: 8.70, Warstwy: 36, GlowiceKV: 8, WymiarGlowicy: 128},
	{Nazwa: "Qwen3-14B (Q4_K_M)", ParametryMld: 14.77, BityNaWage: 4.87, Warstwy: 40, GlowiceKV: 8, WymiarGlowicy: 128},
	{Nazwa: "Qwen3-32B (Q4_K_M)", ParametryMld: 32.76, BityNaWage: 4.94, Warstwy: 64, GlowiceKV: 8, WymiarGlowicy: 128},
}

// WczytajProfil odczytuje SLM_PROFILE (domyślnie "neo").
func WczytajProfil(pobierz func(string) string) (SpecSprzetu, error) {
	nazwa := strings.ToLower(strings.TrimSpace(pobierz("SLM_PROFILE")))
	if nazwa == "" {
		nazwa = "neo"
	}
	s, ok := profileSprzetu[nazwa]
	if !ok {
		return SpecSprzetu{}, fmt.Errorf("nieznany SLM_PROFILE=%q (dozwolone: neo, pro)", nazwa)
	}
	return s, nil
}

// Szacuj wylicza pełne zapotrzebowanie na pamięć (wagi + KV Cache + narzut silnika)
// oraz górny limit szybkości generowania wynikający z przepustowości pamięci.
func Szacuj(sprzet SpecSprzetu, model SpecModelu, ctx, sloty int, bajtyKV, narzutGiB float64) (Raport, error) {
	if model.ParametryMld <= 0 || model.BityNaWage <= 0 || ctx <= 0 || sloty <= 0 || bajtyKV <= 0 {
		return Raport{}, fmt.Errorf("parametry modelu, kontekstu i slotów muszą być dodatnie")
	}
	if sprzet.PrzepustowoscGBs <= 0 || sprzet.Sprawnosc <= 0 || sprzet.Sprawnosc > 1.0 {
		return Raport{}, fmt.Errorf("niepoprawne parametry przepustowości lub sprawności sprzętu")
	}

	wagiBajty := model.ParametryMld * 1_000_000_000.0 * (model.BityNaWage / 8.0)
	wagiGiB := wagiBajty / bajtyNaGiB

	kvBajty := 2.0 * float64(model.Warstwy) * float64(model.GlowiceKV) * float64(model.WymiarGlowicy) * bajtyKV * float64(ctx) * float64(sloty)
	kvGiB := kvBajty / bajtyNaGiB

	razemGiB := wagiGiB + kvGiB + narzutGiB
	wagiGB := wagiGiB * gibNaGB
	maxTPS := sprzet.PrzepustowoscGBs / wagiGB

	return Raport{
		WagiGiB:      wagiGiB,
		KVCacheGiB:   kvGiB,
		NarzutGiB:    narzutGiB,
		RazemGiB:     razemGiB,
		MiesciSie:    razemGiB <= sprzet.BezpiecznyBudzet,
		MaxTeorTPS:   maxTPS,
		SzacowaneTPS: maxTPS * sprzet.Sprawnosc,
	}, nil
}

func main() {
	ctx := flag.Int("ctx", 4096, "długość okna kontekstowego (w tokenach)")
	sloty := flag.Int("sloty", 1, "liczba równoległych slotów KV")
	kvTyp := flag.String("kv", "fp16", "precyzja KV Cache: fp16 (2 B) | q8 (1.0625 B)")
	narzut := flag.Float64("narzut", 0.30, "narzut silnika i buforów obliczeniowych (GiB)")
	bw := flag.Float64("bw", 0, "opcjonalne nadpisanie przepustowości pamięci (GB/s)")
	budzet := flag.Float64("budzet", 0, "opcjonalne nadpisanie bezpiecznego budżetu RAM/VRAM (GiB)")
	flag.Parse()

	sprzet, err := WczytajProfil(os.Getenv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "błąd konfiguracji: %v\n", err)
		os.Exit(1)
	}
	if *bw > 0 {
		sprzet.PrzepustowoscGBs = *bw
	}
	if *budzet > 0 {
		sprzet.BezpiecznyBudzet = *budzet
	}

	var bajtyKV float64
	switch strings.ToLower(*kvTyp) {
	case "fp16":
		bajtyKV = 2.0
	case "q8":
		bajtyKV = 34.0 / 32.0 // 32 bajty danych + 2-bajtowa skala FP16
	default:
		fmt.Fprintf(os.Stderr, "nieznany typ KV %q (dozwolone: fp16, q8)\n", *kvTyp)
		os.Exit(1)
	}

	fmt.Printf("%s | budżet: %.1f GiB | bw: %.0f GB/s | ctx=%d, sloty=%d, KV=%s\n\n",
		sprzet.Nazwa, sprzet.BezpiecznyBudzet, sprzet.PrzepustowoscGBs, *ctx, *sloty, *kvTyp)
	fmt.Printf("%-20s %8s %8s %8s %7s %9s %9s\n",
		"Model", "Wagi", "KV", "Razem", "Mieści?", "Max t/s", "Szac t/s")

	for _, m := range katalogModeli {
		r, err := Szacuj(sprzet, m, *ctx, *sloty, bajtyKV, *narzut)
		if err != nil {
			fmt.Fprintf(os.Stderr, "błąd obliczeń dla %s: %v\n", m.Nazwa, err)
			os.Exit(1)
		}
		status := "TAK"
		if !r.MiesciSie {
			status = "NIE"
		}
		fmt.Printf("%-20s %6.2f G %6.2f G %6.2f G %7s %9.1f %9.1f\n",
			m.Nazwa, r.WagiGiB, r.KVCacheGiB, r.RazemGiB, status, r.MaxTeorTPS, r.SzacowaneTPS)
	}
}
