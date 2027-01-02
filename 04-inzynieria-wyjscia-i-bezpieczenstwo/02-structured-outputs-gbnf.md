---
id: "02"
title: "Structured Outputs: JSON Schema, gramatyki GBNF i walidacja biznesowa"
difficulty: "intermediate"
section: "04-inzynieria-wyjscia-i-bezpieczenstwo"
prerequisites:
  - "04-inzynieria-wyjscia-i-bezpieczenstwo/01-prompting-i-thinking-budget.md"
---

# 2. Structured Outputs: JSON Schema, gramatyki GBNF i walidacja biznesowa

## Informacje o module

- **Poziom trudności:** intermediate
- **Wymagania wstępne:** [1. Prompt engineering dla SLM i Thinking Budget](01-prompting-i-thinking-budget.md) oraz pobrany model `Qwen/Qwen3-4B-GGUF:Q4_K_M` (2,32 GiB).
- **Profile sprzętowe:** oba (NEO 8 GB / PRO 48 GB).
- **Cele nauki:**
  1. Zrozumieć, jak **wyjście ustrukturyzowane (*Structured Outputs*)** wymusza 100% poprawną składnię JSON na poziomie samplera (maskowanie logitów, gramatyka **GBNF**).
  2. Zbudować w Go ekstraktor danych z polskich maili i notatek księgowych bezpośrednio do struktury `Faktura` przez `response_format` (`json_schema`).
  3. Zabezpieczyć się przed dwoma realnymi pułapkami produkcyjnymi, których sam JSON Schema nie chroni: **ucięciem JSON przez `max_tokens` (`finish_reason == "length"`)** oraz **błędami semantycznymi / arytmetycznymi** (np. `netto + VAT != brutto`).

---

## Problem: „Proszę zwrócić czysty JSON bez markdownu” nie działa w produkcji

Jeśli kiedykolwiek próbowałeś parsować odpowiedź małego modelu językowego zwykłym `json.Unmarshal`, znasz ten scenariusz. Prosisz grzecznie w prompcie systemowym: *„Zwróć wyłącznie poprawny JSON, bez żadnych komentarzy ani bloków kodu”*. Przez dwadzieścia prób wszystko działa, a dwudziesta pierwsza psuje cały pipeline, bo model:
- otoczył JSON znacznikami ```` ```json ... ``` ````,
- dopisał na końcu uprzejme zdanie `Mam nadzieję, że to pomoże!`,
- użył pojedynczych apostrofów zamiast cudzysłowów albo zapomniał zamknąć klamry,
- zmienił nazwę pola z `brutto_pln` na `kwotaBrutto` albo wpisał `"2460,00 zł"` jako napis zamiast liczby `2460.00`.

Dla 4-miliardowego SLM prośba w prompcie jest wyłącznie **sugestią statystyczną**. W aplikacji komercyjnej — na przykład w systemie księgowym wczytującym tysiąc faktur dziennie — potrzebujesz **twardej gwarancji na poziomie tokenów**, a nie życzeniowego myślenia. Tę gwarancję dają **Structured Outputs** (wyjścia ustrukturyzowane), oparte w `llama.cpp` o gramatyki formalne **GBNF** i kompilację ze standardowego **JSON Schema**.

## 1. Jak działa wymuszanie struktury na poziomie samplera?

Wróć na chwilę do Lekcji 3 z Modułu 1 (sampling i logity). W każdym kroku generowania model wylicza wektor **logitów** (surowych ocen) dla całego swojego słownika (w `Qwen3` to `151 936` tokenów). Zwykły sampler wybiera spośród nich zwycięzcę na podstawie `temperature`, `top_p` i `min_p`.

Gdy włączysz w `llama-server` gramatykę **GBNF** (*GGML BNF Grammar*) albo pole `response_format` typu `json_schema`, dzieje się coś niezwykle eleganckiego:
1. Serwer kompiluje twój JSON Schema na deterministyczny automat stanowy gramatyki GBNF (np. „na początku musi wystąpić `{`, potem klucz `"brutto_pln":`, potem wyłącznie cyfry i opcjonalna kropka dziesiętna, a w polu `"kategoria"` wyłącznie jeden z czterech napisów: `"IT"`, `"BIURO"`, `"TRANSPORT"`, `"USLUGI"`).
2. Przed wyborem każdego kolejnego tokenu sampler pyta automat gramatyczny: *„które tokeny ze słownika są w tym stanie składniowo legalne?”*.
3. Wszystkim nielegalnym tokenom — na przykład backtickom ```` ``` ````, polskim komentarzom albo tekstowi w miejscu liczby — sampler ustawia logit na **`-∞` (prawdopodobieństwo równe dokładnie `0`)** jeszcze przed funkcją `softmax`!

Model fizycznie **nie może** wygenerować tokenu łamiącego schemat, ponieważ takie tokeny mają zerową szansę wyboru. Zamiast błagać model o format w prompcie, zamykasz mu drogę ucieczki w samym samplerze.

### Kiedy bezpośredni GBNF, a kiedy JSON Schema?

- **JSON Schema (`response_format.type = "json_schema"`)** to wybór domyślny dla 95% zadań aplikacyjnych: jest standardowy (działa identycznie w `llama-server`, vLLM i większości klientów OpenAI), czytelny i pozwala używać wzorców regex (`"pattern": "^\\d{10}$"`), wyliczeń (`"enum"`) oraz blokady nadmiarowych pól (`"additionalProperties": false`).
- **Surowy GBNF** (pole `"grammar"` w żądaniu `llama-server` lub `--grammar-file`) przydaje się, gdy potrzebujesz formatu **innego niż JSON** — na przykład czystej listy CSV, pojedynczego zapytania SQL `SELECT`, albo odpowiedzi ograniczonej dokładnie do jednego z czterech słów (`root ::= "FAKTURA" | "AWARIA" | "REKLAMACJA" | "INNE"`).

## 2. Czego Structured Outputs NIE gwarantują (dwie pułapki produkcyjne)

W materiałach marketingowych często zobaczysz hasło: *„JSON Schema = zero błędów w produkcji”*. To niebezpieczne uproszczenie. Zanim napiszemy kod, zapamiętaj dwie twarde granice tej techniki:

1. **Ucięcie bufora przez `max_tokens` (`finish_reason == "length"`).** Gramatyka pilnuje poprawności każdego kolejnego tokenu, ale **nie potrafi zmusić modelu, żeby zmieścił się w limicie długości**. Jeśli ustawisz zbyt mały `max_tokens` (albo dokument ma wiele pozycji), serwer brutalnie przerwie generowanie w połowie napisu — a twój `json.Unmarshal` dostanie uszkodzony fragment `{ "brutto_pln": 2460.00, "data`. Dlatego w kodzie aplikacji **zawsze** sprawdzaj `finish_reason != "length"` przed parsowaniem i rezerwuj zapas tokenów!
2. **Poprawność składniowa ≠ poprawność semantyczna ani biznesowa.** Gramatyka zagwarantuje, że `netto_pln`, `vat_pln` i `brutto_pln` są liczbami, ale **nie sprawdzi**, czy `netto + VAT == brutto` ani czy suma zgadza się z rzeczywistością! Co więcej, zbyt ciasny `enum` bez jasnego opisu kategorii nadal pozwala modelowi wybrać poprawną składniowo, ale merytorycznie błędną etykietę (zaraz zobaczysz to na żywo w naszych pomiarach!). Dlatego po każdym `json.Unmarshal` w produkcji stawiamy **deterministyczny walidator biznesowy w kodzie aplikacji**.

## 3. Ekstraktor faktur w Go (`02-structured-outputs`)

Napiszmy kompletny program w Go, który:
- definiuje sztywną strukturę `Faktura` oraz odpowiadający jej `SchematFaktury()` z walidacją regex dla daty (`YYYY-MM-DD`), 10-cyfrowego NIP-u oraz wyliczenia kategorii (`enum`),
- sprawdza jawnie przypadek brzegowy ucięcia (`finish_reason == "length"`),
- przepuszcza wynik przez walidator biznesowy `WalidujFakture` (m.in. spójność arytmetyczna `|netto + VAT - brutto| <= 0.02`),
- testuje na żywo trzy scenariusze: poprawny mail z fakturą IT, notatkę z błędną arytmetyką w źródle oraz celowe ucięcie przy `max_tokens=24`.

```go
// plik: 02-structured-outputs/main.go
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

// Faktura to sztywna struktura biznesowa wyodrębniana z nieustrukturyzowanego tekstu.
type Faktura struct {
	Numer      string  `json:"numer"`
	Data       string  `json:"data"`
	Sprzedawca string  `json:"sprzedawca"`
	NIP        string  `json:"nip"`
	NettoPLN   float64 `json:"netto_pln"`
	VatPLN     float64 `json:"vat_pln"`
	BruttoPLN  float64 `json:"brutto_pln"`
	Kategoria  string  `json:"kategoria"`
}

var (
	wzórDaty = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	wzórNIP  = regexp.MustCompile(`^\d{10}$`)
)

// WalidujFakture sprawdza reguły biznesowe, których nie gwarantuje sam schemat JSON:
// format daty, 10 cyfr NIP, dodatnie kwoty oraz spójność netto + VAT = brutto.
func WalidujFakture(f Faktura) []string {
	var bledy []string
	if strings.TrimSpace(f.Numer) == "" {
		bledy = append(bledy, "brak numeru faktury")
	}
	if !wzórDaty.MatchString(f.Data) {
		bledy = append(bledy, fmt.Sprintf("niepoprawny format daty %q (wymagany YYYY-MM-DD)", f.Data))
	}
	cyfryNIP := strings.ReplaceAll(strings.ReplaceAll(f.NIP, "-", ""), " ", "")
	if !wzórNIP.MatchString(cyfryNIP) {
		bledy = append(bledy, fmt.Sprintf("niepoprawny NIP %q (wymagane 10 cyfr)", f.NIP))
	}
	if f.NettoPLN <= 0 || f.BruttoPLN <= 0 || f.VatPLN < 0 {
		bledy = append(bledy, "kwoty netto i brutto muszą być dodatnie, a VAT nieujemny")
	}
	if math.Abs((f.NettoPLN+f.VatPLN)-f.BruttoPLN) > 0.02 {
		bledy = append(bledy, fmt.Sprintf("niespójna suma: %.2f + %.2f != %.2f", f.NettoPLN, f.VatPLN, f.BruttoPLN))
	}
	return bledy
}

// SchematFaktury zwraca definicję JSON Schema wymuszaną na poziomie samplera w llama-server.
func SchematFaktury() map[string]any {
	return map[string]any{
		"type": "json_schema",
		"json_schema": map[string]any{
			"name":   "faktura",
			"strict": true,
			"schema": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"numer", "data", "sprzedawca", "nip", "netto_pln", "vat_pln", "brutto_pln", "kategoria"},
				"properties": map[string]any{
					"numer":      map[string]any{"type": "string"},
					"data":       map[string]any{"type": "string", "pattern": `^\d{4}-\d{2}-\d{2}$`},
					"sprzedawca": map[string]any{"type": "string"},
					"nip":        map[string]any{"type": "string", "pattern": `^\d{10}$`},
					"netto_pln":  map[string]any{"type": "number"},
					"vat_pln":    map[string]any{"type": "number"},
					"brutto_pln": map[string]any{"type": "number"},
					"kategoria":  map[string]any{"type": "string", "enum": []string{"IT", "BIURO", "TRANSPORT", "USLUGI"}},
				},
			},
		},
	}
}

type zadanieJSON struct {
	Model              string         `json:"model"`
	Messages           []map[string]string `json:"messages"`
	Temperature        float64        `json:"temperature"`
	Seed               int            `json:"seed"`
	MaxTokens          int            `json:"max_tokens"`
	ResponseFormat     map[string]any `json:"response_format,omitempty"`
	ChatTemplateKwargs map[string]any `json:"chat_template_kwargs,omitempty"`
}

type odpowiedzJSON struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// WyodrebnijFakture wysyła tekst do serwera ze sztywnym JSON Schema i dekoduje wynik do Faktura.
func WyodrebnijFakture(ctx context.Context, klient *http.Client, url, model, tekst string, maxTok int) (Faktura, string, string, error) {
	cialo, err := json.Marshal(zadanieJSON{
		Model: model,
		Messages: []map[string]string{
			{"role": "system", "content": "Wyodrębnij dane faktury z podanego maila do JSON. NIP zapisz jako 10 cyfr bez myślników. Datę zapisz jako YYYY-MM-DD."},
			{"role": "user", "content": tekst},
		},
		Temperature:        0,
		Seed:               42,
		MaxTokens:          maxTok,
		ResponseFormat:     SchematFaktury(),
		ChatTemplateKwargs: map[string]any{"enable_thinking": false},
	})
	if err != nil {
		return Faktura{}, "", "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return Faktura{}, "", "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := klient.Do(req)
	if err != nil {
		return Faktura{}, "", "", fmt.Errorf("połączenie z %s nie powiodło się: %w", url, err)
	}
	defer resp.Body.Close()

	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return Faktura{}, "", "", err
	}
	if resp.StatusCode != http.StatusOK {
		return Faktura{}, "", "", fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}

	var odp odpowiedzJSON
	if err := json.Unmarshal(dane, &odp); err != nil {
		return Faktura{}, "", "", err
	}
	if len(odp.Choices) == 0 {
		return Faktura{}, "", "", fmt.Errorf("brak choices w odpowiedzi")
	}

	surowy := strings.TrimSpace(odp.Choices[0].Message.Content)
	finish := odp.Choices[0].FinishReason

	// Krytyczna kontrola: nawet z gramatyką JSON Schema ucięcie przez max_tokens psuje JSON!
	if finish == "length" {
		return Faktura{}, surowy, finish, fmt.Errorf("odpowiedź ucięta przez limit max_tokens (finish_reason=length)")
	}

	var f Faktura
	if err := json.Unmarshal([]byte(surowy), &f); err != nil {
		return Faktura{}, surowy, finish, fmt.Errorf("błąd dekodowania JSON: %w", err)
	}
	return f, surowy, finish, nil
}

func main() {
	urlFlag := flag.String("url", "", "adres serwera (domyślnie SLM_URL lub http://127.0.0.1:8080)")
	modelFlag := flag.String("model", "", "nazwa modelu")
	flag.Parse()

	url := strings.TrimSpace(*urlFlag)
	if url == "" {
		url = strings.TrimSpace(os.Getenv("SLM_URL"))
	}
	if url == "" {
		url = "http://127.0.0.1:8080"
	}
	model := strings.TrimSpace(*modelFlag)
	if model == "" {
		if strings.EqualFold(os.Getenv("SLM_PROFILE"), "pro") {
			model = "Qwen/Qwen3-14B-GGUF:Q4_K_M"
		} else {
			model = "Qwen/Qwen3-4B-GGUF:Q4_K_M"
		}
	}

	dokumenty := []struct {
		nazwa string
		tekst string
	}{
		{
			nazwa: "Mail z fakturą IT (poprawny)",
			tekst: "Cześć, przesyłam rozliczenie za hosting serwerów. Faktura nr FV/2026/04/112 wystawiona 14 kwietnia 2026 przez Chmura Lokalna Sp. z o.o. (NIP 521-304-98-12). Kwota netto 2000,00 zł, VAT 23% wynosi 460,00 zł, razem do zapłaty 2460,00 zł.",
		},
		{
			nazwa: "Notatka z błędną arytmetyką w źródle",
			tekst: "Faktura FV/2026/04/205 z dnia 2026-04-18 od Kurier Szybki S.A., NIP 7792014455, usługa przewozu paczek. Netto: 500 PLN, VAT: 115 PLN, do zapłaty wpisano błędnie 650 PLN.",
		},
	}

	klient := &http.Client{Timeout: 60 * time.Second}
	ctx := context.Background()

	fmt.Printf("=== 1. Ekstrakcja przez JSON Schema (model: %s) ===\n", model)
	for _, dok := range dokumenty {
		f, surowy, finish, err := WyodrebnijFakture(ctx, klient, url, model, dok.tekst, 256)
		fmt.Printf("\n[%s] finish_reason=%s\n", dok.nazwa, finish)
		if err != nil {
			fmt.Printf("  BŁĄD: %v\n  Surowy: %s\n", err, surowy)
			continue
		}
		fmt.Printf("  JSON: %s\n", surowy)
		if bledy := WalidujFakture(f); len(bledy) > 0 {
			fmt.Printf("  WALIDACJA BIZNESOWA: ODRZUCONO (%s)\n", strings.Join(bledy, "; "))
		} else {
			fmt.Printf("  WALIDACJA BIZNESOWA: OK (FV=%s, NIP=%s, brutto=%.2f PLN, kat=%s)\n",
				f.Numer, f.NIP, f.BruttoPLN, f.Kategoria)
		}
	}

	fmt.Printf("\n=== 2. Przypadek brzegowy: JSON Schema + zbyt niski max_tokens=24 ===\n")
	_, surowy, finish, err := WyodrebnijFakture(ctx, klient, url, model, dokumenty[0].tekst, 24)
	fmt.Printf("  finish_reason=%s | err=%v\n  Ucięty bufor: %s\n", finish, err, surowy)
}
```

## 4. Uruchomienie i analiza prawdziwych wyników (`Qwen3-4B-Q4_K_M`)

Uruchom `llama-server` w pierwszym terminalu (w `nix-shell` w katalogu `04-inzynieria-wyjscia-i-bezpieczenstwo/`):

```console
llama-server -hf Qwen/Qwen3-4B-GGUF:Q4_K_M --host 127.0.0.1 --port 8080 -c 4096 -np 1
```

W drugim terminalu uruchom testy jednostkowe oraz ekstraktor z katalogu `04-inzynieria-wyjscia-i-bezpieczenstwo/code/02-structured-outputs/`:

```console
go test -v ./... && go run . -url http://127.0.0.1:8080 -model Qwen/Qwen3-4B-GGUF:Q4_K_M
```

Rzeczywisty wynik na Apple M4 Pro:

```text
=== 1. Ekstrakcja przez JSON Schema (model: Qwen/Qwen3-4B-GGUF:Q4_K_M) ===

[Mail z fakturą IT (poprawny)] finish_reason=stop
  JSON: {
  "brutto_pln": 2460.00,
  "data": "2026-04-14",
  "kategoria": "TRANSPORT",
  "netto_pln": 2000.00,
  "nip": "5213049812",
  "numer": "FV/2026/04/112",
  "sprzedawca": "Chmura Lokalna Sp. z o.o.",
  "vat_pln": 460.00
}
  WALIDACJA BIZNESOWA: OK (FV=FV/2026/04/112, NIP=5213049812, brutto=2460.00 PLN, kat=TRANSPORT)

[Notatka z błędną arytmetyką w źródle] finish_reason=stop
  JSON: {
  "brutto_pln": 650,
  "data": "2026-04-18",
  "kategoria": "USLUGI",
  "netto_pln": 500,
  "nip": "7792014455",
  "numer": "FV/2026/04/205",
  "sprzedawca": "Kurier Szybki S.A.",
  "vat_pln": 115
}
  WALIDACJA BIZNESOWA: ODRZUCONO (niespójna suma: 500.00 + 115.00 != 650.00)

=== 2. Przypadek brzegowy: JSON Schema + zbyt niski max_tokens=24 ===
  finish_reason=length | err=odpowiedź ucięta przez limit max_tokens (finish_reason=length)
  Ucięty bufor: {
  "brutto_pln": 2460.00,
  "data
```

Zatrzymaj się przy **trzech** niezwykle ważnych obserwacjach z tego prawdziwego wyjścia:

1. **Składnia i formatowanie — bezbłędne:** model zamienił polską datę `14 kwietnia 2026` na `2026-04-14`, usunął myślniki z NIP `521-304-98-12` (wymuszone regexem `^\d{10}$` w schemacie!) i wyodrębnił wszystkie kwoty liczbowe bez ani jednego znaku markdown.
2. **Walidacja biznesowa złapała błąd w drugim dokumencie:** w notatce wpisano błędnie `650 PLN` zamiast `615 PLN`. Model grzecznie przepisał liczby z tekstu do poprawnego JSON-a, ale nasz kod `WalidujFakture` natychmiast odrzucił rekord z komunikatem `niespójna suma: 500.00 + 115.00 != 650.00` — dokładnie tak działa pętla walidacji przed zapisem do bazy (w Module 5 przekażemy taki komunikat z powrotem do modelu w pętli samonaprawczej!).
3. **Subtelna pułapka kolejności pól i semantyki w `enum`!** Zobacz uważnie, co wpisał model w polu `kategoria` dla „hosting serwerów”: `"TRANSPORT"`, a dla „Kurier Szybki S.A.”: `"USLUGI"`! Dlaczego? Spójrz na kolejność kluczy w JSON: serwer ułożył pola alfabetycznie (`brutto_pln`, `data`, `kategoria`, `netto_pln`, `nip`, `numer`, `sprzedawca`...). Kiedy model decydował o polu `kategoria`, nie miał w schemacie żadnego opisu `description`, co oznacza każda kategoria, a dodatkowo pole `sprzedawca` generował dopiero **później**! W produkcji zawsze:
   - dodawaj konkretne definicje kategorii w prompcie systemowym (np. `IT = serwery, hosting, oprogramowanie; TRANSPORT = kurier, przewóz paczek`),
   - pamiętaj, że **Structured Outputs wymuszają wyłącznie kształt JSON, nigdy jego sens** — semantykę dopinasz przykładami *few-shot* i twardą walidacją w kodzie aplikacji.

4. **Potwierdzony przypadek brzegowy ucięcia:** przy `max_tokens=24` serwer urwał generowanie w połowie klucza `"data` i ustawił `finish_reason="length"`, co nasza funkcja `WyodrebnijFakture` wyłapała od razu przed wywołaniem `json.Unmarshal`.

## Ćwiczenia

1. **Poprawa trafności kategorii w JSON Schema.** W `02-structured-outputs/main.go` rozszerz prompt systemowy w `WyodrebnijFakture` o jedno zdanie definiujące kategorie (`"Kategorie: IT (hosting, serwery, software), TRANSPORT (kurier, przewozy), BIURO (artykuły biurowe), USLUGI (pozostałe)."`). Uruchom ponownie `go run .` i sprawdź, czy pierwszy dokument dostanie teraz `"IT"`, a drugi `"TRANSPORT"`.
2. **Walidacja sumy kontrolnej NIP w Go.** Polski NIP ma 10 cyfr i wagową sumę kontrolną (`wagi = [6, 5, 7, 2, 3, 4, 5, 6, 7]`, reszta z dzielenia przez `11` musi równać się ostatniej cyfrze; jeśli wynosi `10`, NIP jest niepoprawny). Dopisz funkcję `PoprawnyNIP(nip string) bool` do `WalidujFakture` i test jednostkowy w `main_test.go`.
3. **Gramatyka GBNF zamiast pełnego JSON-a.** Wyślij przez `curl` zapytanie na `http://127.0.0.1:8080/v1/chat/completions` z polem `"grammar": "root ::= \"IT\" | \"BIURO\" | \"TRANSPORT\" | \"USLUGI\""` zamiast `response_format` i porównaj liczbę wygenerowanych tokenów z pełnym JSON Schema.

<details><summary>Rozwiązania referencyjne</summary>

1. **Efekt doprecyzowania kategorii:** po dodaniu definicji 4 kategorii w prompcie systemowym `Qwen3-4B` przypisuje hosting serwerów jednoznacznie do `"IT"`, a przewozy paczek do `"TRANSPORT"` — potwierdzając zasadę, że gramatyka pilnuje formy, a jasne definicje / *few-shot* pilnują znaczenia.
2. **Implementacja `PoprawnyNIP` w Go:**
   ```go
   func PoprawnyNIP(nip string) bool {
       if !wzórNIP.MatchString(nip) {
           return false
       }
       wagi := [9]int{6, 5, 7, 2, 3, 4, 5, 6, 7}
       suma := 0
       for i := 0; i < 9; i++ {
           suma += int(nip[i]-'0') * wagi[i]
       }
       kontrolna := suma % 11
       return kontrolna != 10 && kontrolna == int(nip[9]-'0')
   }
   ```
   *(Uwaga: fikcyjny NIP `5213049812` z przykładu testowego ma inną sumę kontrolną — w teście użyj poprawnego technicznie NIP-u testowego, np. `5261040828`, albo sprawdź czy funkcja poprawnie odrzuca błędny NIP!)*
3. **Porównanie tokenów dla surowego GBNF:** gramatyka z czterema dozwolonymi etykietami wymusza odpowiedź o długości **1–2 tokenów** zamiast ~50–60 tokenów pełnego obiektu JSON — idealne rozwiązanie do ultraszybkich routerów klasyfikujących (użyjemy tego wzorca w Module 5).

</details>

## Ściągawka

| Zasada Structured Outputs | Jak wdrożyć w aplikacji / `llama-server` |
|---|---|
| Gwarancja składni JSON | `response_format: {"type": "json_schema", "json_schema": {"strict": true, ...}}` |
| Brak dodatkowych pól | `"additionalProperties": false` + jawna tablica `"required"` |
| Wyłącz tryb myślenia przy ekstrakcji | `chat_template_kwargs: {"enable_thinking": false}` |
| Ochrona przed uciętym JSON | Sprawdzaj `finish_reason == "length"` przed `json.Unmarshal` |
| Poprawność biznesowa | Zawsze uruchamiaj deterministyczny walidator w kodzie aplikacji (`netto + VAT == brutto`, sumy kontrolne) |

## Podsumowanie

1. **Structured Outputs** (JSON Schema / GBNF) maskują logity niedozwolonych tokenów do `-∞` przed losowaniem, eliminując błędy składni JSON i dopiski markdown w odpowiedziach SLM.
2. Na `Qwen3-4B-Q4_K_M` schemat wymusił poprawny format daty `YYYY-MM-DD`, 10-cyfrowy NIP bez myślników oraz typy liczbowe — ale nasz test pokazał też, że bez definicji kategorii w prompcie model potrafi wybrać składniowo poprawny, lecz merytorycznie błędny element z `enum`.
3. Zbyt niski `max_tokens` (`24`) ucina odpowiedź w połowie JSON mimo włączonego JSON Schema (`finish_reason == "length"`), a błędów arytmetycznych w źródle nie wyłapie żadna gramatyka — dlatego zawsze łącz **JSON Schema + kontrolę `finish_reason` + deterministyczny walidator biznesowy w kodzie aplikacji**.

<!-- nawigacja -->

---

**Poprzednia lekcja:** [1. Prompt engineering dla SLM i Thinking Budget](01-prompting-i-thinking-budget.md) · **Następna lekcja:** [3. Function Calling / Tool Use i lokalny serwer MCP w Go](03-tool-use-i-lokalny-mcp.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
