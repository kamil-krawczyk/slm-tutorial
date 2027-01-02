---
id: "01"
title: "Drzewo decyzyjne, mechanika LoRA/QLoRA i lokalna destylacja (Teacher -> Student)"
difficulty: "intermediate"
section: "08-finetuning-i-destylacja"
prerequisites:
  - "07-multimodalnosc-vision-audio/02-lokalne-audio-stt-i-tts.md"
---

# 1. Drzewo decyzyjne, mechanika LoRA/QLoRA i lokalna destylacja (*Teacher → Student*)

## Informacje o module

- **Poziom trudności:** intermediate
- **Wymagania wstępne:** [Moduł 7: Multimodalność lokalna](../07-multimodalnosc-vision-audio/README.md) oraz model-nauczyciel `Qwen/Qwen3-14B-GGUF:Q4_K_M` (`8,38 GiB`, profil PRO).
- **Profile sprzętowe:** przygotowanie danych i destylacja na **PRO (48 GB)** z przeznaczeniem dla **NEO (8 GB)**.
- **Cele nauki:**
  1. Zastosować **drzewo decyzyjne inżynierii SLM**, zanim wydasz choćby godzinę na fine-tuning (Prompting → Structured Output → Workflow → RAG → Fine-tuning).
  2. Zrozumieć matematykę **LoRA** i **QLoRA** ($W' = W + \frac{\alpha}{r} B A$) — dlaczego trenowanie zaledwie `0,09%` wag tworzy adapter wielkości `15 MiB` zamiast `8 GiB`.
  3. Zbudować w Go lokalny pipeline **destylacji wiedzy (*Teacher → Student*)** z filtrowaniem jakości (*Rejection Sampling*), w którym `Qwen3-14B` (Apache 2.0) generuje i etykietuje zbiór JSONL dla mniejszego ucznia `Qwen3-4B`.

---

## Problem: „wytrenujmy własny model!” — najdroższa pokusa początkujących

Gdy projekt z lokalnym SLM zaczyna sprawiać pierwsze kłopoty — model myli się w ocenie ryzyka umów, zwraca kod w złym stylu albo nie zna terminologii firmy — pierwszą reakcją wielu zespołów jest okrzyk: *„Musimy zrobić fine-tuning!”*. W ośmiu na dziesięć przypadków to **strata tygodni pracy**, bo problem można było rozwiązać w dwie godziny lepszym *few-shot*, JSON Schema albo lokalnym RAG-iem.

Są jednak konkretne sytuacje, w których **fine-tuning LoRA i destylacja wiedzy** dają ogromną przewagę konkurencyjną (*moat* z Modułu 12): gdy chcesz zamknąć specjalistyczny styl, format wyjścia i kryteria oceny 14B/32B-miliardowego modelu w ultraszybkim modelu `1.5B–4B` działającym na 8-gigabajtowym laptopie bez gigantycznych promptów *few-shot*.

## 1. Drzewo decyzyjne: kiedy fine-tuning ma sens, a kiedy to strata czasu?

Zanim włączysz trening, przejdź kolejno przez pięć szczebli drabiny — na wyższy szczebel wchodzisz **dopiero wtedy, gdy niższy nie wystarcza**:

```mermaid
flowchart TD
    A[Problem z jakością SLM] --> B{Czy wystarczy 3-5 przykładów few-shot<br/>+ wyłączenie thinking?}
    B -- Tak --> B1[Szczebel 1: Prompting — Moduł 4]
    B -- Nie --> C{Czy problemem jest format<br/>JSON / CSV / enum?}
    C -- Tak --> C1[Szczebel 2: Structured Outputs — Moduł 4]
    C -- Nie --> D{Czy model gubi się w wielu krokach<br/>lub regułach biznesowych?}
    D -- Tak --> D1[Szczebel 3: Maszyna stanów + Retry — Moduł 5]
    D -- Nie --> E{Czy brakuje mu aktualnych faktów<br/>lub dokumentów firmy?}
    E -- Tak --> E1[Szczebel 4: Lokalny RAG + Reranker — Moduł 6]
    E -- Nie --> F[Szczebel 5: Fine-tuning LoRA / Destylacja<br/>Styl, żargon, kompresja długich reguł PRO -> NEO]
```

**Kiedy fine-tuning LoRA JEST strzałem w dziesiątkę?**
- Chcesz **skompresować 2 000-tokenowy prompt *few-shot*** w wagi modelu, żeby skrócić TTFT i zaoszczędzić okno kontekstowe na Profilu NEO (8 GB).
- Potrzebujesz **powtarzalnego stylu, tonu i kryteriów oceny domenowej** (np. analiza ryzyk prawnych B2B, klasyfikacja medyczna, generowanie kodu wewnętrznego DSL firmy).
- Chcesz przenieść umiejętności dużego modelu **PRO (`14B–32B`)** do malutkiego, 3–6× szybszego modelu **NEO (`1.5B–4B`)** (**destylacja wiedzy**).

**Kiedy fine-tuning NIE działa?**
- Jako zamiennik bazy wiedzy dla zmiennych faktów (cenniki, regulaminy, stany magazynowe) — do tego zawsze służy **RAG** albo **Tool Use / MCP**!

## 2. Jak działa LoRA i QLoRA bez trenowania całego modelu?

Pełny fine-tuning (*full fine-tuning*) modelu `4B` wymagałby przechowywania wag, gradientów i stanów optymalizatora Adam (2 dodatkowe liczby na każdą wagę) w FP32 — co zużyłoby ponad **`60 GiB` pamięci** i groziło tzw. *katastrofalnym zapominaniem* (*catastrophic forgetting*) wiedzy ogólnej.

**LoRA (*Low-Rank Adaptation*)** rozwiązuje oba problemy genialnie prostym trikiem z algebry liniowej. Zamiast modyfikować ogromną zamrożoną macierz wag $W \in \mathbb{R}^{d \times k}$ (np. $2560 \times 2560 = 6{,}55\text{ mln}$ liczb), doklejamy obok niej iloczyn dwóch **bardzo wąskich** macierzy $B \in \mathbb{R}^{d \times r}$ oraz $A \in \mathbb{R}^{r \times k}$ o małym rzędzie $r$ (np. $r = 8$):

$$W' = W + \frac{\alpha}{r} \cdot (B \cdot A)$$

Policzmy oszczędność na pojedynczej macierzy $2560 \times 2560$ przy rzędzie $r = 8$:
- Pełna macierz $W$: $2560 \times 2560 = \mathbf{6\thinspace 553\thinspace 600}$ parametrów.
- Dwie macierze LoRA ($B$ i $A$): $2560 \times 8 + 8 \times 2560 = \mathbf{40\thinspace 960}$ parametrów — czyli **160× mniej liczb do wytrenowania!**

A czym jest **QLoRA (*Quantized LoRA*)**? Tym samym mechanizmem, w którym zamrożona baza $W$ jest dodatkowo trzymana w **4-bitowej kwantyzacji** (dokładnie tak jak nasz `mlx-community/Qwen3-4B-4bit`, `2,11 GiB`!), a w wysokiej precyzji (BF16/FP16) uczą się wyłącznie malutkie macierze $A$ i $B$! Dzięki temu na MacBooku Pro z 48 GB RAM wytrenujesz LoRA nie tylko dla `4B`, ale nawet dla `14B` i `32B` — a w naszym warsztacie w Lekcji 2 cały wytrenowany adapter dla `Qwen3-4B` (8 warstw, $r = 8$, `0,091%` parametrów) zajmie zaledwie **`15 MiB`**!

## 3. Lokalna destylacja (*Teacher → Student*) w Go (`01-destylacja-teacher`)

Najtrudniejszą częścią fine-tuningu nie jest odpalenie treningu (to jedna komenda w MLX), lecz **jakość zbioru danych**. Zasada *garbage in, garbage out* obowiązuje tu bezlitośnie: `100` czystych, spójnych, zweryfikowanych przykładów bije na głowę `10 000` zaszumionych rekordów.

Na maszynie klasy **PRO (48 GB)** możemy użyć **destylacji wiedzy (*Teacher → Student*)** w 100% lokalnie i w 100% legalnie (bo zarówno nauczyciel `Qwen3-14B`, jak i uczeń `Qwen3-4B` są na **Apache 2.0** — pamiętaj z Modułu 3, że licencja Llama zabrania destylacji do innych rodzin modeli!):
1. **Nauczyciel (`Qwen3-14B-Q4_K_M`, 8,38 GiB)** analizuje zestaw polskich klauzul umów B2B z włączonym **JSON Schema**, zwracając ocenę ryzyka (`NISKIE | SREDNIE | WYSOKIE`), kategorię i jednozdaniowe uzasadnienie prawne po polsku.
2. **Deterministyczny walidator w Go (`WalidujPrzyklad`)** realizuje *Rejection Sampling*: odrzuca każdą odpowiedź o błędnej etykiecie lub zbyt krótkim/długim uzasadnieniu (`15–240` znaków).
3. Zwalidowane rekordy zapisujemy w formacie **ChatML JSONL** (`train.jsonl` i `valid.jsonl`), gotowym bezpośrednio dla `mlx_lm.lora`.

```go
// plik: 01-destylacja-teacher/main.go
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// KlasyfikacjaKlauzuli to cel destylacji: mały model (uczeń) uczy się od dużego (nauczyciela)
// oceniać ryzyko prawne polskich klauzul umownych w sztywnym formacie JSON.
type KlasyfikacjaKlauzuli struct {
	Ryzyko     string `json:"ryzyko"`      // NISKIE | SREDNIE | WYSOKIE
	Kategoria  string `json:"kategoria"`   // KARA_UMOWNA | WYPOWIEDZENIE | POUFNOSC | ODPOWIEDZIALNOSC | PLATNOSC
	Uzasadnien string `json:"uzasadnienie"`
}

// PrzykladChatML odpowiada formatowi `{"messages": [...]}` wymaganemu przez mlx_lm.lora.
type PrzykladChatML struct {
	Messages []Wiadomosc `json:"messages"`
}

// Wiadomosc to pojedyncza rola w rekordzie treningowym JSONL.
type Wiadomosc struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

var (
	dozwoloneRyzyka = map[string]bool{"NISKIE": true, "SREDNIE": true, "WYSOKIE": true}
	dozwoloneKat    = map[string]bool{"KARA_UMOWNA": true, "WYPOWIEDZENIE": true, "POUFNOSC": true, "ODPOWIEDZIALNOSC": true, "PLATNOSC": true}
)

// WalidujPrzyklad odrzuca niskiej jakości albo niespójne odpowiedzi modelu-nauczyciela
// przed zapisaniem ich do zbioru treningowego (Rejection Sampling Distillation).
func WalidujPrzyklad(k KlasyfikacjaKlauzuli) error {
	if !dozwoloneRyzyka[k.Ryzyko] {
		return fmt.Errorf("niedozwolony poziom ryzyka: %q", k.Ryzyko)
	}
	if !dozwoloneKat[k.Kategoria] {
		return fmt.Errorf("niedozwolona kategoria: %q", k.Kategoria)
	}
	dl := len([]rune(strings.TrimSpace(k.Uzasadnien)))
	if dl < 15 || dl > 240 {
		return fmt.Errorf("uzasadnienie powinno mieć 15–240 znaków (ma %d)", dl)
	}
	return nil
}

// ZapiszJSONL zapisuje listę przykładów w formacie JSON Lines (jeden obiekt JSON na linię).
func ZapiszJSONL(sciezka string, przyklady []PrzykladChatML) error {
	if err := os.MkdirAll(filepath.Dir(sciezka), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	for _, p := range przyklady {
		b, err := json.Marshal(p)
		if err != nil {
			return err
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	return os.WriteFile(sciezka, buf.Bytes(), 0o644)
}

func zapytajNauczyciela(ctx context.Context, klient *http.Client, url, model, promptSys, klauzula string) (KlasyfikacjaKlauzuli, error) {
	schemat := map[string]any{
		"type": "json_schema",
		"json_schema": map[string]any{
			"name":   "ocena_klauzuli",
			"strict": true,
			"schema": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"ryzyko", "kategoria", "uzasadnienie"},
				"properties": map[string]any{
					"ryzyko":       map[string]any{"type": "string", "enum": []string{"NISKIE", "SREDNIE", "WYSOKIE"}},
					"kategoria":    map[string]any{"type": "string", "enum": []string{"KARA_UMOWNA", "WYPOWIEDZENIE", "POUFNOSC", "ODPOWIEDZIALNOSC", "PLATNOSC"}},
					"uzasadnienie": map[string]any{"type": "string"},
				},
			},
		},
	}

	cialo, err := json.Marshal(map[string]any{
		"model": model,
		"messages": []Wiadomosc{
			{Role: "system", Content: promptSys},
			{Role: "user", Content: "Klauzula: " + klauzula},
		},
		"temperature":          0,
		"seed":                 42,
		"max_tokens":           160,
		"response_format":      schemat,
		"chat_template_kwargs": map[string]any{"enable_thinking": false},
	})
	if err != nil {
		return KlasyfikacjaKlauzuli{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return KlasyfikacjaKlauzuli{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := klient.Do(req)
	if err != nil {
		return KlasyfikacjaKlauzuli{}, err
	}
	defer resp.Body.Close()
	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return KlasyfikacjaKlauzuli{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return KlasyfikacjaKlauzuli{}, fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}
	var odp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(dane, &odp); err != nil {
		return KlasyfikacjaKlauzuli{}, err
	}
	if len(odp.Choices) == 0 {
		return KlasyfikacjaKlauzuli{}, fmt.Errorf("pusta lista choices")
	}
	surowy := strings.TrimSpace(odp.Choices[0].Message.Content)
	var k KlasyfikacjaKlauzuli
	if err := json.Unmarshal([]byte(surowy), &k); err != nil {
		return KlasyfikacjaKlauzuli{}, err
	}
	return k, nil
}

// domyslnyModelDualTier dobiera model z SLM_MODEL lub SLM_PROFILE (domyslnie neo).
func domyslnyModelDualTier(modelNeo, modelPro string) string {
	if m := strings.TrimSpace(os.Getenv("SLM_MODEL")); m != "" {
		return m
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("SLM_PROFILE")), "pro") {
		return modelPro
	}
	return modelNeo
}

func main() {
	url := flag.String("url", "http://127.0.0.1:8080", "adres llama-server modelu-nauczyciela (np. Qwen3-14B)")
	model := flag.String("model", domyslnyModelDualTier("Qwen/Qwen3-4B-GGUF:Q4_K_M", "Qwen/Qwen3-14B-GGUF:Q4_K_M"), "nazwa modelu-nauczyciela (SLM_PROFILE/SLM_MODEL)")
	outDir := flag.String("out", "/tmp/m8_dane", "katalog wyjściowy dla train.jsonl i valid.jsonl")
	flag.Parse()

	promptSys := "Jesteś prawnikiem analizującym umowy B2B w Polsce. Oceń ryzyko klauzuli (NISKIE, SREDNIE, WYSOKIE), przypisz kategorię (KARA_UMOWNA, WYPOWIEDZENIE, POUFNOSC, ODPOWIEDZIALNOSC, PLATNOSC) i podaj zwięzłe jednozdaniowe uzasadnienie po polsku w formacie JSON."

	// 24 realistyczne polskie klauzule B2B (18 do train.jsonl, 6 do valid.jsonl).
	klauzule := []string{
		"Wykonawca ponosi nieograniczoną odpowiedzialność finansową za wszelkie szkody pośrednie i utracone korzyści Zamawiającego.",
		"Za każdy dzień opóźnienia w dostarczeniu etapu Wykonawca zapłaci karę umowną w wysokości 5% całkowitego wynagrodzenia brutto.",
		"Termin płatności faktury wynosi 14 dni od daty prawidłowego wystawienia dokumentu VAT.",
		"Zamawiający może wypowiedzieć umowę ze skutkiem natychmiastowym bez podania przyczyny i bez obowiązku zwrotu poniesionych kosztów.",
		"Strony zobowiązują się zachować w tajemnicy informacje poufne przez okres 3 lat od zakończenia współpracy.",
		"Łączna odpowiedzialność Wykonawcy z tytułu umowy ograniczona jest do wysokości wynagrodzenia z ostatnich 6 miesięcy.",
		"Za naruszenie zakazu konkurencji po ustaniu umowy przez 5 lat bez ekwiwalentu pieniężnego Wykonawca zapłaci 500 000 PLN.",
		"Każda ze stron może wypowiedzieć umowę z zachowaniem 30-dniowego okresu wypowiedzenia ze skutkiem na koniec miesiąca.",
		"Faktura zostanie opłacona w ciągu 90 dni od podpisania jednostronnego protokołu odbioru bez limitu poprawek.",
		"Strony nie odpowiadają za niewykonanie zobowiązań spowodowane działaniem siły wyższej.",
		"Kara umowna za nieznaczne opóźnienie wynosi 0,1% wartości etapu za dzień, łącznie nie więcej niż 5% umowy.",
		"Zamawiający ma prawo jednostronnie zmieniać zakres prac bez zmiany wynagrodzenia i terminu końcowego.",
		"Wszelkie dane osobowe przetwarzane są zgodnie z załączoną umową powierzenia RODO.",
		"Wykonawca odpowiada na zasadzie ryzyka nawet za awarie infrastruktury zewnętrznych dostawców chmury wskazanych przez Zamawiającego.",
		"Opóźnienie płatności przekraczające 7 dni uprawnia Wykonawcę do naliczenia ustawowych odsetek za opóźnienie w transakcjach handlowych.",
		"Informacje publicznie dostępne w momencie ich ujawnienia nie podlegają obowiązkowi zachowania poufności.",
		"W przypadku odstąpienia od umowy przez Zamawiającego z winy Wykonawcy, Wykonawca zwróci 100% dotychczasowych wpłat i zapłaci 30% kary.",
		"Strony uzgadniają miesięczny okres rozliczeniowy na podstawie zaakceptowanego raportu godzin.",
		// --- zbiór walidacyjny (6 ostatnich) ---
		"Wykonawca zrzeka się wszelkich roszczeń o waloryzację wynagrodzenia przez 10 lat trwania umowy niezależnie od inflacji.",
		"Każda strona może rozwiązać umowę za 60-dniowym pisemnym wypowiedzeniem.",
		"Zamawiający może potrącać sporne kary umowne bezpośrednio z bieżących faktur Wykonawcy bez wyroku sądu.",
		"Dostęp do repozytorium kodu podlega zasadzie minimalnych uprawnień i weryfikacji dwuskładnikowej.",
		"Odpowiedzialność Wykonawcy za utratę danych jest nieograniczona kwotowo nawet przy braku winy umyślnej.",
		"Wynagrodzenie za wdrożenie płatne jest w dwóch równych transzach w terminie 21 dni od odbioru.",
	}

	ctx, cancel := context.WithTimeout(context.Background(), 240*time.Second)
	defer cancel()
	klient := &http.Client{Timeout: 60 * time.Second}

	var zaakceptowane []PrzykladChatML
	odrzucone := 0

	fmt.Printf("Destylacja Teacher (%s) -> zbiór JSONL dla ucznia MLX...\n", *model)
	for i, kl := range klauzule {
		ocena, err := zapytajNauczyciela(ctx, klient, *url, *model, promptSys, kl)
		if err != nil {
			fmt.Printf("  [%02d] BŁĄD API: %v\n", i+1, err)
			odrzucone++
			continue
		}
		if err := WalidujPrzyklad(ocena); err != nil {
			fmt.Printf("  [%02d] ODRZUCONO przez walidator: %v\n", i+1, err)
			odrzucone++
			continue
		}
		// Zapisujemy zweryfikowany, zwięzły JSON jako docelową odpowiedź ucznia.
		zwarty, err := json.Marshal(ocena)
		if err != nil {
			fmt.Printf("  [%02d] BŁĄD kodowania JSON: %v\n", i+1, err)
			odrzucone++
			continue
		}
		zaakceptowane = append(zaakceptowane, PrzykladChatML{
			Messages: []Wiadomosc{
				{Role: "system", Content: promptSys},
				{Role: "user", Content: "Klauzula: " + kl},
				{Role: "assistant", Content: string(zwarty)},
			},
		})
		fmt.Printf("  [%02d] OK -> %-7s | %-16s | %s\n", i+1, ocena.Ryzyko, ocena.Kategoria, ocena.Uzasadnien)
	}

	if len(zaakceptowane) < 10 {
		fmt.Fprintf(os.Stderr, "za mało zaakceptowanych przykładów (%d)\n", len(zaakceptowane))
		os.Exit(1)
	}
	podzial := len(zaakceptowane) - 6
	if err := ZapiszJSONL(filepath.Join(*outDir, "train.jsonl"), zaakceptowane[:podzial]); err != nil {
		fmt.Fprintf(os.Stderr, "zapis train.jsonl: %v\n", err)
		os.Exit(1)
	}
	if err := ZapiszJSONL(filepath.Join(*outDir, "valid.jsonl"), zaakceptowane[podzial:]); err != nil {
		fmt.Fprintf(os.Stderr, "zapis valid.jsonl: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("\nGotowe! Zaakceptowano: %d (train=%d, valid=%d) | Odrzucono: %d | Katalog: %s\n",
		len(zaakceptowane), podzial, len(zaakceptowane)-podzial, odrzucone, *outDir)
}
```

## 4. Uruchomienie destylacji na profilu PRO (`Qwen3-14B-Q4_K_M`)

W pierwszym terminalu uruchom model-nauczyciel (`8,38 GiB`, profil PRO):
```console
llama-server -hf Qwen/Qwen3-14B-GGUF:Q4_K_M --host 127.0.0.1 --port 8080 -c 4096 -np 1
```

W drugim terminalu (katalog `08-finetuning-i-destylacja/code/01-destylacja-teacher/`):
```console
go test -v ./... && go run . -url http://127.0.0.1:8080 -model Qwen/Qwen3-14B-GGUF:Q4_K_M -out /tmp/m8_dane
```

Fragment rzeczywistego wyniku na Apple M4 Pro:
```text
Destylacja Teacher (Qwen/Qwen3-14B-GGUF:Q4_K_M) -> zbiór JSONL dla ucznia MLX...
  [01] OK -> WYSOKIE | ODPOWIEDZIALNOSC | Klauzula przewiduje nieograniczoną odpowiedzialność wykonawcy za szkody pośrednie i utracone korzyści, co może prowadzić do nieproporcjonalnych konsekwencji prawnych i finansowych dla stron.
  [02] OK -> WYSOKIE | KARA_UMOWNA      | Klauzula przewiduje karę umowną w wysokości 5% całkowitego wynagrodzenia brutto za każdy dzień opóźnienia, co może być uznane za nieuzasadnione i nieproporcjonalne wobec skali szkody, co może prowadzić do jej uznania za niezgodną z prawem.
  ...
  [21] OK -> WYSOKIE | KARA_UMOWNA      | Klauzula pozwala Zamawiającemu potrącać kary umowne bez wyroku sądu, co może prowadzić do nieuczciwego postępowania i braku prawnej ochrony stronie wykonawczej.
  [23] OK -> WYSOKIE | ODPOWIEDZIALNOSC | Klauzula przewiduje nieograniczoną odpowiedzialność Wykonawcy za utratę danych, co może prowadzić do nieproporcjonalnych skutków prawnych i finansowych nawet w przypadku braku winy.

Gotowe! Zaakceptowano: 24 (train=18, valid=6) | Odrzucono: 0 | Katalog: /tmp/m8_dane
```

> **W produkcji:** zauważ w powyższych etykietach drobny niuans — nauczyciel `14B` był lekko asekuracyjny (np. ocenił standardowy 14-dniowy termin płatności jako `SREDNIE` zamiast `NISKIE`). W realnym projekcie komercyjnym **zawsze** wykonujesz ręczny przegląd (lub weryfikację modelem `32B` + prawnikiem) na wygenerowanym zbiorze `200–1 000` rekordów przed treningiem! Nasz zbiór 24 przykładów służy do błyskawicznego warsztatu w Lekcji 2 — i pokaże ci zarówno potęgę LoRA, jak i realny efekt zbyt małego zbioru (przeuczenie po 20 iteracji).

## Ćwiczenia

1. **Podmiana nauczyciela na `Qwen3-32B-Q4_K_M` (profil PRO).** Uruchom `01-destylacja-teacher` na `Qwen/Qwen3-32B-GGUF:Q4_K_M` (`18,40 GiB`) do katalogu `/tmp/m8_dane_32b` i porównaj oceny dla klauzul nr 3 (termin 14 dni), 6 (limit odpowiedzialności 6 mies.) i 20 (60-dniowe wypowiedzenie). Czy większy nauczyciel precyzyjniej odróżnia klauzule bezpieczne (`NISKIE`) od ryzykownych?
2. **Wzbogacenie walidatora destylacji o deduplikację i balans klas.** Dopisz w `01-destylacja-teacher/main.go` zliczanie rozkładu klas (`NISKIE` / `SREDNIE` / `WYSOKIE`) na końcu programu i wypisz ostrzeżenie, jeśli którakolwiek klasa stanowi poniżej 15% zbioru (niezbalansowany zbiór uczy model stronniczości!).
3. **Analiza drzewa decyzyjnego (3 projekty).** Dla każdego przypadku zdecyduj: *Prompting / JSON Schema / Workflow / RAG / Fine-tuning LoRA* i podaj jedno zdanie powodu:
   - *(a)* asystent odpowiadający z codziennie aktualizowanego cennika 500 produktów,
   - *(b)* klasyfikator 100 000 krótkich zgłoszeń dziennie na laptopie 8 GB wymagający specyficznego żargonu bankowego bez 1 500-tokenowego promptu *few-shot*,
   - *(c)* ekstrakcja 6 pól z faktury VAT do struktury Go.

<details><summary>Rozwiązania referencyjne</summary>

1. **Jakość nauczyciela `32B` vs `14B`:** `Qwen3-32B` (szczególnie po dopisaniu 1-zdaniowej definicji `NISKIE = standardowy, zbalansowany zapis rynkowy`) znacznie rzadziej zawyża ryzyko rutynowych klauzul (14 dni płatności, 60 dni wypowiedzenia) i generuje jeszcze bardziej naturalny polski język prawniczy.
2. **Kontrola balansu klas:** zlicz `licznik[ocena.Ryzyko]++` w pętli i sprawdź `float64(cnt)/float64(len(zaakceptowane)) < 0.15`; jeśli klasa `NISKIE` jest niedoreprezentowana, wygeneruj dodatkowe klauzule bezpieczne przed uruchomieniem LoRA.
3. **Drzewo decyzyjne:** *(a)* **RAG / Tool Use** (dane zmieniają się codziennie — nigdy nie wpiekaj cennika w wagi!), *(b)* **Fine-tuning LoRA (destylacja PRO → NEO)** (kompresja długiego promptu domenowego w 15 MiB adapter przyspiesza masowe przetwarzanie na 8 GB RAM), *(c)* **Structured Outputs (JSON Schema) + deterministyczny walidator w aplikacji** (zero potrzeby treningu).

</details>

## Ściągawka

| Krok przed fine-tuningiem | Cel |
|---|---|
| Drzewo decyzyjne | Wyłącz najpierw: Prompting → JSON Schema → Workflow → RAG |
| Licencja nauczyciela i ucznia | Obie muszą być permisywne (**Apache 2.0 / MIT**) — zakaz destylacji z Llama! |
| Rejection Sampling | Waliduj każdą odpowiedź nauczyciela deterministycznym kodem przed zapisem do `train.jsonl` |
| Podział zbioru | Zawsze oddzielaj `valid.jsonl` (niepokazywane podczas treningu) do wykrycia przeuczenia |

## Podsumowanie

1. **Fine-tuning LoRA** to ostatni szczebel drzewa decyzyjnego — opłaca się, gdy chcesz wbudować styl, żargon domenowy lub skompresować ciężki prompt w mały, szybki model.
2. **LoRA / QLoRA** zamraża oryginalne wagi modelu i trenuje wyłącznie dwie cienkie macierze niskiego rzędu ($r = 8$), redukując liczbę trenowanych parametrów poniżej **`0,1%`**.
3. Nasz lokalny generator destylacji w Go (`Qwen3-14B` → `WalidujPrzyklad`) wyprodukował w 100% offline zwalidowany zbiór `train.jsonl` (`18`) i `valid.jsonl` (`6`) gotowy do treningu w **Lekcji 2 (warsztat MLX LoRA)**.

<!-- nawigacja -->

---

**Poprzednia lekcja:** [Moduł 7, Lekcja 2: Lokalne Audio offline (STT i TTS)](../07-multimodalnosc-vision-audio/02-lokalne-audio-stt-i-tts.md) · **Następna lekcja:** [2. Warsztat LoRA w MLX, konwersja do GGUF, Multi-LoRA i DPO/GRPO](02-lora-mlx-multi-lora-i-dpo.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
