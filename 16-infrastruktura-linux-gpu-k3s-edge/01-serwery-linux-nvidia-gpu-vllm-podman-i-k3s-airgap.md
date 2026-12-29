---
id: slm-16-01
title: Serwerownie Air-Gapped — Linux + NVIDIA GPU (vLLM / TensorRT-LLM), sizing VRAM i manifesty K3s
difficulty: Zaawansowany
section: Faza B2B i Sovereign Air-Gap — Bezpieczeństwo i utrzymanie on-premise
prerequisites:
  - ../15-day2-operations-on-premise/03-integracja-soc-siem-cef-i-alerty-ai.md
---

# 1. Serwerownie Air-Gapped: Linux + NVIDIA GPU (`vLLM` / TensorRT-LLM), sizing VRAM i manifesty Podman/K3s

## Informacje o module

- **Poziom trudności:** Zaawansowany.
- **Wymagania wstępne:** [Moduł 3: Silniki inferencji](../03-ekosystem-i-optymalizacja/02-silniki-inferencji.md) oraz [Moduł 14: Push-Based Air-Gap](../14-supply-chain-i-governance-modeli/03-bezpieczenstwo-formatow-redteam-push-airgap-i-dioda-danych.md).
- **Cele nauki:** Po tej lekcji potrafisz:
  1. Dobrać silnik inferencji dla serwerów Linux + NVIDIA GPU (`vLLM`, `TensorRT-LLM`, `llama.cpp CUDA`, `ONNX Runtime`) oraz policzyć wymagany VRAM i liczbę kart z redundancją **HA `N+1`** dla kwantyzacji `FP16`, `FP8` i `AWQ`.
  2. Wygenerować i zweryfikować automatycznie utwardzony manifest **K3s / Kubernetes Air-Gapped** (`imagePullPolicy: Never`, digest `@sha256:`, `readOnlyRootFilesystem`, blokada egress `egress: []`, wyłączona telemetria `HF_HUB_OFFLINE=1` i `VLLM_DO_NOT_TRACK=1`).

---

Apple Silicon (`M4 Pro` / `Mac Studio`) jest znakomitą stacją roboczą dla programisty, świetnie sprawdza się w prototypowaniu i w małych zespołach (5–15 osób). Jednak w serwerowniach wojskowych, bankowych, energetycznych i rządowych (enklawy niejawne, szafy rack 19", certyfikowany sprzęt z gwarancją NBD i zasilaczami redundantnymi) standardem produkcyjnym jest **utwardzony Linux (RHEL / Rocky Linux / Ubuntu LTS z SELinux lub AppArmor i trybem FIPS) + serwerowe karty NVIDIA GPU** (NVIDIA L40S 48 GiB, RTX 6000 Ada 48 GiB, A100/H100 80 GiB) uruchamiane pod kontrolą **rootless Podmana** lub lekkiego klastra **K3s**.

W tej lekcji przejdziemy przez trzy filary infrastruktury serwerowej air-gapped: dobór silnika inferencji CUDA, precyzyjny sizing pamięci VRAM z redundancją `N+1` (oraz pułapki wielokartowego *Tensor Parallelism*), a na końcu konfigurację utwardzonych kontenerów i manifestów K3s, które nie wykonają ani jednego zapytania sieciowego poza klaster.

## 1. Dobór silnika inferencji na Linux + NVIDIA GPU

W środowisku Linux + CUDA wybór silnika inferencji ma bezpośredni wpływ zarówno na liczbę obsługiwanych równolegle użytkowników, jak i na **powierzchnię ataku** (liczba zależności, które musisz zaudytować i spakować do paczki air-gap z Modułu 14):

| Silnik (Linux + CUDA) | Najlepsze zastosowanie | Format wag i kwantyzacja | Złożoność / powierzchnia ataku |
| :--- | :--- | :--- | :--- |
| **`vLLM`** (Apache 2.0) | Domyślny serwer wielodostępny (20–100+ użytkowników): **PagedAttention** (zero fragmentacji KV Cache) + **Continuous Batching** + Prefix Caching | `safetensors` (`BF16`, `FP8` na Ada/Hopper, `AWQ`/`GPTQ` na Ampere) | Średnia/wysoka (Python + PyTorch + CUDA → pełny obraz OCI z przypiętym `@sha256:`) |
| **`TensorRT-LLM`** (Apache 2.0) | Maksymalna przepustowość i najniższa latencja na jednorodnej flocie kart NVIDIA (H100/L40S/Jetson) | Kompilowane silniki `.engine` (związane z **konkretnym modelem GPU i wersją CUDA/TensorRT**) | Wysoka (wymaga osobnego kroku kompilacji silnika na identycznej karcie GPU przed wdrożeniem!) |
| **`llama.cpp` (CUDA)** (MIT) | Proste wdrożenia single-binary w enklawach o najwyższym rygorze audytu (5–25 użytkowników), zero Pythona i PyTorcha | `GGUF` (`Q4_K_M`, `Q6_K`, `Q8_0`) | **Minimalna** (pojedynczy plik binarny C++ + biblioteki CUDA → najłatwiejszy audyt SBOM) |
| **`ONNX Runtime`** (MIT) | Modele towarzyszące: embeddingi do RAG, rerankery, klasyfikatory Prompt Injection i PII | `ONNX` (`INT8` / `FP16`) | Niska (lekki runtime C++/Go bez pełnego stosu PyTorch) |

> **Ważna uwaga sprzętowa dotycząca `FP8` vs `AWQ`:** sprzętowa akceleracja obliczeń `FP8` działa natywnie na architekturze **Ada Lovelace** (NVIDIA L40S, RTX 6000 Ada — *compute capability 8.9*) oraz **Hopper / Blackwell** (H100, H200 — `>= 9.0`). Jeśli serwerownia klienta posiada starsze karty **Ampere** (A100 / A40 — `8.0`/`8.6`), zamiast `FP8` wybierz kwantyzację 4-bitową **`AWQ`** (ok. `0,55` bajta na parametr), która na Ampere ma znacznie lepsze kernele i mniejszy ślad pamięciowy.

## 2. Matematyka VRAM, Tensor Parallelism (NVLink vs PCIe) i redundancja HA `N+1`

Najczęstszy błąd przy wycenie serwerów GPU dla klienta on-premise to liczenie wyłącznie rozmiaru pliku wag („model 32B w FP8 waży 32 GB, więc zmieści się na karcie 32 GB!”). Na produkcji taki serwer natychmiast zakończy pracę błędem `CUDA Out of Memory` przy pierwszym równoległym zapytaniu.

Realne zapotrzebowanie VRAM składa się z **trzech składników** i **obowiązkowego marginesu bezpieczeństwa**:
1. **Wagi modelu (`WagiGiB`):** `(ParametryMld × 10^9 × BajtyNaWage) / 1024^3` (zwróć uwagę na przeliczenie miliardów parametrów dziesiętnych na binarne GiB!). Dla 32B: w `FP16` (`2,0 B`) to `59,60 GiB`, w `FP8` (`1,0 B`) to `29,80 GiB`, a w `AWQ` (`0,55 B`) ok. `16,39 GiB`.
2. **Pula KV Cache (`RownolegleSloty × KVCacheNaSlotGiB`):** każdy aktywny użytkownik z oknem kontekstu 8k–16k rezerwuje pamięć na klucze i wartości (zależnie od liczby warstw i współczynnika GQA — z [Modułu 1, Lekcja 2](../01-fundamenty-teoretyczne/02-transformer-tokeny-kv-cache.md) — dla klasy 14B–32B z GQA i kontekstem 8k to rząd `0,25–0,40 GiB` na slot). Dla 24 równoległych slotów po `0,35 GiB` daje to `8,40 GiB`.
3. **Narzut CUDA i aktywacji (`NarzutCUDAGiB`):** sam kontekst CUDA, bufory aktywacji fazy *prefill* oraz tablice *CUDA Graphs* w `vLLM` zajmują typowo **`2,5–3,5 GiB`** na kartę.
4. **Margines 10% (`--gpu-memory-utilization 0.90`):** w `vLLM` zostawiamy 10% bufora w VRAM karty na szczytowe alokacje i fragmentację sterownika, czyli z karty **NVIDIA L40S (48 GiB)** planujemy użytecznie **`43,2 GiB`**.

Spójrz na różnicę, którą pokazuje nasz kalkulator `PoliczPojemnoscGPU` dla tego samego modelu **Qwen3-32B** (24 sloty KV, `2,5 GiB` narzutu) na kartach **L40S 48 GiB**:

| Wariant modelu | Wagi (GiB) | KV Cache (24 sloty) | Narzut CUDA | Łącznie VRAM | Minimum kart L40S | Z redundancją HA (`N+1`) |
| :--- | ---: | ---: | ---: | ---: | :---: | :---: |
| **32B FP8** (`1,0 B/param`) | 29,80 | 8,40 | 2,50 | **40,70 GiB** | **1 karta** | **2 karty** |
| **32B FP16** (`2,0 B/param`) | 59,60 | 8,40 | 2,50 | **70,50 GiB** | **2 karty** | **3 karty** |

### Pułapka wielokartowa: Tensor Parallelism (`TP=2`) na PCIe vs niezależne repliki

Gdy model nie mieści się na jednej karcie (jak 32B w FP16 na L40S), `vLLM` może rozciąć warstwy między dwie karty przez **Tensor Parallelism (`--tensor-parallel-size 2`)**. Musisz jednak znać dwie pułapki produkcyjne takiego rozwiązania:
- **Wąskie gardło magistrali PCIe:** przy `TP=2` po każdej warstwie Transformera karty muszą wymieniać wektory aktywacji operacją *All-Reduce*. Na serwerach z mostkiem **NVLink** (np. SXM H100 — 900 GB/s) narzut jest minimalny; na standardowych kartach rackowych wpiętych w **PCIe Gen4** (~32 GB/s) komunikacja potrafi zjeść znaczną część zysku i zwiększyć latencję.
- **Dostępność (HA):** jeśli jedna para kart działa jako `TP=2`, awaria pojedynczej karty unieruchamia cały model. Dlatego **złota zasada serwerowni on-premise** brzmi: jeśli model mieści się na 1 karcie w `FP8` lub `AWQ` (bez mierzalnej utraty jakości w Twoich Evals z Modułu 11!), uruchom **dwie niezależne repliki po 1 GPU** za lokalnym load balancerem. Zyskujesz jednocześnie 2× większą przepustowość i pełną odporność na awarię pojedynczej karty lub węzła (`N+1`)!

## 3. Utwardzony *rootless Podman* (CDI) oraz K3s Air-Gapped — pułapki wdrożeniowe

W sieciach niejawnych unikamy klasycznego demona Docker działającego jako `root` (przejęcie demona = `root` na całym hoście). Zamiast tego dominują dwa podejścia:
1. **Pojedynczy serwer GPU → *rootless Podman* + NVIDIA CDI:**
   - Zamiast starych hooków OCI używasz specyfikacji **CDI (*Container Device Interface*)**: na hoście Linux generujesz raz opis urządzeń (`sudo nvidia-ctk cdi generate --output=/etc/cdi/nvidia.yaml`), a następnie uruchamiasz serwer inferencji jako zwykły użytkownik nieuprzywilejowany z odciętą siecią (`--network=none` lub wewnętrzna sieć enklawy), systemem plików tylko do odczytu (`--read-only`) i przypiętym wolumenem wag `:ro,Z` (etykieta SELinux).
2. **Klaster 2+ węzłów HA → K3s w trybie Air-Gapped:**
   - Lekki Kubernetes (**K3s**) świetnie nadaje się do enklaw, ponieważ działa jako pojedyncza binarka i potrafi ładować obrazy kontenerów prosto z lokalnego katalogu `/var/lib/rancher/k3s/agent/images/*.tar` bez żadnego połączenia z internetem.

Typowy, w pełni odcięty zestaw flag startowych dla `vLLM` w kontenerze air-gapped wygląda następująco:
- `--model /models/qwen3-32b-fp8` (lokalna ścieżka z wolumenu `readOnly: true`, nigdy nazwa repozytorium Hugging Face!),
- `--gpu-memory-utilization 0.90` oraz `--max-model-len 8192` (twardy sufit KV Cache chroniący przed OOM),
- `--disable-log-requests` (zapobiega zrzucaniu surowych treści tajnych promptów do stdout kontenera!),
- zmienne środowiskowe `HF_HUB_OFFLINE=1`, `TRANSFORMERS_OFFLINE=1`, `VLLM_DO_NOT_TRACK=1`, `DO_NOT_TRACK=1`.

### Trzy krytyczne pułapki K3s Air-Gapped, o których trzeba pamiętać na produkcji

1. **Pułapka `imagePullPolicy`:** domyślnie dla tagu `:latest` kubelet ustawia `Always`, co w odciętej sieci natychmiast kończy się `ImagePullBackOff` przy każdym restarcie poda. W manifestach air-gapped **zawsze** łączysz niezmienny digest `@sha256:...` z `imagePullPolicy: Never` (lub `IfNotPresent` wyłącznie przy lokalnym rejestrze `zot`/`Harbor` dostępnym po mTLS).
2. **Pułapka `NetworkPolicy` na domyślnym CNI:** samo utworzenie obiektu `kind: NetworkPolicy` z `egress: []` w Kubernetesie **nie zadziała, jeśli zainstalowana wtyczka sieciowa CNI nie obsługuje egzekwowania polityk** (np. sam goły Flannel bez kontrolera `kube-router`, Calico lub Cilium)! Zawsze weryfikuj blokadę czynnym testem z uruchomionego poda (próba połączenia na zewnętrzne IP i port DNS 53 musi zostać odrzucona z timeoutem/odmową).
3. **Pułapka `readOnlyRootFilesystem: true` w kontenerach PyTorch / `vLLM`:** ustawienie systemu plików kontenera tylko do odczytu skutecznie blokuje modyfikację binarek przez atakującego, ale biblioteki CUDA/PyTorch/Triton potrzebują katalogów tymczasowych (`/tmp`, `/dev/shm` dla pamięci dzielonej NCCL i cache kompilacji kerneli). W pełnym manifeście produkcyjnym montujesz więc dla `/tmp` i `/dev/shm` osobne wolumeny `emptyDir` (w RAM z limitem `sizeLimit` i opcją `noexec` gdzie to możliwe), zachowując główny system plików w trybie `readOnly`.

```mermaid
flowchart LR
    R["Lokalny rejestr OCI (zot/Harbor offline)"] -->|"digest @sha256: + imagePullPolicy: Never"| P["Pod vLLM (non-root, readOnlyRootFS, drop ALL)"]
    W["Wolumen wag /models (read-only, SHA-256)"] --> P
    NP["NetworkPolicy (Cilium/Calico/kube-router): egress: []"] -.->|"blokuje kazdy pakiet wychodzacy"| P
```

## 4. Kompletny kod w Go — omówienie i weryfikacja

Poniższy pakiet `01-linux-gpu-k3s-airgap` zawiera dwa narzędzia gotowe do włączenia w lokalny potok CI/CD enklawy:
- **`PoliczPojemnoscGPU`** — wyznacza dokładną objętość wag w GiB, budżet KV Cache, łączny VRAM (z 10% marginesem `0.90`) oraz minimalną i odporną na awarię (`KartHA = KartMin + 1`) liczbę kart NVIDIA.
- **`GenerujManifestK3sAirGap` i `AudytujManifestAirGap`** — generuje utwardzony manifest `Deployment` + `NetworkPolicy (egress: [])` i odmawia wygenerowania manifestu z mutowalnym tagiem `:latest`, a następnie statycznie audytuje wynikowy YAML pod kątem wszystkich 7 wymogów sieci niejawnej.

```go
// plik: 01-linux-gpu-k3s-airgap/go.mod
module linux_gpu_k3s_airgap

go 1.24
```

```go
// plik: 01-linux-gpu-k3s-airgap/main.go
package main

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// SpecyfikacjaModeluGPU opisuje parametry modelu uruchamianego na vLLM / TensorRT-LLM / CUDA.
type SpecyfikacjaModeluGPU struct {
	Nazwa             string
	ParametryMld      float64 // np. 14.0 lub 32.0 lub 70.0
	BajtyNaWage       float64 // FP16=2.0, FP8=1.0, AWQ/Q4=0.55
	RownolegleSloty   int     // np. 16 lub 32 uzytkownikow naraz
	KVCacheNaSlotGiB  float64 // np. 0.35 GiB dla okna 8k z GQA
	NarzutCUDAGiB     float64 // bufor aktywacji i runtime (~2.5 GiB)
}

// WynikSizinguGPU zawiera policzone zapotrzebowanie VRAM i liczbe kart z redundancja HA (N+1).
type WynikSizinguGPU struct {
	WagiGiB        float64
	KVCacheGiB     float64
	LacznieVRAMGiB float64
	KartMin        int
	KartHA         int // N+1 dla przetrwania awarii pojedynczej karty/wezla
}

// PoliczPojemnoscGPU wyznacza minimalna oraz odporna na awarie (HA N+1) liczbe kart NVIDIA.
func PoliczPojemnoscGPU(spec SpecyfikacjaModeluGPU, vramKartyGiB float64) (WynikSizinguGPU, error) {
	if spec.ParametryMld <= 0 || spec.BajtyNaWage <= 0 || vramKartyGiB <= 0 {
		return WynikSizinguGPU{}, errors.New("parametry modelu i VRAM karty musza byc dodatnie")
	}
	wagi := (spec.ParametryMld * 1e9 * spec.BajtyNaWage) / (1024 * 1024 * 1024)
	kv := float64(spec.RownolegleSloty) * spec.KVCacheNaSlotGiB
	lacznie := wagi + kv + spec.NarzutCUDAGiB
	// Zostawiamy 10% bezpiecznego marginesu w VRAM karty (gpu-memory-utilization=0.90 w vLLM)
	uzyteczneNaKarte := vramKartyGiB * 0.90
	kartMin := int(math.Ceil(lacznie / uzyteczneNaKarte))
	if kartMin < 1 {
		kartMin = 1
	}
	return WynikSizinguGPU{
		WagiGiB:        math.Round(wagi*100) / 100,
		KVCacheGiB:     math.Round(kv*100) / 100,
		LacznieVRAMGiB: math.Round(lacznie*100) / 100,
		KartMin:        kartMin,
		KartHA:         kartMin + 1,
	}, nil
}

// KonfigK3sVLLM opisuje wdrozenie lokalnego serwera vLLM w odcietym klastrze K3s/Kubernetes.
type KonfigK3sVLLM struct {
	NazwaUslugi     string
	ObrazOCIDigest  string // np. registry.local:5000/vllm/vllm-openai@sha256:...
	SciezkaWagHosta string // wolumen read-only z wagami zweryfikowanymi SHA-256
	LimitGPU        int
}

// GenerujManifestK3sAirGap tworzy manifest Deployment + NetworkPolicy (zero egress do internetu).
func GenerujManifestK3sAirGap(cfg KonfigK3sVLLM) (string, error) {
	if !strings.Contains(cfg.ObrazOCIDigest, "@sha256:") {
		return "", errors.New("obraz OCI w sieci air-gapped musi byc przypiety przez @sha256:")
	}
	if cfg.LimitGPU < 1 {
		return "", errors.New("wymagana co najmniej 1 karta GPU")
	}
	manifest := fmt.Sprintf(`apiVersion: apps/v1
kind: Deployment
metadata:
  name: %s
spec:
  replicas: 1
  template:
    spec:
      containers:
        - name: vllm
          image: %s
          imagePullPolicy: Never
          env:
            - name: HF_HUB_OFFLINE
              value: "1"
            - name: TRANSFORMERS_OFFLINE
              value: "1"
            - name: VLLM_DO_NOT_TRACK
              value: "1"
            - name: DO_NOT_TRACK
              value: "1"
          securityContext:
            runAsNonRoot: true
            readOnlyRootFilesystem: true
            allowPrivilegeEscalation: false
            capabilities:
              drop: ["ALL"]
          resources:
            limits:
              nvidia.com/gpu: "%d"
          volumeMounts:
            - name: model-weights
              mountPath: /models
              readOnly: true
      volumes:
        - name: model-weights
          hostPath:
            path: %s
---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: %s-deny-all-egress
spec:
  policyTypes: ["Egress"]
  egress: []
`, cfg.NazwaUslugi, cfg.ObrazOCIDigest, cfg.LimitGPU, cfg.SciezkaWagHosta, cfg.NazwaUslugi)
	return manifest, nil
}

// AudytujManifestAirGap sprawdza, czy manifest K3s spelnia twarde reguly sieci niejawnej.
func AudytujManifestAirGap(yamlText string) []string {
	wymagane := []string{
		"@sha256:",
		"imagePullPolicy: Never",
		"HF_HUB_OFFLINE",
		"VLLM_DO_NOT_TRACK",
		"readOnlyRootFilesystem: true",
		"allowPrivilegeEscalation: false",
		"egress: []",
	}
	var braki []string
	for _, w := range wymagane {
		if !strings.Contains(yamlText, w) {
			braki = append(braki, fmt.Sprintf("brak wymaganego zapisu air-gap: %s", w))
		}
	}
	return braki
}

func main() {
	fmt.Println("Kalkulator VRAM NVIDIA GPU i generator manifestow K3s Air-Gapped gotowy.")
}
```

```go
// plik: 01-linux-gpu-k3s-airgap/main_test.go
package main

import "testing"

func TestPoliczPojemnoscGPUDlaQwen32BFP8NaL40S(t *testing.T) {
	spec := SpecyfikacjaModeluGPU{
		Nazwa:            "Qwen3-32B-FP8",
		ParametryMld:     32.0,
		BajtyNaWage:      1.0, // FP8 = ~1 bajt/parametr
		RownolegleSloty:  24,
		KVCacheNaSlotGiB: 0.35,
		NarzutCUDAGiB:    2.5,
	}
	// Karta NVIDIA L40S ma 48 GiB VRAM (uzyteczne 90% = 43.2 GiB) -> 1 karta wystarczy + 1 HA!
	wynik, err := PoliczPojemnoscGPU(spec, 48.0)
	if err != nil {
		t.Fatalf("PoliczPojemnoscGPU: %v", err)
	}
	if wynik.KartMin != 1 || wynik.KartHA != 2 {
		t.Fatalf("dla 32B FP8 (~40.7 GiB) na L40S 48 GiB oczekiwano min=1, HA=2; otrzymano %+v", wynik)
	}

	// Ten sam model 32B w FP16 (~70 GiB) wymaga juz 2 kart L40S (+1 HA = 3)
	spec.BajtyNaWage = 2.0
	wynikFP16, err := PoliczPojemnoscGPU(spec, 48.0)
	if err != nil {
		t.Fatalf("PoliczPojemnoscGPU FP16: %v", err)
	}
	if wynikFP16.KartMin != 2 || wynikFP16.KartHA != 3 {
		t.Fatalf("dla 32B FP16 na L40S oczekiwano min=2, HA=3; otrzymano %+v", wynikFP16)
	}
}

func TestGenerujIAudytujManifestK3sAirGap(t *testing.T) {
	_, err := GenerujManifestK3sAirGap(KonfigK3sVLLM{
		NazwaUslugi:     "vllm-tajne",
		ObrazOCIDigest:  "registry.local:5000/vllm:latest",
		SciezkaWagHosta: "/srv/models/qwen3",
		LimitGPU:        1,
	})
	if err == nil {
		t.Fatalf("tag :latest bez @sha256: musi zostac odrzucony!")
	}

	manifest, err := GenerujManifestK3sAirGap(KonfigK3sVLLM{
		NazwaUslugi:     "vllm-tajne",
		ObrazOCIDigest:  "registry.local:5000/vllm@sha256:112233445566",
		SciezkaWagHosta: "/srv/models/qwen3-32b-fp8",
		LimitGPU:        1,
	})
	if err != nil {
		t.Fatalf("GenerujManifestK3sAirGap: %v", err)
	}
	braki := AudytujManifestAirGap(manifest)
	if len(braki) != 0 {
		t.Fatalf("manifest nie przeszedl audytu air-gap: %v", braki)
	}
}
```

### Co weryfikują testy jednostkowe

- `TestPoliczPojemnoscGPUDlaQwen32BFP8NaL40S` dowodzi różnicy kosztowej między `FP8` (1 karta + 1 HA = 2 karty L40S) a `FP16` (2 karty + 1 HA = 3 karty L40S) dla tego samego modelu 32B.
- `TestGenerujIAudytujManifestK3sAirGap` potwierdza odrzucenie mutowalnego tagu `registry.local:5000/vllm:latest` oraz pełne przejście audytu 7 reguł air-gap (`@sha256:`, `imagePullPolicy: Never`, `HF_HUB_OFFLINE`, `VLLM_DO_NOT_TRACK`, `readOnlyRootFilesystem: true`, `allowPrivilegeEscalation: false`, `egress: []`).

Szczegóły weryfikacji w [dzienniku weryfikacji](weryfikacja/01-serwery-linux-nvidia-gpu-vllm-podman-i-k3s-airgap.md).

## Ćwiczenia

1. **Sizing 70B w AWQ na H100 80 GiB:** Oblicz za pomocą `PoliczPojemnoscGPU`, ile kart NVIDIA H100 80 GiB potrzeba dla modelu 70B w kwantyzacji 4-bit AWQ (`BajtyNaWage = 0.55`, 32 sloty KV po `0.40 GiB`, narzut `3.0 GiB`). Co się stanie, jeśli ten sam model uruchomisz na kartach L40S 48 GiB?
2. **Dlaczego `imagePullPolicy: Never`:** Co stanie się w odciętej sieci K3s podczas restartu poda, jeśli zostawisz domyślne `imagePullPolicy: Always`?
3. **Pułapka pustego `NetworkPolicy`:** Wygenerowałeś manifest z `egress: []` i przeszedł on `AudytujManifestAirGap`, ale mimo to z wnętrza poda udało się wysłać pakiet UDP na zewnętrzny adres IP. Podaj najczęstszą przyczynę w K3s/Kubernetes i jak ją usunąć.

<details>
<summary>Rozwiązania referencyjne</summary>

1. **Wynik dla 70B AWQ na H100 vs L40S:**
   - Wagi: `70e9 * 0.55 / 1024^3 ≈ 35,86 GiB`, KV Cache: `32 * 0,40 = 12,80 GiB`, narzut `3,00 GiB` → łącznie **`~51,66 GiB`**.
   - Na **H100 80 GiB** (90% użyteczne = `72 GiB`): wystarczy **1 karta** (2 karty pod HA `N+1` jako dwie niezależne repliki!).
   - Na **L40S 48 GiB** (90% użyteczne = `43,2 GiB`): `51,66 > 43,2`, więc potrzebujesz **2 kart minimum** (Tensor Parallelism `TP=2`, a pod pełne HA na poziomie pary kart — 2 par, czyli 4 kart, albo zmniejszenia liczby równoległych slotów KV poniżej 11).
2. **Ryzyko `Always` w air-gap:**
   - Przy `Always` kubelet przed każdym uruchomieniem kontenera próbuje skontaktować się z rejestrem OCI, żeby zweryfikować digest, nawet jeśli identyczny obraz jest już w lokalnym cache węzła. W odciętej sieci (lub przy chwilowej niedostępności rejestru) prowadzi to do błędu `ImagePullBackOff` i przestoju usługi.
3. **CNI bez kontrolera `NetworkPolicy`:**
   - Sam obiekt `NetworkPolicy` w API Kubernetesa jest wyłącznie deklaracją — egzekwuje go dopiero wtyczka sieciowa CNI. Jeśli klaster został uruchomiony z gołym Flannelem bez kontrolera polityk (np. wyłączony `kube-router` w K3s albo brak Calico/Cilium), reguły `egress: []` są po cichu ignorowane. Rozwiązaniem jest włączenie wbudowanego kontrolera polityk sieciowych w K3s (lub instalacja **Cilium / Calico** w trybie offline) oraz dodanie do testów odbiorczych aktywnego sprawdzenia blokady ruchu wychodzącego z poda.

</details>

## Ściągawka

| Zasada serwerowa Air-Gap | Konkretna flaga / reguła |
| :--- | :--- |
| Obraz OCI | `registry.local/img@sha256:...` + `imagePullPolicy: Never` |
| Brak telemetrii i wycieku w logach | `HF_HUB_OFFLINE=1`, `TRANSFORMERS_OFFLINE=1`, `VLLM_DO_NOT_TRACK=1`, `DO_NOT_TRACK=1`, `--disable-log-requests` |
| Sizing i stabilność VRAM | `--gpu-memory-utilization 0.90`, `--max-model-len 8192`, HA `N+1` (preferuj niezależne repliki 1-GPU nad `TP=2` po PCIe) |
| Izolacja sieciowa | `NetworkPolicy` z `egress: []` (egzekwowane przez `kube-router`/Cilium/Calico) lub `podman run --network=none` |
| Utwardzenie kontenera | `runAsNonRoot: true`, `readOnlyRootFilesystem: true` (+ `emptyDir` na `/tmp` i `/dev/shm`), `capabilities.drop: ["ALL"]` |

## Podsumowanie

1. Serwerowe wdrożenia on-premise w sektorze obronnym i regulowanym opierają się na **hardened Linux + NVIDIA GPU (`vLLM`, `TensorRT-LLM` lub `llama.cpp CUDA`)**, wymiarowanych z 10% marginesem VRAM, pełnym budżetem KV Cache i redundancją `N+1`.
2. Zawsze kiedy model mieści się na 1 karcie (np. 32B w `FP8` na L40S 48 GiB), dwie niezależne repliki 1-GPU są szybsze i bardziej odporne na awarie niż rozcinanie modelu przez *Tensor Parallelism* na magistrali PCIe.
3. Manifesty **K3s / Podman Air-Gapped** muszą wymuszać digesty `@sha256:`, `imagePullPolicy: Never`, system plików `read-only`, wyłączoną telemetrię oraz aktywnie zweryfikowaną blokadę egress (`egress: []`).

---

**Poprzednia lekcja:** [Moduł 15, Lekcja 3: Integracja SOC/SIEM (CEF) i alerty AI](../15-day2-operations-on-premise/03-integracja-soc-siem-cef-i-alerty-ai.md) · **Następna lekcja:** [2. Taktyczny Edge: SWaP-C, DIL i routing 100% lokalny](02-taktyczny-edge-swap-c-dil-i-routing-lokalny.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
