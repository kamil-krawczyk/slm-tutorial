// plik: 02-tactical-edge-swap-c/main.go
package main

import (
	"fmt"
	"math"
)

// ProfilWezlaEdge opisuje taktyczne urzadzenie brzegowe pod rygorem SWaP-C (Size, Weight, Power).
type ProfilWezlaEdge struct {
	Nazwa           string
	RAMGiB          float64
	LimitMocyWat    float64 // np. 15W (Jetson Orin Nano) lub 60W (Jetson Orin AGX)
	PojemnoscBatWh  float64 // 0 oznacza zasilanie stale/agregat
	WymaganyCzasGod float64
}

// RekomendacjaSWaPC zwraca dobrany rozmiar lokalnego modelu i szacowany czas pracy na baterii.
type RekomendacjaSWaPC struct {
	ZalecanyModel     string
	SzacowanyCzasGod  float64
	MiesciSieWBudzecie bool
}

// OcenBudzetSWaPC dobiera profil SLM do ograniczen RAM, mocy (W) i pojemnosci akumulatora (Wh).
func OcenBudzetSWaPC(p ProfilWezlaEdge) RekomendacjaSWaPC {
	var model string
	var poborW float64
	switch {
	case p.RAMGiB >= 48 && p.LimitMocyWat >= 50:
		model = "Qwen3-14B-Q4_K_M (lub 32B IQ4)"
		poborW = 50.0
	case p.RAMGiB >= 16 && p.LimitMocyWat >= 25:
		model = "Qwen3-8B-Q4_K_M"
		poborW = 25.0
	case p.RAMGiB >= 8 && p.LimitMocyWat >= 12:
		model = "Qwen3-4B-Q4_K_M"
		poborW = 12.0
	default:
		model = "Qwen3-1.7B-Q4_K_M"
		poborW = 7.0
	}

	if p.PojemnoscBatWh <= 0 {
		return RekomendacjaSWaPC{
			ZalecanyModel:      model,
			SzacowanyCzasGod:   0,
			MiesciSieWBudzecie: true,
		}
	}
	// Zakladamy 85% efektywnej pojemnosci akumulatora w terenie
	czas := math.Round(((p.PojemnoscBatWh*0.85)/poborW)*100) / 100
	return RekomendacjaSWaPC{
		ZalecanyModel:      model,
		SzacowanyCzasGod:   czas,
		MiesciSieWBudzecie: czas >= p.WymaganyCzasGod,
	}
}

// DecyzjaRoutinguDIL opisuje trzystopniowy routing w 100% lokalny (ZERO chmury / internetu).
type DecyzjaRoutinguDIL string

const (
	WarstwaEdge4B       DecyzjaRoutinguDIL = "EDGE_4B_LOCAL"
	WarstwaSerwerLAN32B DecyzjaRoutinguDIL = "LAN_SERVER_32B_LOCAL"
	WarstwaEskalacjaHITL DecyzjaRoutinguDIL = "OPERATOR_HITL_QUEUE"
)

// WybierzWarstweDIL podejmuje decyzje w srodowisku Disconnected/Intermittent/Limited (DIL).
// Nigdy nie kieruje ruchu do chmury publicznej: brak lacza LAN przy niskiej pewnosci -> HITL!
func WybierzWarstweDIL(pewnoscEdge float64, progPewnosci float64, laczeLANAktywne bool) DecyzjaRoutinguDIL {
	if pewnoscEdge >= progPewnosci {
		return WarstwaEdge4B
	}
	if laczeLANAktywne {
		return WarstwaSerwerLAN32B
	}
	return WarstwaEskalacjaHITL
}

func main() {
	fmt.Println("Kalkulator taktycznego Edge SWaP-C i Router DIL (zero chmury) gotowy.")
}
