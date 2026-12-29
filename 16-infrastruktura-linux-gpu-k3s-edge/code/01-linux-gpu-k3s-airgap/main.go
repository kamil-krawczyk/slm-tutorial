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
