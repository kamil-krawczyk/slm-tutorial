---
id: slm-16-02
title: Taktyczny Edge — budżet SWaP-C, środowisko DIL i routing 100% lokalny bez chmury
difficulty: Zaawansowany
section: Faza B2B i Sovereign Air-Gap — Bezpieczeństwo i utrzymanie on-premise
prerequisites:
  - 01-serwery-linux-nvidia-gpu-vllm-podman-i-k3s-airgap.md
---

# 2. Taktyczny Edge: budżet **SWaP-C**, środowisko **DIL** i routing 100% lokalny bez chmury

## Informacje o module

- **Poziom trudności:** Zaawansowany.
- **Wymagania wstępne:** [Lekcja 1: Serwerownie Air-Gapped Linux + NVIDIA GPU](01-serwery-linux-nvidia-gpu-vllm-podman-i-k3s-airgap.md) oraz [Moduł 11: Evals i Routing](../11-ewaluacja-i-architektura-hybrydowa/01-evals-sedzia-i-routing.md).
- **Cele nauki:** Po tej lekcji potrafisz:
  1. Dobrać rozmiar modelu SLM i budżet energetyczny do węzłów taktycznych (**NVIDIA Jetson Orin Nano / AGX**, wzmacniane laptopy x86) pod rygorem **SWaP-C** (*Size, Weight, Power and Cost*).
  2. Zaprojektować **trzystopniowy routing w 100% lokalny** (*Edge 4B → Lokalny serwer LAN 32B → Kolejka Operatora HITL*) odporny na warunki **DIL** (*Disconnected, Intermittent, Limited*), bez żadnego wyjścia do chmury publicznej.

---

W [Lekcji 1](01-serwery-linux-nvidia-gpu-vllm-podman-i-k3s-airgap.md) projektowaliśmy klimatyzowaną serwerownię rack 19" ze stałym zasilaniem i kartami L40S/H100. Jednak w nowoczesnych systemach defense-tech (np. platformy taktyczne klasy Anduril czy Helsing), w służbach ratowniczych, na jednostkach pływających, w bezzałogowcach (UAV/UGV) oraz w energetyce terenowej nie masz ani szafy rack, ani agregatu, ani stabilnego łącza sieciowego.

Taki sprzęt działa na przecięciu dwóch bezlitosnych ograniczeń fizycznych:
1. **SWaP-C (*Size, Weight, Power and Cost*):** rozmiar w litrach, masa w kilogramach, pobór mocy w watach (i pojemność akumulatora w watogodzinach) oraz koszt jednostkowy w skali setek lub tysięcy urządzeń.
2. **DIL (*Disconnected, Intermittent, Limited*):** sieć, która przez wiele godzin w ogóle nie istnieje (np. cisza radiowa EMCON lub zagłuszanie radioelektroniczne), pojawia się na krótkie, nieprzewidywalne okna czasowe albo oferuje pasmo rzędu kilkudziesięciu kilobitów na sekundę.

W takich warunkach nie wygrywa „najmądrzejszy model na świecie”, lecz **system, który dostarcza deterministycznie użyteczną odpowiedź w czasie rzeczywistym, nie rozładowuje baterii w 2 godziny i nigdy nie zawiesza się w oczekiwaniu na nieistniejącą chmurę**.

## 1. Fizyka SWaP-C: waty, watogodziny, *thermal throttling* i dobór platformy brzegowej

Dla programisty przyzwyczajonego do serwerów lub chmury myślenie w watach (W) i watogodzinach (Wh) bywa nowością, ale na taktycznym edge to najważniejsza metryka architektoniczna:

- **Moc (W) a czas misji (h):** jeśli akumulator w plecaku ma pojemność **150 Wh**, to **nie możesz** dzielić pełnych 150 Wh przez moc nominalną układu! W warunkach terenowych (spadek pojemności ogniw litowo-jonowych na mrozie, straty na przetwornicach DC-DC oraz obowiązkowa rezerwa 10–15% na bezpieczne zamknięcie systemu i zapis transakcji SQLite) przyjmujesz maksymalnie **85% efektywnej pojemności** (`150 × 0,85 = 127,5 Wh`).
  - Na układzie **Jetson Orin Nano (8 GiB, profil 15 W → ok. 12 W średniego obciążenia dla 4B Q4)** taki akumulator wystarcza na `127,5 / 12 ≈ 10,6 godziny` — bez problemu pokrywa 8-godzinną misję.
  - Ten sam akumulator podpięty do potężnego **Jetson AGX Orin (64 GiB, profil 60 W → ok. 50 W pod obciążeniem 14B–32B)** wystarczy zaledwie na `127,5 / 50 = 2,55 godziny`! Większy model przegrywa misję na starcie.
- **Chłodzenie i *thermal throttling*:** urządzenia terenowe są zamknięte w pyło- i wodoszczelnych obudowach (IP65/IP67), często z chłodzeniem pasywnym (radiator bez wentylatorów, które mogłyby zassać piasek lub wodę). Układ pobierający 50–60 W w szczelnej obudowie w temperaturze otoczenia 35–40°C po kilku minutach ciągłej inferencji wchodzi w *thermal throttling* i drastycznie zwalnia zegary — czasem spadając z prędkością poniżej dobrze zoptymalizowanego modelu 4B pracującego stabilnie przy 12 W!
- **Koszt w skali floty (*Cost*):** przy jednym serwerze w centrali wydatek kilkudziesięciu tysięcy złotych na GPU jest pomijalny. Przy 500 węzłach brzegowych różnica między modułem klasy Orin Nano a AGX Orin oznacza różnicę rzędu kilku milionów złotych w budżecie projektu.

| Klasa węzła taktycznego | RAM zunifikowany | Budżet mocy (TDP) | Zalecany SLM (Q4_K_M / IQ4) | Czas na baterii 150 Wh (efekt. 85%) | Typowe użycie |
| :--- | :---: | :---: | :--- | :---: | :--- |
| **Jetson Orin Nano / moduł lekki** | 8 GiB | 7–15 W | `1.7B – 4B` | **~10,6 h** (przy 12 W) | Plecak operatora, mały dron, lokalny STT + klasyfikacja meldunków |
| **Jetson Orin NX** | 16 GiB | 10–25 W | `4B – 8B` | **~5,1 h** (przy 25 W) | Mobilny zestaw rozpoznawczy, lokalny VLM/OCR + RAG |
| **Jetson AGX Orin** | 32–64 GiB | 15–60 W | `14B – 32B` | **~2,55 h** (przy 50 W) / stałe zasilanie | Pojazd dowodzenia, okręt, polowa stacja z agregatem (500+ Wh) |
| **Wzmacniany laptop x86 / Apple Silicon** | 16–48 GiB | 25–65 W | `8B – 32B` | Zależnie od baterii / przetwornicy 24 V | Mobilne stanowisko analityka z panelem Flutter HITL |

> **Praktyczna uwaga o trybach mocy (`nvpmodel`):** układy NVIDIA Jetson pozwalają przełączać profile energetyczne w locie (np. `15 W`, `30 W`, `50 W`). Dobry system taktyczny łączy tryb zasilania z rozmiarem ładowanego modelu — gdy pojazd pracuje na alternatorze (zasilanie stałe), działa profil 14B/50W; po przejściu na baterię system degraduje się automatycznie do profilu 4B/12W, aby wydłużyć czas pracy czterokrotnie.

## 2. Środowisko DIL (*Disconnected, Intermittent, Limited*) i trzystopniowy routing bez chmury

W [Module 11](../11-ewaluacja-i-architektura-hybrydowa/01-evals-sedzia-i-routing.md) poznaliśmy ideę routingu między modelami. Na taktycznym edge w warunkach **DIL** zasady są jeszcze ostrzejsze, ponieważ sieć może przechodzić bez ostrzeżenia między trzema stanami:
1. ***Disconnected* (brak łączności):** cisza radiowa, zakłócenia WRE, brak zasięgu pod ziemią lub w budynku żelbetowym. Węzeł musi być w **100% samowystarczalny** (lokalne wagi, lokalny indeks SQLite/FTS5/wektorowy, lokalna kolejka zadań).
2. ***Intermittent* (łączność przerywana):** łącze z wozem dowodzenia lub serwerownią pojawia się tylko w krótkich oknach (np. 2 minuty na godzinę). System nie może trzymać synchronicznych połączeń HTTP — musi działać w modelu **store-and-forward** z trwałymi kolejkami i kluczami idempotencji (`idempotency_key`).
3. ***Limited* (pasmo silnie ograniczone):** łącze satelitarne lub taktyczne radio o niskiej przepustowości. Zamiast wysyłać wielomegabajtowe PDF-y czy nieskompresowane logi, węzeł wykonuje wstępną ekstrakcję i kompresję semantyczną **lokalnie na modelu 4B** i wysyła wyłącznie kilkusetbajtowy, podpisany meldunek JSON.

Na tych trzech stanach opiera się **trzystopniowy routing 100% lokalny (Zero-Cloud)** zaimplementowany w `WybierzWarstweDIL`:
- **Warstwa 1 (`EDGE_4B_LOCAL`):** szybki model 4B działający bezpośrednio na urządzeniu brzegowym obsługuje większość rutynowych spraw offline (np. ekstrakcja współrzędnych i zasobów z meldunku głosowego STT, wyszukanie procedury awaryjnej w lokalnym RAG). Jeśli pewność przekracza ustalony próg (np. `>= 0.90`), decyzja zapada natychmiast w ułamku sekundy bez użycia radia.
- **Warstwa 2 (`LAN_SERVER_32B_LOCAL`):** gdy sprawa jest trudna lub wieloznaczna (`pewnoscEdge < progPewnosci`), ale lokalne łącze do większego klastra `vLLM` (32B w pojeździe dowodzenia lub enklawie z Lekcji 1) jest aktywne, zapytanie jest eskalowane do większego modelu **wewnątrz własnej sieci**.
- **Warstwa 3 (`OPERATOR_HITL_QUEUE`):** gdy pewność modelu 4B jest niska **oraz** brak łączności z lokalnym serwerem (`laczeLANAktywne == false`), system **nigdy nie odwołuje się do chmury publicznej i nie zgaduje na ślepo**. Zamiast tego jawnie oznacza sprawę jako wymagającą decyzji człowieka i odkłada ją do trwałej kolejki **Operatora HITL** (który może ją rozstrzygnąć na miejscu albo pozwolić na automatyczną synchronizację z enklawą, gdy powróci okno łączności).

> **Skąd brać wiarygodny sygnał `pewnoscEdge`?** Nie polegaj na prostym pytaniu modelu „na ile procent jesteś pewien swojej odpowiedzi?”, ponieważ małe modele są z natury nadmiernie pewne siebie (*overconfident*). W produkcji sygnał `pewnoscEdge` buduje się z twardych przesłanek: (1) czy odpowiedź przeszła 100% walidacji schematu JSON/GBNF, (2) czy wszystkie cytowania istnieją w lokalnym indeksie RAG (weryfikacja z Modułu 13/02), (3) czy nie wystąpił konflikt z deterministycznymi regułami domenowymi (Moduł 17/01) oraz (4) średniego log-prawdopodobieństwa (`logprobs`) kluczowych tokenów decyzji.

```mermaid
flowchart LR
    Q["Zgloszenie w terenie (DIL)"] --> E["Warstwa 1: Edge 4B (Jetson / laptop)"]
    E -->|"pewnosc >= 0.90"| OK["Natychmiastowa decyzja offline"]
    E -->|"pewnosc < 0.90"| L{"Lacze lokalne LAN aktywne?"}
    L -->|"tak"| S["Warstwa 2: Lokalny klaster vLLM 32B (enklawa)"]
    L -->|"nie (Disconnected)"| H["Warstwa 3: Kolejka operatora HITL (ZERO chmury!)"]
```

## 3. Kompletny kod w Go — omówienie i weryfikacja

Poniższy pakiet `02-tactical-edge-swap-c` implementuje dwa lekkie, w pełni deterministyczne komponenty planowania i routingu w Go:
- **`OcenBudzetSWaPC`** — na podstawie dostępnej pamięci RAM, limitu mocy TDP w watach, pojemności baterii w Wh (z realnym współczynnikiem terenowym `0.85`) oraz wymaganego czasu misji dobiera odpowiedni profil modelu (`1.7B` / `4B` / `8B` / `14B–32B`) i sygnalizuje flagą `MiesciSieWBudzecie`, czy konfiguracja przetrwa pełną misję (dla `PojemnoscBatWh <= 0` przyjmuje zasilanie stałe / agregat).
- **`WybierzWarstweDIL`** — egzekwuje trzystopniowy routing Zero-Cloud między `EDGE_4B_LOCAL`, `LAN_SERVER_32B_LOCAL` i `OPERATOR_HITL_QUEUE`.

```go
// plik: 02-tactical-edge-swap-c/go.mod
module tactical_edge_swap_c

go 1.24
```

```go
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
```

```go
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
```

### Co udowadniają oba testy jednostkowe

- `TestOcenBudzetSWaPCDobieraModelICzasBaterii` zestawia ze sobą dwa skrajne przypadki na identycznym akumulatorze 150 Wh i 8-godzinnej misji: **Jetson Orin Nano (8 GB / 15 W)** mieści się w budżecie z modelem `Qwen3-4B-Q4_K_M`, natomiast znacznie mocniejszy **Jetson Orin AGX (64 GB / 60 W)** przy 50 W zużywa baterię w 2,55 h i zostaje odrzucony (`MiesciSieWBudzecie == false`).
- `TestRouterDILBezChmury` sprawdza wszystkie trzy gałęzie decyzyjne routera DIL, potwierdzając, że kombinacja niskiej pewności (`0.72 < 0.90`) i braku łącza LAN (`false`) kieruje sprawę bezpiecznie do `OPERATOR_HITL_QUEUE`.

Szczegóły weryfikacji w [dzienniku weryfikacji](weryfikacja/02-taktyczny-edge-swap-c-dil-i-routing-lokalny.md).

## Ćwiczenia

1. **Tryb oszczędzania energii (*Power Degradation*):** Rozszerz `OcenBudzetSWaPC` tak, aby w przypadku, gdy profil 14B/50W nie mieści się w `WymaganyCzasGod`, funkcja automatycznie szukała niższego progu mocy (25 W → 12 W → 7 W), który pozwala dotrzymać czasu misji na tym samym sprzęcie (np. AGX Orin przełączony w tryb `15 W` z modelem `4B`).
2. **Synchronizacja kolejki po odzyskaniu łącza w DIL:** W jaki sposób mechanizm `ScalOfflineLWW` i kolejka idempotentna z [Modułu 17](../17-integracje-i-playbooki-sektorowe/01-three-way-match-erp-i-edge.md) współpracują z decyzją `OPERATOR_HITL_QUEUE` po powrocie krótkiego okna łączności taktycznej?
3. **Kalibracja progu `progPewnosci` w terenie:** Jakie ryzyko pojawia się, gdy ustawisz `progPewnosci` zbyt wysoko (np. `0.99`), a jakie, gdy ustawisz go zbyt nisko (np. `0.55`) podczas 12-godzinnej operacji w stanie `Disconnected`?

<details>
<summary>Rozwiązania referencyjne</summary>

1. **Automatyczna degradacja profilu mocy:**
   - Zamiast kończyć na pierwszym pasującym warunku `switch`, budujesz uporządkowaną malejąco tablicę profili `(14B/50W, 8B/25W, 4B/12W, 1.7B/7W)`. Filtrujesz profile spełniające `RAMGiB` oraz `LimitMocyWat` i zwracasz **pierwszy** (największy jakościowo) profil, dla którego `(PojemnoscBatWh * 0.85) / poborW >= WymaganyCzasGod`. Jeśli żaden nie spełnia czasu misji, zwracasz najmniejszy profil z flagą `MiesciSieWBudzecie = false` i ostrzeżeniem o konieczności zabrania większej baterii.
2. **Odzyskanie łącza w DIL (*store-and-forward*):**
   - Każde zgłoszenie skierowane do `OPERATOR_HITL_QUEUE` otrzymuje unikalny `idempotency_key`, lokalny hash SHA-256 i podpisany znacznik czasu. Jeśli łącze taktyczne wróci na 2 minuty i zerwie się w połowie synchronizacji, ponowne wysłanie paczki w kolejnym oknie nie zduplikuje decyzji w serwerze enklawy, a konflikty jednoczesnych edycji tego samego rekordu rozstrzyga deterministyczna reguła z `ScalOfflineLWW`.
3. **Skutki złej kalibracji progu `progPewnosci`:**
   - Zbyt wysoki próg (`0.99`) sprawi, że w trybie `Disconnected` niemal każda sprawa będzie zalewać kolejkę `OPERATOR_HITL_QUEUE` — operator utonie w ręcznych zatwierdzeniach i wyłączy system.
   - Zbyt niski próg (`0.55`) przepuści błędne lub zhalucynowane odpowiedzi modelu 4B jako rzekomo pewne, bez ostrzeżenia dla człowieka. Próg zawsze wyznacza się empirycznie na lokalnym zbiorze ewaluacyjnym (Moduł 11), dobierając krzywą *precision-recall* pod akceptowalny odsetek eskalacji HITL (zwykle 10–25%).

</details>

## Ściągawka

| Środowisko | Docelowy model | Limit krytyczny | Strategia degradacji |
| :--- | :--- | :--- | :--- |
| Plecak / dron (Jetson Orin Nano, 15 W) | `1.7B – 4B Q4` | Pojemność baterii (Wh) + chłodzenie pasywne | Przejście na `1.7B` / reguły deterministyczne + kolejka HITL |
| Pojazd / mobilne centrum (Jetson AGX, 60 W) | `8B – 14B Q4` | Praca bez internetu (**DIL**), termika | Przełączenie TDP (`nvpmodel`) na baterii + *store-and-forward* |
| Serwerownia enklawy (L40S / H100) | `32B – 70B FP8/AWQ` (`vLLM`) | Redundancja HA `N+1` + zero egress | Niezależne repliki 1-GPU + `HTTP 429` przy przeciążeniu |

## Podsumowanie

1. Projektowanie AI dla taktycznego edge to optymalizacja **SWaP-C**, gdzie decydują waty, efektywne watogodziny baterii (85%), odporność termiczna i koszt floty — a nie maksymalna liczba parametrów modelu.
2. W architekturze **DIL** (*Disconnected, Intermittent, Limited*) routing nigdy nie odwołuje się do chmury publicznej: degradacja przebiega w pełni lokalnie (*Edge 4B → Lokalny serwer LAN 32B → Kolejka Operatora HITL* ze skalibrowanym progiem pewności).
3. Połączenie lokalnej inferencji 4B na brzegu z kolejką *store-and-forward* i idempotentną synchronizacją (Moduł 17) pozwala utrzymać ciągłość działania nawet podczas wielogodzinnego odcięcia łączności.

---

**Poprzednia lekcja:** [1. Serwerownie Air-Gapped Linux + NVIDIA GPU](01-serwery-linux-nvidia-gpu-vllm-podman-i-k3s-airgap.md) · **Następny moduł:** [Moduł 17: Integracje dokumentowe/ERP i playbooki sektorowe](../17-integracje-i-playbooki-sektorowe/README.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
