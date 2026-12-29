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
