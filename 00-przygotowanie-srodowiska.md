---
id: "0"
title: "Przygotowanie środowiska, profile sprzętowe i cache modeli"
difficulty: "beginner"
section: "slm-tutorial"
prerequisites: []
---

# 0. Przygotowanie środowiska, profile sprzętowe i cache modeli

## Informacje o module

- **Poziom trudności:** beginner
- **Wymagania wstępne:** podstawowa praca z terminalem na macOS (Apple Silicon) i podstawy dowolnego języka programowania. Znajomość modeli językowych, uczenia maszynowego ani Nixa nie jest potrzebna.
- **Cele nauki:**
  1. Uruchomić deklaratywne środowisko narzędzi przez `nix-shell` (lub odpowiedniki przez Homebrew) i potwierdzić akcelerację GPU Apple Metal w `llama.cpp`.
  2. Rozumieć podział na dwa profile sprzętowe (`neo` 8 GB i `pro` 48 GB) oraz przełączać konfigurację programów zmiennymi `SLM_PROFILE` i `SLM_MODEL` bez edycji kodu.
  3. Utworzyć izolowane środowisko Pythona arm64 przez `uv` z biblioteką `mlx` działającą na GPU i narzędziem CLI `hf`.
  4. Wiedzieć, gdzie narzędzia trzymają pobrane wagi modeli, jak sprawdzać ciśnienie pamięci w macOS i jak bezpiecznie czyścić cache z dysku.
  5. Rozumieć zasadę licencji permisywnych (*Commercial-Safe*) stosowaną w całej serii.

---

Uruchamianie lokalnych modeli językowych różni się od zwykłego projektu webowego dwoma ograniczeniami: pojedynczy plik z parametrami modelu waży od kilkuset megabajtów do kilkudziesięciu gigabajtów, a kod musi odwoływać się bezpośrednio do układu graficznego komputera. Jeśli każdy moduł wymagałby ręcznego doinstalowywania globalnych wersji bibliotek i kopiowania plików modeli do katalogu projektu, po trzech lekcjach zabrakłoby miejsca na dysku, a stare przykłady przestałyby się budować.

Ten rozdział porządkuje warsztat raz, przed pierwszą lekcją merytoryczną. Poznasz zestaw narzędzi używanych w całej serii, sprawdzisz pamięć swojej maszyny, zobaczysz gdzie lądują pobierane pliki modeli i uruchomisz krótki program diagnostyczny w Go, który pokazuje wzorzec przełączania profili sprzętowych stosowany w każdym kolejnym module.

Wszystkie polecenia wykonujesz w terminalu na macOS z procesorem Apple Silicon (`arm64`), zaczynając w katalogu głównym serii `slm-tutorial/`.

> **Uczciwa uwaga o platformie sprzętowej:** Ten tutorial (wszystkie polecenia, testy, benchmarki i logi weryfikacji) był ćwiczony i weryfikowany **wyłącznie na komputerach Apple Silicon (macOS `arm64`)**. Duża część kodu w Go, silników `llama.cpp` / Ollama oraz zagadnień serwerowych (w tym architektura i manifesty dla serwerowni **Linux + NVIDIA GPU** w [Module 16](16-infrastruktura-linux-gpu-k3s-edge/README.md)) jest z natury przenośna na inne systemy, ale nie była ręcznie testowana na Windowsie ani fizycznym serwerze Linux/NVIDIA. Z kolei narzędzia oparte na **Apple MLX** (Moduł 2/03, Moduł 8 fine-tuning i Moduł 19 TTS) działają wyłącznie na Apple Silicon.

## 1. Z czego składa się lokalny warsztat SLM

**Mały model językowy** (ang. *Small Language Model*, w skrócie **SLM**) to programistycznie para dwóch rzeczy: pliku z wyuczonymi parametrami liczbowymi, czyli **wagami modelu** (ang. *model weights*), oraz **silnika inferencji** (ang. *inference engine*), który ładuje te wagi do pamięci i generuje odpowiedzi. W tej serii korzystamy z trzech warstw narzędzi, z których każda ma wyraźną rolę:

- **Narzędzia systemowe i silniki CLI (`shell.nix`):** kompilator **Go** (nasz główny język backendów, serwerów i narzędzi CLI), **`llama.cpp`** (`llama-cli`, `llama-server`), **Ollama**, **`ffmpeg`** (audio i wideo w modułach 7, 19 i 20), **`sqlite3`**, **`jq`** oraz **`uv`** do zarządzania środowiskami Pythona.
- **Środowisko aplikacji okienkowych i mobilnych:** **Dart** oraz **Flutter**, zainstalowane na hoście (w modułach 10, 18 i 19).
- **Izolowany Python arm64 (`.venv` przez `uv`):** używany wyłącznie tam, gdzie ekosystem uczenia maszynowego na Apple Silicon nie ma natywnego odpowiednika w Go — przede wszystkim do biblioteki **MLX** (ang. *Apple MLX*), lokalnego fine-tuningu, modeli TTS/obrazu oraz narzędzia `hf` do pobierania plików z Hugging Face.

Takie rozdzielenie nie jest przypadkowe. Pakiety C/C++ i narzędzia CLI w `shell.nix` są powtarzalne i nie zaśmiecają systemu operacyjnego, a po wyjściu z powłoki znikają z `PATH`. Z kolei biblioteki ML korzystające z Apple Metal aktualizują się znacznie szybciej niż repozytoria pakietów systemowych i wymagają koła binarnego (ang. *wheel*) dla `arm64`, więc najprościej trzymać je w lokalnym `.venv` przypiętym plikiem `uv.lock` w katalogu konkretnego modułu.

### Mapa narzędzi ekosystemu SLM — czym jest każde z nich i do czego służy

Zanim wpiszesz pierwszą komendę, warto znać rolę każdego narzędzia, którego nazwa przewija się w świecie lokalnych modeli AI:

| Narzędzie / platforma | Czym jest (w jednym zdaniu) | Do czego służy w tym kursie i w produkcji |
| :--- | :--- | :--- |
| **Hugging Face Hub (`hf`)** | Największy publiczny rejestr modeli AI, wag i zbiorów danych — w praktyce **„GitHub dla modeli AI”** (oparty na Git + dużych plikach LFS/Xet). | Stąd pobieramy zweryfikowane pliki wag (`<autor>/<model>`, np. `Qwen/Qwen3-4B-GGUF`) i sprawdzamy ich karty (*Model Card*) oraz licencje. W sieciach air-gapped zastępuje go lokalny rejestr/mirror. |
| **`llama.cpp`** (`llama-cli`, `llama-server`) | Otwarty silnik inferencji napisany w C/C++ (licencja MIT), działający bez Pythona i bez ciężkich zależności. | Uruchamia skwantyzowane pliki **GGUF** z akceleracją Apple Metal, CUDA lub na CPU. W produkcji `llama-server` stanowi lekki, jednobinarkowy proces *sidecar* dla aplikacji w Go i Flutterze. |
| **Ollama** | Menedżer modeli i daemon serwera w Go (licencja MIT) — **„Docker dla modeli językowych”**, korzystający pod spodem z `llama.cpp`/MLX. | Pozwala pobrać i uruchomić model jedną komendą (`ollama run`), zarządzać profilami przez `Modelfile` i automatycznie zwalniać RAM po bezczynności. Świetny do szybkiego startu i dev/test. |
| **Apple MLX (`mlx-lm`)** | Natywny framework ML stworzony przez Apple pod architekturę Apple Silicon i pamięć zunifikowaną (licencja MIT). | Zapewnia bardzo szybką inferencję (`mlx_lm.server`), lokalny fine-tuning **LoRA/QLoRA** (Moduł 8) oraz syntezę mowy `Qwen3-TTS` (Moduł 19) bezpośrednio na GPU Metal. |
| **`vLLM` / `TensorRT-LLM`** | Serwerowe silniki inferencji dla **Linux + NVIDIA GPU** (CUDA) zaprojektowane pod wielu równoległych użytkowników. | Obsługują dziesiątki sesji naraz dzięki *PagedAttention* i *Continuous Batching* w firmowych i wojskowych serwerowniach rack (Moduły 3 i 16). |
| **`nix-shell` i `uv`** | `nix-shell` daje powtarzalny zestaw narzędzi CLI z pliku `shell.nix`; `uv` to błyskawiczny menedżer środowisk `.venv` i paczek Pythona napisany w Rust. | Dzięki nim każdy moduł startuje z dokładnie tymi samymi wersjami narzędzi i bibliotek, bez zaśmiecania systemu hosta. |
| **LM Studio / Jan / Open WebUI** | Popularne aplikacje **GUI** (okienkowe lub przeglądarkowe) do ręcznego czatowania z lokalnymi modelami — pod spodem również używają `llama.cpp`, MLX lub Ollamy. | Dobre do ręcznego porównywania modeli na biurku, ale w kursie budujemy prawdziwe aplikacje i serwisy bezpośrednio na silnikach (`llama-server`, `mlx_lm`, `vLLM`), aby mieć pełną kontrolę nad pamięcią, RBAC i testami. |

> **Ważne wyjaśnienie dla początkujących — dlaczego lokalne serwery używają ścieżki `/v1/chat/completions` („API kompatybilne z OpenAI”)?** W dalszych modułach zobaczysz adresy takie jak `http://127.0.0.1:8080/v1/chat/completions`. **Żaden bajt Twoich danych nie jest wysyłany do firmy OpenAI!** Ścieżka `/v1/chat/completions` stała się po prostu otwartym, nieformalnym standardem protokołu HTTP/JSON (podobnie jak SQL dla baz danych albo S3 API dla magazynów plików) — obsługują ją lokalnie i w 100% offline `llama-server`, Ollama, `mlx_lm.server` oraz `vLLM`, dzięki czemu ten sam kod klienta w Go działa z każdym silnikiem.

## 2. Profil NEO kontra PRO i pamięć zunifikowana

Komputery Apple Silicon używają **pamięci zunifikowanej** (ang. *Unified Memory*): procesor (CPU) i układ graficzny (GPU, dostępny przez interfejs **Metal**) korzystają z jednej wspólnej puli RAM. Dzięki temu nie trzeba kopiować wag modelu przez magistralę PCIe między RAM-em a osobną pamięcią karty graficznej, ale system operacyjny nakłada limit na to, ile pamięci GPU może zablokować na wyłączność — na macOS jest to domyślnie około 75–80% całkowitej pamięci RAM, a resztę system rezerwuje dla jądra i otwartych aplikacji.

Na maszynie z 48 GiB RAM daje to około 37,4 GiB pamięci dostępnej dla Metal, a na maszynie z 8 GiB RAM około 5–6 GiB (z czego w praktyce bezpiecznie zostaje 3–4,5 GiB na sam model, jeśli nie chcesz wywołać ciągłego zrzucania pamięci na dysk, czyli *swappingu*). Z tego powodu w całej serii dzielimy przykłady na dwa profile:

| Profil | Docelowy sprzęt | Bezpieczny budżet na model | Typowe rozmiary modeli | Zastosowanie w serii |
|---|---|---|---|---|
| `neo` (domyślny) | 8 GB RAM (np. MacBook Neo) | ok. 3–4,5 GiB | 0,5B–4B (kwantyzacja 4-bit) | Aplikacje offline-first, edge, realia sprzętu klienta |
| `pro` | 48 GB RAM (np. MacBook Pro M4) | ok. 32–36 GiB | 7B–32B (4–8 bit) | On-premise, fine-tuning MLX, destylacja, LLM-as-a-Judge |

Każdy program, serwer i skrypt w kolejnych modułach odczytuje zmienną środowiskową `SLM_PROFILE` (`neo` albo `pro`, z bezpiecznym domyślnym `neo`, żeby przypadkowe uruchomienie na laptopie z 8 GB RAM nie zawiesiło systemu) oraz opcjonalną zmienną `SLM_MODEL`, która pozwala podstawić dowolny inny model bez edytowania kodu.

> **Pułapka:** samo to, że plik modelu ma 4 GB na dysku, nie oznacza, że zmieści się w 4 GB wolnego RAM-u. Podczas rozmowy silnik przechowuje dodatkowo pamięć kontekstu i bufory robocze. W module 2 policzysz ten narzut dokładnie, na razie trzymaj się konserwatywnego budżetu z tabeli powyżej.

## 3. Uruchomienie `shell.nix` i weryfikacja Metal

Każdy moduł ma własny plik `shell.nix`, ale na start korzystamy z bazowego [shell.nix](shell.nix) w katalogu `slm-tutorial/`. Plik deklaruje listę pakietów oraz ustawia domyślną wartość `SLM_PROFILE=neo`, jeśli nie podałeś jej wcześniej w terminalu.

Wejdź w terminalu do katalogu `slm-tutorial/` i otwórz powłokę Nixa:

```console
nix-shell
```

Przy pierwszym uruchomieniu Nix pobierze brakujące pakiety binarne z cache (około 120 MiB do pobrania dla bazowego zestawu, zależnie od tego, co już masz w `/nix/store`). Kolejne wejścia do `nix-shell` trwają ułamek sekundy.

> **Bez Nixa (Homebrew):** jeśli nie korzystasz z Nixa na macOS, zainstaluj te same narzędzia jednorazowo przez Homebrew: `brew install go uv llama.cpp ollama ffmpeg sqlite jq`. Wersje pakietów mogą się nieznacznie różnić od podanych w dziennikach weryfikacji, ale flagi i polecenia w lekcjach pozostają takie same.

Kiedy zobaczysz komunikat `Środowisko slm-tutorial gotowe (SLM_PROFILE=neo).`, sprawdź, czy silnik `llama.cpp` widzi akcelerację GPU Metal i jakie wersje narzędzi masz w `PATH`:

```console
go version
uv --version
llama-cli --version
llama-cli --list-devices
ollama --version
```

```text
# Przykładowe wyjście (profil PRO, Apple M4 Pro 48 GiB, macOS 27.3.1, nixpkgs 27.05pre-git)
go version go1.27.4 darwin/arm64
uv 0.13.10 (aarch64-apple-darwin)
version: 1.1.1 (build 12977, commit 1579b02)
built with Clang 21.1.8 for Darwin arm64
Available devices:
  MTL0: Apple M4 Pro (38338 MiB, 38338 MiB free)
Warning: could not connect to a running Ollama instance
Warning: client version is 0.40.21
```

Dwie rzeczy wymagają uwagi:

1. Wiersz `MTL0: Apple M4 Pro (38338 MiB, 38338 MiB free)` potwierdza, że `llama.cpp` korzysta z GPU Metal i widzi dokładnie 38 338 MiB (~37,4 GiB) pamięci przeznaczonej dla GPU na 48-gigabajtowej maszynie. Na komputerze z 8 GB RAM zobaczysz tu odpowiednio mniej (zwykle około 5–6 GiB). Gdyby lista urządzeń była pusta, model liczyłby się na samym CPU — kilkukrotnie wolniej.
2. Komunikat `could not connect to a running Ollama instance` przy `ollama --version` jest normalny, dopóki nie uruchomisz demona `ollama serve`. W modułach korzystających z Ollamy uruchamiamy serwer jawnie w osobnym terminalu i zatrzymujemy go po zakończeniu pracy, żeby nie trzymał wag w pamięci w tle.

### Program kontrolny i wzorzec Dual-Tier w Go

W katalogu [code/sprawdz_srodowisko](code/sprawdz_srodowisko/main.go) leży mały program w Go, który pokazuje wzorzec wczytywania `SLM_PROFILE` i `SLM_MODEL` stosowany w całej serii, sprawdza ilość pamięci RAM systemu przez `sysctl -n hw.memsize`, weryfikuje obecność narzędzi w `PATH` oraz stan katalogów cache.

Sercem konfiguracji jest funkcja `WczytajKonfiguracje`. Przyjmuje ona funkcję odczytu zmiennych środowiskowych (`os.Getenv` w prawdziwym programie, a mapę w testach), normalizuje wielkość liter, domyślnie wybiera `neo` i odrzuca literówki zamiast po cichu wracać do domyślnej wartości:

```go nocheck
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
```

<details><summary>Pełny plik: <code>sprawdz_srodowisko/main.go</code> (142 linie)</summary>

```go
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
```

</details>

<details><summary>Pełny plik testów: <code>sprawdz_srodowisko/main_test.go</code> (68 linii)</summary>

```go
// plik: sprawdz_srodowisko/main_test.go
package main

import "testing"

func TestWczytajKonfiguracje(t *testing.T) {
	testy := []struct {
		nazwa       string
		env         map[string]string
		chceProfil  string
		chceModel   string
		chceBlad    bool
	}{
		{
			nazwa:      "domyslnie_neo",
			env:        map[string]string{},
			chceProfil: "neo",
			chceModel:  profile["neo"].DomyslnyModel,
		},
		{
			nazwa:      "profil_pro_wielkie_litery",
			env:        map[string]string{"SLM_PROFILE": " PRO "},
			chceProfil: "pro",
			chceModel:  profile["pro"].DomyslnyModel,
		},
		{
			nazwa: "nadpisanie_modelu",
			env: map[string]string{
				"SLM_PROFILE": "neo",
				"SLM_MODEL":   "speakleash/Bielik-1.5B-v3.0-Instruct-GGUF",
			},
			chceProfil: "neo",
			chceModel:  "speakleash/Bielik-1.5B-v3.0-Instruct-GGUF",
		},
		{
			nazwa:    "nieznany_profil",
			env:      map[string]string{"SLM_PROFILE": "ultra"},
			chceBlad: true,
		},
	}

	for _, tc := range testy {
		t.Run(tc.nazwa, func(t *testing.T) {
			konf, err := WczytajKonfiguracje(func(k string) string { return tc.env[k] })
			if tc.chceBlad {
				if err == nil {
					t.Fatalf("oczekiwano błędu dla %v, otrzymano nil", tc.env)
				}
				return
			}
			if err != nil {
				t.Fatalf("nieoczekiwany błąd: %v", err)
			}
			if konf.Profil.Nazwa != tc.chceProfil {
				t.Errorf("profil = %q, oczekiwano %q", konf.Profil.Nazwa, tc.chceProfil)
			}
			if konf.Model != tc.chceModel {
				t.Errorf("model = %q, oczekiwano %q", konf.Model, tc.chceModel)
			}
		})
	}
}

func TestCzyRAMWystarczy(t *testing.T) {
	if CzyRAMWystarczy(8.0, profile["pro"]) {
		t.Errorf("8 GiB nie powinno wystarczyć dla profilu pro")
	}
	if !CzyRAMWystarczy(8.0, profile["neo"]) {
		t.Errorf("8 GiB powinno wystarczyć dla profilu neo")
	}
	if !CzyRAMWystarczy(48.0, profile["pro"]) {
		t.Errorf("48 GiB powinno wystarczyć dla profilu pro")
	}
}
```

</details>

Uruchom testy i sam program z katalogu `slm-tutorial/code/sprawdz_srodowisko` (wewnątrz `nix-shell`):

```console
cd code/sprawdz_srodowisko
go test -v ./...
go run .
SLM_PROFILE=pro go run .
```

```text
# Przykładowe wyjście (profil PRO, Apple M4 Pro 48 GiB, go 1.27.4)
System:  darwin/arm64
RAM:     48.0 GiB
Profil:  pro (budżet na model: 32–36 GiB)
Model:   Qwen/Qwen3-14B-GGUF (Q4_K_M)

Narzędzia w PATH:
  nix            /nix/var/nix/profiles/default/bin/nix
  go             /nix/store/...-go-1.27.4/share/go/bin/go
  uv             /nix/store/...-uv-0.13.10/bin/uv
  python3        /nix/store/...-python3-3.14.10/bin/python3
  llama-cli      /nix/store/...-llama-cpp-1.1.1/bin/llama-cli
  llama-server   /nix/store/...-llama-cpp-1.1.1/bin/llama-server
  ollama         /nix/store/...-ollama-0.40.21/bin/ollama
  ffmpeg         /nix/store/...-ffmpeg-9.0.2-bin/ffmpeg
  sqlite3        /nix/store/...-sqlite-3.54.0-bin/sqlite3
  jq             /nix/store/...-jq-1.8.2/bin/jq
  dart           /opt/homebrew/bin/dart
  flutter        /opt/homebrew/bin/flutter

Katalogi cache wag:
  /Users/kamil/.cache/huggingface              OK
  /Users/kamil/.ollama                         (jeszcze nie istnieje — powstanie przy pierwszym pobraniu)
  /Users/kamil/Library/Caches/llama.cpp        (jeszcze nie istnieje — powstanie przy pierwszym pobraniu)
```

Jeśli któreś z narzędzi `dart` lub `flutter` wyświetla `brak`, nie blokuje to modułów 1–9; będą potrzebne dopiero od modułu 10 (wtedy dodasz Flutter SDK przez Homebrew lub oficjalny instalator).

## 4. Izolowany Python arm64 pod Apple Metal (`uv` + MLX)

W modułach korzystających z **MLX** (moduł 3, 7, 8, 13 i 14) będziemy tworzyć osobne środowisko `.venv` w katalogu konkretnego modułu. Dlaczego używamy `uv` zamiast systemowego Pythona z macOS (`/usr/bin/python3`, czyli starego Pythona 3.9)? Bo pakiety `mlx` i `mlx-lm` wymagają nowszego Pythona (np. 3.12) skompilowanego natywnie dla `arm64`, a `uv` potrafi sam pobrać odpowiedni interpreter (`cpython-3.12-macos-aarch64`), rozwiązać zależności w ułamku sekundy i zapisać dokładne wersje w `uv.lock`.

Sprawdź w katalogu tymczasowym, czy `uv` poprawnie pobiera Pythona 3.12 arm64, `mlx` (z backendem `mlx-metal`, ok. 80 MiB pobrania) oraz narzędzie `hf` z pakietu `huggingface-hub` (wewnątrz `nix-shell`, z dowolnego katalogu):

```console
mkdir -p /tmp/test-slm-uv && cd /tmp/test-slm-uv
uv venv --python 3.12 .venv
uv pip install --python .venv/bin/python mlx huggingface-hub
.venv/bin/python -c "import mlx.core as mx, huggingface_hub as hf; print('mlx:', mx.__version__, 'device:', mx.default_device(), 'hf:', hf.__version__)"
.venv/bin/hf version
cd - && rm -rf /tmp/test-slm-uv
```

```text
# Przykładowe wyjście (Apple M4 Pro, uv 0.13.10, CPython 3.12.16 arm64)
mlx: 0.33.0 device: Device(gpu, 0) hf: 2.8.0
version=2.8.0
```

Kluczowy fragment to `device: Device(gpu, 0)`. Oznacza on, że MLX automatycznie wykrył układ GPU Apple Silicon przez Metal. Na koniec usunęliśmy `/tmp/test-slm-uv`, bo w docelowej pracy każdy moduł wymagający MLX będzie miał własny, przypięty plik `pyproject.toml` i `uv.lock` w swoim katalogu `code/`.

## 5. Jak pobieramy modele i gdzie leżą ich wagi (cache)

W całej serii obowiązuje twarda zasada: **nigdy nie zapisujemy wag modeli wewnątrz katalogów lekcji ani w repozytorium Git**. Plik [.gitignore](.gitignore) z góry blokuje rozszerzenia `.gguf`, `.safetensors`, `.bin`, `.wav`, `.mp4` oraz katalog `.venv/`.

Zamiast tego wszystkie trzy silniki trzymają pobrane modele we własnym, wspólnym **cache wag** w katalogu domowym. W kolejnych lekcjach przed każdym poleceniem pobierającym model zawsze dostaniesz jego dokładny rozmiar na dysku i prognozowane zużycie RAM, a sam proces pobierania będzie wyglądał na jeden z trzech sposobów:

| Narzędzie | Komenda pobrania | Domyślny katalog cache na macOS | Jak podejrzeć i posprzątać |
|---|---|---|---|
| `llama.cpp` | `llama-cli -hf <autor>/<repo>:<kwant>` (domyślnie `Q4_K_M`) | `~/.cache/huggingface/hub` *(w starszych wydaniach `~/Library/Caches/llama.cpp`)* | `llama-cli --cache-list`; usuwanie przez `hf cache rm` |
| Ollama | `ollama pull <model>:<tag>` | `~/.ollama/models` | `ollama list` oraz `ollama rm <model>:<tag>` |
| MLX / Hugging Face | `hf download <autor>/<repo>` (lub automatycznie przy pierwszym użyciu `mlx_lm`) | `~/.cache/huggingface/hub` | `du -sh ~/.cache/huggingface` oraz `hf cache ls` / `hf cache rm` |

Sprawdź już teraz pusty cache `llama.cpp` (z katalogu `slm-tutorial/`, wewnątrz `nix-shell`):

```console
llama-cli --cache-list
```

```text
# Przykładowe wyjście (przed pobraniem pierwszego modelu)
number of models in cache: 0
```

### Diagnostyka pamięci na macOS

Zanim załadujesz nowy model — szczególnie na profilu **NEO (8 GB)** — warto rzucić okiem na wolną pamięć i jej ciśnienie w systemie:

```console
memory_pressure -Q
```

```text
# Przykładowe wyjście (Apple M4 Pro, 48 GiB RAM, bez uruchomionych modeli)
The system has 51539607552 (3145728 pages with a page size of 16384).
System-wide memory free percentage: 93%
```

Wartość `System-wide memory free percentage` pokazuje procent wolnej pamięci bez konieczności kompresji i zrzucania na dysk. Gdy podczas pracy z modelem spada w okolice kilkunastu procent, macOS zaczyna agresywnie kompresować pamięć i pisać do pliku wymiany (*swap*), co natychmiast objawia się gwałtownym spadkiem prędkości generowania tekstu.

> **W produkcji:** na komputerach z 8 GB RAM uruchamiaj w danym momencie tylko **jeden** model. Jeśli wcześniej testowałeś model przez `ollama serve`, a potem przechodzisz na `llama-server` albo `mlx_lm`, najpierw zwolnij pamięć (`ollama stop <model>` albo zatrzymaj poprzedni serwer).

## 6. Zasada Commercial-Safe (licencje modeli)

Nie każdy model dostępny do pobrania w internecie wolno wbudować w płatną aplikację lub usługę dla klienta. W tej serii korzystamy wyłącznie z modeli, wag, głosów TTS i silników na **licencjach permisywnych** (ang. *permissive open-source license*): **Apache 2.0**, **MIT**, **BSD** oraz **CC0**. Świadomie pomijamy w kodzie i projektach modele z licencjami nakładającymi ograniczenia komercyjne, progi użytkowników lub klauzule zakazujące trenowania pochodnych modeli (takie jak Llama Community License, Gemma Terms of Use, Mistral Research License czy CC-BY-NC).

Przed użyciem nowego modelu w projektach produkcyjnych warto sprawdzać nie tylko kartę modelu oryginalnego, ale też repozytorium konkretnej kopii skwantyzowanej (plik `LICENSE` i rewizję).

### Najczęstsze problemy na starcie (*Troubleshooting*)

Jeśli któryś z pierwszych kroków w kursie zachowa się inaczej niż na zrzutach w lekcjach, sprawdź najpierw te trzy klasyczne przyczyny:
1. **Model nagle zwalnia z 60 tok/s do 1–2 tok/s:** przekroczyłeś limit pamięci GPU Metal i macOS zaczął zrzucać pamięć na dysk (*swap*). Sprawdź `memory_pressure -Q`, zatrzymaj poprzedni serwer (`ollama stop <model>` lub `Ctrl+C` w starym oknie `llama-server`), zmniejsz okno kontekstowe `-c 4096` albo przełącz się na mniejszy profil `SLM_PROFILE=neo`.
2. **Błąd `address already in use` na porcie `8080`, `9931` lub `11434`:** w tle nadal działa poprzednia instancja `llama-server` lub `ollama serve`. Znajdź zajmujący port proces poleceniem `lsof -i :8080` (albo `lsof -i :11434`), zatrzymaj go i uruchom świeży serwer z jawnym `--host 127.0.0.1 --port 8080`.
3. **Szybko kończące się miejsce na dysku:** ten sam model pobrany osobno przez Ollamę i przez Hugging Face (`hf` / `llama-cli -hf`) zapisuje się w dwóch niezależnych katalogach cache (`~/.ollama/models` oraz `~/.cache/huggingface/hub` / `~/Library/Caches/llama.cpp`). Regularnie sprawdzaj rozmiar przez `du -sh ~/.ollama ~/.cache/huggingface ~/Library/Caches/llama.cpp` i usuwaj nieużywane wagi przez `ollama rm` lub `hf cache rm`.

## Ćwiczenia

1. **Błędna nazwa profilu.** Uruchom `SLM_PROFILE=ultra go run .` w katalogu `code/sprawdz_srodowisko`. Jaki kod wyjścia i komunikat zwraca program? Dlaczego program kończy się błędem zamiast cicho przejść na profil `neo`?
2. **Własne nadpisanie modelu.** Uruchom program z katalogu `code/sprawdz_srodowisko` tak, aby zachował budżet profilu `neo`, ale użył modelu `speakleash/Bielik-1.5B-v3.0-Instruct-GGUF`. Po czym poznasz, że nadpisanie zadziałało?
3. **Symulacja pracy na maszynie 8 GB.** Jeśli pracujesz na komputerze z większą pamięcią (np. 48 GB), zastanów się, co pokaże `CzyRAMWystarczy` dla `SLM_PROFILE=pro` na MacBooku Neo (8 GB RAM). Napisz w `code/sprawdz_srodowisko/main_test.go` dodatkowy przypadek sprawdzający zachowanie przy nieznanym RAM-ie (`wykrytyGiB == 0`, np. na Linuksie) i uruchom `go test -v ./...`.

<details><summary>Rozwiązania referencyjne</summary>

1. Polecenie:
   ```console
   SLM_PROFILE=ultra go run .
   ```
   Program wypisuje na `stderr`:
   ```text
   błąd konfiguracji: nieznany SLM_PROFILE="ultra" (dozwolone: neo, pro)
   exit status 1
   ```
   Cichy powrót do `neo` ukryłby literówkę (np. `SLM_PROFILE=prp`), przez co użytkownik na maszynie 48 GB robiłby benchmarki na małym modelu, sądząc, że testuje duży. Jawny błąd od razu przerywa błędną konfigurację.
2. Polecenie:
   ```console
   SLM_PROFILE=neo SLM_MODEL=speakleash/Bielik-1.5B-v3.0-Instruct-GGUF go run .
   ```
   W wyjściu zobaczysz wiersze:
   ```text
   Profil:  neo (budżet na model: 3–4,5 GiB)
   Model:   speakleash/Bielik-1.5B-v3.0-Instruct-GGUF
   ```
   Budżet pamięci nadal odpowiada profilowi `neo`, a nazwa modelu pochodzi ze zmiennej `SLM_MODEL`.
3. Na maszynie z 8 GiB RAM funkcja `CzyRAMWystarczy(8.0, profile["pro"])` zwraca `false` (bo `8.0 + 0.5 < 24`), więc program wypisuje na `stderr` ostrzeżenie, że profil `pro` przekracza dostępną pamięć. Dla `wykrytyGiB == 0` funkcja celowo zwraca `true`, aby brak implementacji `sysctl` na innym systemie operacyjnym nie generował fałszywego alarmu. Przypadek testowy do dopisania w `TestCzyRAMWystarczy`:
   ```go nocheck
   if !CzyRAMWystarczy(0, profile["pro"]) {
   	t.Errorf("nieznany RAM (0) nie powinien zgłaszać braku pamięci")
   }
   ```
   Po dopisaniu `go test -v ./...` przechodzi z wynikiem `PASS`.

</details>

## Ściągawka

| Zadanie | Polecenie |
|---|---|
| Wejście do środowiska modułu | `nix-shell` (w katalogu modułu) |
| Sprawdzenie GPU Metal w `llama.cpp` | `llama-cli --list-devices` |
| Przełączenie na profil PRO / własny model | `SLM_PROFILE=pro ...` / `SLM_MODEL=...` |
| Utworzenie środowiska Python arm64 (MLX) | `uv venv --python 3.12 .venv` |
| Lista modeli w cache `llama.cpp` / Ollama | `llama-cli --cache-list` / `ollama list` |
| Sprawdzenie ciśnienia pamięci w macOS | `memory_pressure -Q` |

## Podsumowanie

1. Narzędzia CLI i silniki inferencji (`go`, `uv`, `llama-cpp`, `ollama`, `ffmpeg`, `sqlite`, `jq`) uruchamiamy powtarzalnie przez `shell.nix`, a pakiety Apple Metal/MLX izolujemy w `.venv` zarządzanym przez `uv`.
2. Każdy przykład w serii obsługuje dwa profile sprzętowe (`SLM_PROFILE=neo` domyślnie dla 8 GB RAM oraz `pro` dla 48 GB RAM) i opcjonalne `SLM_MODEL` bez edycji kodu.
3. Na Apple Silicon GPU Metal korzysta z pamięci zunifikowanej, ale macOS ogranicza jej część dla GPU do około 75–80% całkowitego RAM-u — przed załadowaniem dużego modelu warto sprawdzić `llama-cli --list-devices` i `memory_pressure -Q`.
4. Wagi modeli nigdy nie trafiają do repozytorium Git; żyją w systemowych katalogach cache (`~/Library/Caches/llama.cpp`, `~/.ollama/models`, `~/.cache/huggingface/hub`).
5. Cała seria opiera się wyłącznie na modelach i narzędziach z licencjami permisywnymi (Apache 2.0 / MIT / BSD / CC0).

<!-- nawigacja -->

---

**Następny moduł:** [Moduł 1: Fundamenty teoretyczne SLM](01-fundamenty-teoretyczne/README.md) · [Spis treści serii](README.md)
