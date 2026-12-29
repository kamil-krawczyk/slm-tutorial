---
id: "01"
title: "Matematyka pamięci, przepustowość RAM, TTFT i tok/s"
difficulty: "beginner"
section: "02-sprzet-i-kwantyzacja"
prerequisites:
  - "01-fundamenty-teoretyczne/03-sampling-generowanie-tekstu.md"
---

# 1. Matematyka pamięci, przepustowość RAM, TTFT i `tok/s`

## Informacje o module

- **Poziom trudności:** beginner
- **Wymagania wstępne:** [Moduł 1: Fundamenty teoretyczne SLM](../01-fundamenty-teoretyczne/README.md) (szczególnie pojęcie wag modelu, tokenów i KV Cache) oraz podstawy Go. Znajomość architektury GPU nie jest potrzebna.
- **Cele nauki:**
  1. Policzyć przed pobraniem modelu pełne zapotrzebowanie na pamięć RAM/VRAM: wagi + KV Cache + narzut silnika.
  2. Wyjaśnić, dlaczego generowanie odpowiedzi jest ograniczone przepustowością pamięci (*memory bandwidth*), a przetwarzanie promptu mocą obliczeniową.
  3. Oszacować górny fizyczny limit szybkości (`tok/s`) dla dowolnej pary model–sprzęt i porównać go z prawdziwym pomiarem `llama-bench`.
  4. Rozróżniać metryki **TTFT** (*Time To First Token*) i **`tok/s`** oraz wyliczać z nich łączny czas oczekiwania użytkownika.

---

Zanim kupisz serwer on-premise dla klienta, obiecasz w ofercie, że aplikacja będzie działać na laptopach z 8 GB RAM, albo zaczniesz pobierać 19-gigabajtowy model, powinieneś umieć w trzydzieści sekund odpowiedzieć na dwa pytania: **czy ten model zmieści się w pamięci bez zrzucania na dysk** oraz **z jaką mniej więcej prędkością będzie odpowiadał**.

W świecie małych modeli lokalnych nie trzeba zgadywać ani polegać na marketingowych wykresach. Oba pytania rządzą się prostą fizyką: liczbą bajtów w pamięci i przepustowością magistrali łączącej pamięć z procesorem graficznym. W tej lekcji wyprowadzisz oba wzory, zbudujesz kalkulator sprzętowy w Go obsługujący profile `neo` i `pro`, a potem zestawisz jego prognozy z prawdziwymi pomiarami `llama-bench` oraz zużyciem RAM (RSS) trzech modeli, które masz już w cache z Modułu 1.

Wszystkie polecenia wykonujesz w katalogu `slm-tutorial/02-sprzet-i-kwantyzacja/` wewnątrz `nix-shell`.

## 1. Matematyka pamięci (RAM / VRAM)

Kiedy ładujesz model lokalnie, całkowita pamięć zajęta przez proces serwera składa się z trzech części:

$$\text{Pamięć} = \text{Wagi modelu} + \text{KV Cache} + \text{Narzut silnika}$$

### Składnik 1: wagi modelu i kwantyzacja

Jeśli model ma $P$ miliardów parametrów, a każdy parametr zajmuje średnio $b$ bitów, to rozmiar samych wag wynosi:

$$\text{Wagi [GB]} = P \times \frac{b}{8}, \qquad \text{Wagi [GiB]} = \frac{\text{Wagi [GB]}}{1{,}07374}$$

Zwróć uwagę na dwa szczegóły, które regularnie mylą programistów:

1. **Jednostki GB kontra GiB:** producenci sprzętu i dysków podają przepustowość oraz pojemność w gigabajtach dziesiętnych ($1\text{ GB} = 10^9\text{ B}$), a system operacyjny i `llama-bench` pokazują pamięć w gibibajtach binarnych ($1\text{ GiB} = 2^{30}\text{ B} = 1{,}07374\text{ GB}$). Różnica to ponad 7% — przy 32-miliardowym modelu robi ponad gigabajt rozbieżności.
2. **Efektywna liczba bitów na parametr:** kwantyzacja `Q4_K_M` nie zajmuje dokładnie `4,0` bita na wagę, tylko około **`4,85`–`5,0` bita**, bo w pliku leżą jeszcze współczynniki skali dla bloków wag, a najbardziej wrażliwe warstwy (tablica embeddingów i warstwa wyjściowa) często pozostają w wyższej precyzji (np. `Q6_K`). Podobnie `Q8_0` to nie `8,0`, lecz ok. **`8,5`–`8,7` bita**.

Policzmy to ręcznie dla `Qwen3-4B-Q4_K_M`, który według metadanych GGUF ma dokładnie `4,02` miliarda parametrów:
- $\text{Wagi [GB]} = 4{,}02 \times \frac{4{,}95}{8} \approx \mathbf{2{,}49\text{ GB}}$
- $\text{Wagi [GiB]} = \frac{2{,}49}{1{,}07374} \approx \mathbf{2{,}32\text{ GiB}}$ — dokładnie tyle, ile pokazał `llama-bench` (`2.32 GiB`).

### Składnik 2: KV Cache

Wzór wyprowadziłeś w [lekcji 2 Modułu 1](../01-fundamenty-teoretyczne/02-transformer-tokeny-kv-cache.md):

$$\text{KV Cache [B]} = 2 \times \text{warstwy} \times \text{głowice KV} \times \text{wymiar głowicy} \times \text{bajty KV} \times \text{kontekst} \times \text{sloty}$$

Dla `Qwen3-4B` przy oknie `4 096` tokenów, 1 slocie i domyślnym FP16 (`2 B`):
$2 \times 36 \times 8 \times 128 \times 2 \times 4096 = 603\thinspace 979\thinspace 776\text{ B} = \mathbf{576\text{ MiB}} = \mathbf{0{,}56\text{ GiB}}$.

### Składnik 3: narzut silnika i budżet systemu operacyjnego

Poza wagami i buforem KV silnik inferencji potrzebuje pamięci na bufory robocze obliczeń (aktywacje warstw, graf obliczeń Metal/CUDA, kod samego serwera). W naszych pomiarach `llama-server` na macOS ten narzut wynosi zwykle **0,12–0,25 GiB**; w kalkulatorze warto przyjmować konserwatywne **`0,30 GiB`** zapasu.

Do tego dochodzi limit samego systemu operacyjnego. Na Apple Silicon GPU Metal korzysta z pamięci zunifikowanej, ale macOS nakłada górny próg (`recommendedMaxWorkingSetSize`): na naszej maszynie 48 GiB wynosi on dokładnie **40 200,90 MB (~37,4 GiB)**, więc bezpieczny budżet dla profilu `pro` to ok. **36 GiB**. Na komputerze z 8 GiB RAM system i podstawowe aplikacje zajmują 2,5–3,5 GiB, więc bezpieczny budżet profilu `neo` to **ok. 4,5 GiB**.

Razem dla `Qwen3-4B-Q4_K_M` (`ctx=4096`, 1 slot, FP16): $2{,}32 + 0{,}56 + 0{,}30 = \mathbf{3{,}18\text{ GiB}}$. Mieści się na profilu `neo` z zapasem ponad 1 GiB.

## 2. Dlaczego wąskim gardłem jest przepustowość pamięci, a nie moc GPU

Intuicja podpowiada, że szybszy procesor o większej liczbie rdzeni i teraflopsów (TFLOPS) powinien generować tekst wielokrotnie szybciej. W praktyce często dzieje się coś zaskakującego: dwie karty graficzne różniące się mocą obliczeniową dwukrotnie, ale mające tę samą pamięć, generują tokeny w niemal identycznym tempie. Dlaczego?

Bo odpowiedź modelu składa się z dwóch zupełnie różnych faz:

```mermaid
flowchart LR
    P["Prompt (np. 512 tokenów)"] --> PF["Faza 1: Prefill<br/>macierz × macierz<br/>ograniczenie: moc obliczeniowa GPU<br/>metryka: TTFT"]
    PF --> DC["Faza 2: Decode (token po tokenie)<br/>macierz × wektor<br/>ograniczenie: przepustowość pamięci (GB/s)<br/>metryka: tok/s"]
    DC -->|"kolejny token"| DC
```

1. **Faza 1 — *Prefill* (przetwarzanie promptu):** wszystkie tokeny promptu (np. 512 tokenów dokumentu) są znane naraz. GPU wczytuje wagi warstwy z pamięci **jeden raz** i mnoży przez nie całą paczkę 512 wektorów jednocześnie (operacja macierz × macierz). Na jeden wczytany bajt wagi przypadają setki operacji arytmetycznych, więc jednostki obliczeniowe GPU pracują pełną parą. Ta faza jest **ograniczona mocą obliczeniową** (ang. *compute-bound*).
2. **Faza 2 — *Decode* (generowanie odpowiedzi):** model musi wygenerować token nr 1, zanim pozna wejście dla tokenu nr 2. Dla pojedynczego użytkownika oznacza to mnożenie macierzy wag przez **jeden wektor** (operacja macierz × wektor). Żeby wyprodukować **jeden** token, GPU musi odczytać z pamięci RAM/VRAM **cały plik wag modelu** (plus cały bieżący KV Cache), wykonać po jednym mnożeniu i dodaniu na wagę — i natychmiast wyrzucić wagę z pamięci podręcznej rdzenia, bo jest za duża, by się w niej zmieścić. Jednostki obliczeniowe przez większość czasu stoją i czekają na dane z pamięci. Ta faza jest **ograniczona przepustowością pamięci** (ang. *memory-bandwidth-bound*).

Z tego wynika proste, twarde prawo fizyki dla szybkości generowania pojedynczego strumienia:

$$\text{tok/s}_{\max} = \frac{\text{przepustowość pamięci [GB/s]}}{\text{rozmiar wag [GB]}}$$

Policzmy sufit fizyczny dla naszej maszyny Apple M4 Pro, której pamięć zunifikowana ma katalogową **przepustowość pamięci** (ang. *memory bandwidth*) **273 GB/s**:
- **`Bielik-1.5B` (`Q8_0`, 1,70 GB):** $273 / 1{,}70 = \mathbf{160{,}6\text{ tok/s}}$
- **`Qwen3-4B` (`Q4_K_M`, 2,49 GB):** $273 / 2{,}49 = \mathbf{109{,}6\text{ tok/s}}$
- **`Qwen3-14B` (`Q4_K_M`, 9,00 GB):** $273 / 9{,}00 = \mathbf{30{,}3\text{ tok/s}}$

W praktyce żaden silnik nie osiąga 100% katalogowej przepustowości, bo trzeba jeszcze czytać KV Cache i wywoływać kolejne kernele GPU na kilkudziesięciu warstwach. Realistyczna sprawność na Apple Silicon i nowoczesnych GPU to **70–90% sufitu fizycznego** — i za chwilę sprawdzisz to w `llama-bench`.

> **W produkcji:** ten wzór tłumaczy od razu, dlaczego **kwantyzacja z FP16 do Q4 przyspiesza generowanie około 3 razy** — nie dlatego, że GPU szybciej mnoży 4-bitowe liczby (i tak dekwantyzuje je w locie w rejestrach!), tylko dlatego, że przez magistralę pamięci przepływa **3 razy mniej bajtów na każdy wygenerowany token**.

## 3. Dwie kluczowe metryki: TTFT i `tok/s`

W rozmowach o wydajności modeli jedna liczba nigdy nie wystarcza. Zawsze mierz i raportuj dwie oddzielne metryki:

- **TTFT** (ang. *Time To First Token*, czas do pierwszego tokenu) — ile milisekund lub sekund mija od wysłania zapytania do pojawienia się pierwszego tokenu odpowiedzi. W dominującej części zależy od fazy *prefill*:
  $$\text{TTFT} \approx \frac{\text{liczba tokenów promptu}}{\text{prędkość prefill [tok/s]}}$$
  Przy długim dokumencie (np. 4 000–8 000 tokenów w RAG) to TTFT decyduje o tym, czy użytkownik uzna aplikację za „zamrożoną”.
- **`tok/s`** (prędkość generowania w fazie *decode*) — jak szybko płyną kolejne tokeny odpowiedzi. Człowiek czyta około 4–6 słów na sekundę, co po polsku (przy ~1,8 tokenu na słowo w Qwen3) oznacza próg komfortowego czytania na żywo około **8–12 tok/s**. Powyżej **25–30 tok/s** odpowiedź pojawia się szybciej, niż użytkownik jest w stanie czytać. Jeśli jednak odpowiedź nie jest strumieniowana do ekranu (np. backend Go parsuje 300-tokenowy JSON albo przetwarza 10 000 faktur w nocy), liczy się łączny czas:
  $$T_{\text{całkowity}} \approx \text{TTFT} + \frac{\text{liczba tokenów odpowiedzi}}{\text{tok/s}}$$

## 4. Kalkulator w Go i porównanie teorii z `llama-bench`

Program `code/01-kalkulator-sprzetu/main.go` zbiera wszystkie powyższe wzory w jedno narzędzie CLI. Domyślnie używa profilu `SLM_PROFILE=neo` (8 GiB, budżet 4,5 GiB, szacowane 60 GB/s), po przełączeniu na `SLM_PROFILE=pro` liczy dla MacBooka Pro M4 Pro (48 GiB, budżet 36 GiB, 273 GB/s), a flagami `-bw` i `-budzet` pozwala zasymulować dowolną kartę graficzną lub komputer klienta.

Serce obliczeń w `Szacuj`:

```go nocheck
wagiBajty := model.ParametryMld * 1_000_000_000.0 * (model.BityNaWage / 8.0)
wagiGiB := wagiBajty / bajtyNaGiB

kvBajty := 2.0 * float64(model.Warstwy) * float64(model.GlowiceKV) * float64(model.WymiarGlowicy) * bajtyKV * float64(ctx) * float64(sloty)
kvGiB := kvBajty / bajtyNaGiB

razemGiB := wagiGiB + kvGiB + narzutGiB
wagiGB := wagiGiB * gibNaGB
maxTPS := sprzet.PrzepustowoscGBs / wagiGB
```

<details><summary>Pełny plik: <code>01-kalkulator-sprzetu/main.go</code> (165 linii)</summary>

```go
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
```

</details>

<details><summary>Pełny plik testów: <code>01-kalkulator-sprzetu/main_test.go</code> (76 linii)</summary>

```go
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
```

</details>

Uruchom testy i kalkulator z katalogu `02-sprzet-i-kwantyzacja/code/01-kalkulator-sprzetu/` (wewnątrz `nix-shell`):

```console
cd code/01-kalkulator-sprzetu
go test -v ./...
SLM_PROFILE=neo go run . -ctx 4096 -sloty 1 -kv fp16
SLM_PROFILE=pro go run . -ctx 4096 -sloty 1 -kv fp16
```

```text
# Przykładowe wyjście (profil NEO — budżet 4,5 GiB, szac. 60 GB/s)
Profil NEO (8 GiB RAM, szac. 60 GB/s) | budżet: 4.5 GiB | bw: 60 GB/s | ctx=4096, sloty=1, KV=fp16

Model                    Wagi       KV    Razem Mieści?   Max t/s  Szac t/s
Bielik-1.5B (Q8_0)     1.58 G   0.12 G   2.01 G     TAK      35.3      26.5
Qwen3-4B (Q4_K_M)      2.32 G   0.56 G   3.18 G     TAK      24.1      18.1
Qwen3-4B (Q8_0)        4.07 G   0.56 G   4.93 G     NIE      13.7      10.3
Qwen3-8B (Q8_0)        8.29 G   0.56 G   9.16 G     NIE       6.7       5.1
Qwen3-14B (Q4_K_M)     8.37 G   0.62 G   9.30 G     NIE       6.7       5.0
Qwen3-32B (Q4_K_M)    18.84 G   1.00 G  20.14 G     NIE       3.0       2.2
```

### Weryfikacja prognoz w `llama-bench` i pomiarze RSS

Teraz sprawdźmy prognozy kalkulatora dla profilu `pro` na prawdziwym sprzęcie. Narzędzie `llama-bench` (wbudowane w `llama-cpp`) wykonuje czyste pomiary z rozgrzewką i odchyleniem standardowym dla przetwarzania promptu (`pp512` = 512 tokenów wejścia) i generowania (`tg128` = 128 tokenów wyjścia). Ponieważ `llama-cpp 1.1.1` trzyma pobrane przez `-hf` pliki w `~/.cache/huggingface/hub`, ścieżki pobieramy automatycznie:

```console
BIELIK=$(find ~/.cache/huggingface/hub -name "*Bielik-1.5B*.gguf" | head -n 1)
Q4B=$(find ~/.cache/huggingface/hub -name "*Qwen3-4B*Q4_K_M*.gguf" | head -n 1)
Q14B=$(find ~/.cache/huggingface/hub -name "*Qwen3-14B*Q4_K_M*.gguf" | head -n 1)
llama-bench -m "$BIELIK" -m "$Q4B" -m "$Q14B" -p 512 -n 128 -r 3
llama-bench -m "$Q4B" -p 128,512,2048 -n 128 -r 3
```

Zestawienie prognoz kalkulatora (profil `pro`, `ctx=4096`, 1 slot, FP16) ze zmierzonymi wartościami na **Apple M4 Pro (48 GiB, 273 GB/s, `llama-cpp 1.1.1`, 3 powtórzenia)**:

| Model | Kalkulator: Razem | Zmierzony RSS (`llama-server`) | Kalkulator: Szac `tok/s` | Zmierzone `tg128` (`tok/s`) | Efektywne GB/s (% z 273) | `pp512` (`tok/s`) | TTFT (512 tok) |
|---|---:|---:|---:|---:|---:|---:|---:|
| `Bielik-1.5B` (`Q8_0`) | 2,01 GiB | **1,82 GiB** | 125,3 | **115,40 ± 0,32** | 196 GB/s (72%) | 1 980,9 ± 4,5 | **258 ms** |
| `Qwen3-4B` (`Q4_K_M`) | 3,18 GiB | **3,04 GiB** | 85,6 | **79,56 ± 0,10** | 198 GB/s (73%) | 834,3 ± 2,9 | **614 ms** |
| `Qwen3-14B` (`Q4_K_M`) | 9,30 GiB | **9,16 GiB** | 23,7 | **27,17 ± 0,01** | 244 GB/s (89%) | 239,2 ± 3,8 | **2,14 s** |

*(Nie uruchomiono pomiaru `llama-bench` na fizycznym MacBooku Neo 8 GB z powodu braku dostępu do maszyny 8 GB w tej sesji — prognozy dla profilu `neo` w tabeli kalkulatora są wyliczone ze wzoru dla szacowanych 60 GB/s.)*

Spójrz na dwie rzeczy, które wychodzą z prawdziwych pomiarów:

1. **Kalkulator pamięci myli się o mniej niż 0,2 GiB (w bezpieczną stronę).** Rzeczywisty narzut silnika okazał się mniejszy niż założone `0,30 GiB` (wyniósł ~0,12–0,16 GiB), więc prognoza nie zaskoczy cię nagłym brakiem pamięci.
2. **Większy model lepiej nasyca magistralę pamięci.** Przy `Bielik-1.5B` i `Qwen3-4B` efektywna przepustowość wyniosła 72–73% limitu 273 GB/s, bo przy krótkich operacjach na mniejszych macierzach rośnie udział stałego narzutu uruchamiania kerneli Metal na 32–36 warstwach. Przy cięższym `Qwen3-14B` (9,00 GB wag) GPU osiągnęło aż **244 GB/s (89% limitu fizycznego!)**, wyprzedzając średnią prognozę `23,7` i osiągając `27,2 tok/s`.

Na koniec spójrz na skalowanie **TTFT** z długością promptu na `Qwen3-4B-Q4_K_M` (`llama-bench -p 128,512,2048 -n 128 -r 3`):

| Długość promptu | Prędkość *prefill* (`tok/s`) | Wyliczony TTFT | Prędkość *decode* (`tg128`) |
|---:|---:|---:|---:|
| 128 tokenów | 797,30 ± 1,24 | **161 ms** | 79,61 ± 0,04 tok/s |
| 512 tokenów | 836,68 ± 0,29 | **612 ms** | 79,61 ± 0,04 tok/s |
| 2 048 tokenów | 779,24 ± 0,19 | **2 628 ms (2,63 s)** | 79,61 ± 0,04 tok/s |

Zwróć uwagę na dwa efekty: przy 512 tokenach GPU pracuje wydajniej na token niż przy 128 (większy wsad lepiej wypełnia jednostki obliczeniowe), a przy 2 048 tokenach prędkość zaczyna lekko spadać (779 tok/s), bo rośnie kwadratowy koszt mechanizmu Attention. Dla 2 048 tokenów promptu użytkownik czeka **2,63 sekundy**, zanim pojawi się pierwsza litera — mimo że same tokeny płyną potem z prędkością prawie 80 tok/s.

> **Pułapka:** w kalkulatorze zauważysz, że **`Qwen3-8B (Q8_0)` (9,16 GiB)** i **`Qwen3-14B (Q4_K_M)` (9,30 GiB)** zajmują niemal identyczną ilość pamięci i mają niemal identyczną prognozowaną prędkość (~24–27 tok/s). To, który z nich daje wyższą jakość przy tym samym budżecie, sprawdzisz empirycznie w kolejnej lekcji.

## Ćwiczenia

1. **Symulacja innego sprzętu (karta serwerowa 24 GiB, 1008 GB/s).** Uruchom w katalogu `code/01-kalkulator-sprzetu/` polecenie:
   ```console
   SLM_PROFILE=pro go run . -bw 1008 -budzet 22 -ctx 8192 -kv q8
   ```
   Które modele z katalogu mieszczą się w 22 GiB budżetu (zostawiając 2 GiB zapasu z 24 GiB VRAM) i jaką szacowaną szybkość `tok/s` dostaje `Qwen3-32B (Q4_K_M)`?
2. **Wpływ liczby slotów na profil `neo` (8 GB).** Uruchom `SLM_PROFILE=neo go run . -ctx 4096 -sloty 4 -kv fp16`. Czy `Qwen3-4B (Q4_K_M)` nadal mieści się w bezpiecznym budżecie 4,5 GiB? Dlaczego zmiana samego `-sloty 1` na `-sloty 4` wywróciła budżet pamięci, chociaż rozmiar wag się nie zmienił?
3. **Która faza dominuje w czasie odpowiedzi?** Korzystając ze zmierzonych liczb dla `Qwen3-4B-Q4_K_M` na M4 Pro (`pp2048 = 779 tok/s`, `tg128 = 79,6 tok/s`), policz łączny czas odpowiedzi w dwóch scenariuszach:
   - *(a)* klasyfikator długiego maila/dokumentu: **2 048 tokenów** promptu, **20 tokenów** JSON na wyjściu,
   - *(b)* generator opisu z krótkiego hasła: **128 tokenów** promptu (`pp128 = 797 tok/s`), **400 tokenów** tekstu na wyjściu.
   W którym scenariuszu warto inwestować w szybszy *prefill* (albo *Prefix Caching*), a w którym w szybszą pamięć / mniejszy model?

<details><summary>Rozwiązania referencyjne</summary>

1. **Oczekiwany wynik (uruchomiony w `code/01-kalkulator-sprzetu/`):** w budżecie `22,0 GiB` przy `ctx=8192` i `KV=q8` mieszczą się **wszystkie 6 modeli**, łącznie z `Qwen3-32B (Q4_K_M)` (`18,84 GiB` wag + `1,06 GiB` KV + `0,30 GiB` narzutu = **`20,20 GiB`**). Przy `1008 GB/s` sufit fizyczny dla `Qwen3-32B` wynosi `49,8 tok/s`, a prognoza (przy sprawności 0,78) to **`38,9 tok/s`**.
2. **Oczekiwany wynik:** przy `-sloty 4` i `ctx=4096` (FP16) `Qwen3-4B (Q4_K_M)` **nie mieści się** (`Mieści? = NIE`): KV Cache rośnie czterokrotnie z `0,56 GiB` do **`2,25 GiB`**, podbijając całkowite zużycie do **`4,87 GiB`** (> 4,5 GiB). Wagi modelu są współdzielone między slotami, ale każdy równoległy slot potrzebuje własnego bufora KV Cache.
3. **Wyliczenie:**
   - **Scenariusz (a):** $\text{TTFT} = 2048 / 779 \approx \mathbf{2{,}63\text{ s}}$, generowanie $= 20 / 79{,}6 \approx \mathbf{0{,}25\text{ s}}$. Łącznie **2,88 s**, z czego **91% czasu pochłania TTFT (prefill)**. Optymalizacja: skrócenie promptu, lepszy tokenizer (np. Bielik dla polskiego) lub *Prefix Caching* (Moduł 3).
   - **Scenariusz (b):** $\text{TTFT} = 128 / 797 \approx \mathbf{0{,}16\text{ s}}$, generowanie $= 400 / 79{,}6 \approx \mathbf{5{,}03\text{ s}}$. Łącznie **5,19 s**, z czego **97% czasu pochłania faza decode**. Optymalizacja: mniejszy/mocniej skwantyzowany model, sprzęt z większą przepustowością pamięci albo *Speculative Decoding* (Moduł 3).

</details>

## Ściągawka

| Pytanie inżynierskie | Wzór / zasada | Przykład (`Qwen3-4B-Q4_K_M` na M4 Pro) |
|---|---|---|
| Ile RAM/VRAM zajmie model? | $\text{Wagi} + \text{KV Cache} + 0{,}3\text{ GiB}$ | $2{,}32 + 0{,}56 + 0{,}30 = 3{,}18\text{ GiB}$ (zmierzony RSS: `3,04 GiB`) |
| Ile ważą same wagi `Q4_K_M`? | $P_{\text{mld}} \times 4{,}95 / 8 / 1{,}07374\text{ GiB}$ | $4{,}02 \times 4{,}95 / 8 / 1{,}07374 = 2{,}32\text{ GiB}$ |
| Jaki jest sufit `tok/s` (decode)? | $\text{bandwidth [GB/s]} / \text{wagi [GB]}$ | $273 / 2{,}49 = 109{,}6\text{ tok/s}$ (realnie `79,6 tok/s` = 73%) |
| Ile wyniesie TTFT? | $\text{tokeny promptu} / \text{prefill [tok/s]}$ | $512 / 834 \approx 614\text{ ms}$; $2048 / 779 \approx 2{,}63\text{ s}$ |
| Czym mierzyć czysto i powtarzalnie? | `llama-bench -m <plik.gguf> -p 512 -n 128 -r 3` | Zwraca `pp512`, `tg128` i odchylenie standardowe |

## Podsumowanie

1. Zapotrzebowanie na pamięć to zawsze suma trzech składników: wag modelu (z uwzględnieniem efektywnych bitów kwantyzacji, np. ~4,95 bit dla `Q4_K_M`), bufora KV Cache (mnożonego przez liczbę slotów) oraz narzutu silnika (~0,15–0,30 GiB).
2. Generowanie odpowiedzi (*decode*) jest ograniczone **przepustowością pamięci** (GB/s), bo dla każdego pojedynczego tokenu GPU musi wczytać cały plik wag. Przetwarzanie promptu (*prefill*) jest ograniczone **mocą obliczeniową**, dlatego działa kilkukrotnie szybciej na token.
3. Fizyczny sufit szybkości $\text{bandwidth} / \text{rozmiar wag}$ w naszych pomiarach na Apple M4 Pro (273 GB/s) był osiągany w 72–73% dla mniejszych modeli (1,6–4B) i aż w 89% (244 GB/s) dla większego `Qwen3-14B`.
4. Zawsze mierz osobno **TTFT** (wrażliwe na długość promptu: od `161 ms` przy 128 tokenach do `2,63 s` przy 2 048 tokenach) oraz **`tok/s`** (wrażliwe na rozmiar wag i przepustowość pamięci).
5. Prosty kalkulator w Go pozwolił przewidzieć rzeczywisty RSS `llama-server` z dokładnością 0,14–0,19 GiB jeszcze przed uruchomieniem serwera.

<!-- nawigacja -->

---

**Poprzednia lekcja:** [Moduł 1, Lekcja 3: Sampling](../01-fundamenty-teoretyczne/03-sampling-generowanie-tekstu.md) · **Następna lekcja:** [2. Kwantyzacja bez tajemnic](02-kwantyzacja-bez-tajemnic.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
