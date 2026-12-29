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
