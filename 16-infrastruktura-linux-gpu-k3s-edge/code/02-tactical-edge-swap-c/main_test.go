// plik: 02-tactical-edge-swap-c/main_test.go
package main

import "testing"

func TestOcenBudzetSWaPCDobieraModelICzasBaterii(t *testing.T) {
	jetsonNano := ProfilWezlaEdge{
		Nazwa:           "Jetson Orin Nano 8GB (plecak taktyczny)",
		RAMGiB:          8,
		LimitMocyWat:    15,
		PojemnoscBatWh:  150,
		WymaganyCzasGod: 8,
	}
	rek := OcenBudzetSWaPC(jetsonNano)
	if rek.ZalecanyModel != "Qwen3-4B-Q4_K_M" || !rek.MiesciSieWBudzecie {
		t.Fatalf("oczekiwano 4B mieszczacego sie w 8h pracy na 150Wh, otrzymano: %+v", rek)
	}

	jetsonAGXZaMalaBat := ProfilWezlaEdge{
		Nazwa:           "Jetson Orin AGX 64GB na malej baterii",
		RAMGiB:          64,
		LimitMocyWat:    60,
		PojemnoscBatWh:  150,
		WymaganyCzasGod: 8,
	}
	rekAGX := OcenBudzetSWaPC(jetsonAGXZaMalaBat)
	if rekAGX.MiesciSieWBudzecie {
		t.Fatalf("50W na baterii 150Wh nie wystarczy na 8h — budzet musi zwrocic false: %+v", rekAGX)
	}
}

func TestRouterDILBezChmury(t *testing.T) {
	if got := WybierzWarstweDIL(0.95, 0.90, false); got != WarstwaEdge4B {
		t.Fatalf("wysoka pewnosc powinna zostac na edge 4B, otrzymano %s", got)
	}
	if got := WybierzWarstweDIL(0.72, 0.90, true); got != WarstwaSerwerLAN32B {
		t.Fatalf("niska pewnosc przy aktywnym LAN powinna eskalowac na lokalny serwer 32B, otrzymano %s", got)
	}
	if got := WybierzWarstweDIL(0.72, 0.90, false); got != WarstwaEskalacjaHITL {
		t.Fatalf("brak LAN + niska pewnosc w DIL musi trafic do operatora HITL (zero chmury!), otrzymano %s", got)
	}
}
