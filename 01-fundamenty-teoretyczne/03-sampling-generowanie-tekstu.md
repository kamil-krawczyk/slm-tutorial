---
id: "03"
title: "Proces generowania tekstu: logity, prawdopodobieństwa i sampling"
difficulty: "beginner"
section: "01-fundamenty-teoretyczne"
prerequisites:
  - "01-fundamenty-teoretyczne/02-transformer-tokeny-kv-cache.md"
---

# 3. Proces generowania tekstu: logity, prawdopodobieństwa i sampling

## Informacje o module

- **Poziom trudności:** beginner
- **Wymagania wstępne:** [2. Architektura Transformera w pigułce praktyka](02-transformer-tokeny-kv-cache.md) oraz podstawy Go. Znajomość rachunku prawdopodobieństwa poza procentami nie jest potrzebna.
- **Cele nauki:**
  1. Policzyć ręcznie przejście od surowych logitów do rozkładu prawdopodobieństwa przez `softmax` z różną temperaturą (`temperature`).
  2. Rozróżniać działanie filtrów `top_k`, `top_p` i `min_p` oraz wiedzieć, dlaczego `min_p` chroni przed bełkotem przy wyższej temperaturze.
  3. Wyjaśnić, jak działa `repeat_penalty` (dla dodatnich i ujemnych logitów) i dlaczego wysoka kara psuje generowanie JSON i kodu.
  4. Dobrać parametry samplingu pod ekstrakcję JSON / kod kontra tekst redakcyjny oraz rozumieć granice determinizmu na GPU.

---

W poprzedniej lekcji prześledziłeś drogę tekstu od tokenów przez embeddingi i warstwy Transformera aż do wyjścia sieci. Na końcu tej drogi model nie zwraca gotowego słowa. Zwraca gigantyczną tablicę surowych liczb — po jednej dla każdego tokenu w swoim słowniku (w `Qwen3` jest ich dokładnie 151 936). Dopiero osobny krok po stronie silnika inferencji, zwany **samplingiem** (ang. *sampling*, próbkowaniem), zamienia tę tablicę w konkretny następny token.

To właśnie tutaj rozstrzyga się, czy mały model zwróci czysty, powtarzalny JSON, czy zacznie wplatać chińskie znaki i losowe nazwy bibliotek w środku polskiego zdania, albo wpadnie w nieskończoną pętlę powtórzeń. W tej lekcji policzysz krok po kroku matematykę samplingu na pięciu tokenach, a potem sprawdzisz na żywym `llama-server`, jak presety `temperature`, `top_k`, `top_p`, `min_p` i `repeat_penalty` zmieniają odpowiedzi na tym samym prompcie — w tym jak agresywne `repeat_penalty` potrafi rozbić poprawny JSON nawet na 14-miliardowym modelu.

Wszystkie polecenia wykonujesz w katalogu `slm-tutorial/01-fundamenty-teoretyczne/` wewnątrz `nix-shell`.

## 1. Od logitów do prawdopodobieństw (`softmax` i `temperature`)

Ostatnia warstwa modelu wylicza dla każdego tokenu w słowniku jedną liczbę rzeczywistą — może ona być dodatnia, ujemna albo równa zero. Ta surowa ocena nazywa się **logitem** (ang. *logit*). Im wyższy logit, tym bardziej model uważa dany token za pasującą kontynuację dotychczasowego tekstu.

Wyobraź sobie, że model dopisał właśnie fragment `"W fakturze brakuje numeru "` i dla pięciu przykładowych kandydatów ze słownika wystawił surowe logity:
- `"NIP"`: `4,2`
- `"konta"`: `3,5`
- `"zamówienia"`: `2,1`
- `"telefonu"`: `0,8`
- `"smoka"`: `-1,5`

Same logity nie są jeszcze prawdopodobieństwami, bo nie sumują się do 100% i mogą być ujemne. Żeby zamienić je na prawdopodobieństwa, silnik stosuje funkcję **softmax** (ang. *softmax*) z parametrem **temperatury** (`temperature`, oznaczanym $T > 0$):

$$p_i = \frac{e^{z_i / T}}{\sum_j e^{z_j / T}}$$

W kodzie przed wywołaniem funkcji wykładniczej $e^x$ zawsze odejmujemy od wszystkich wykładników największą wartość $M = \max_j (z_j / T)$. Matematycznie nic to nie zmienia (czynnik $e^M$ skraca się w liczniku i mianowniku), ale chroni arytmetykę zmiennoprzecinkową `float64` przed przepełnieniem (`+Inf`), gdy logity są duże, a temperatura mała.

Sprawdźmy na naszych pięciu liczbach, co dokładnie robi zmiana temperatury $T$:

- **Przy $T = 1{,}0$ (rozkład bazowy):** wykładniki to po prostu surowe logity. Różnica między `"NIP"` (`4,2`) a `"konta"` (`3,5`) wynosi `0,7`, a $e^{0{,}7} \approx 2{,}01$, więc `"NIP"` jest dokładnie dwa razy bardziej prawdopodobne niż `"konta"`. Po zsumowaniu wszystkich pięciu wyrazów dostajemy: `"NIP"` **60,4%**, `"konta"` **30,0%**, `"zamówienia"` **7,4%**, `"telefonu"` **2,0%**, `"smoka"` **0,2%**.
- **Przy $T = 0{,}2$ (chłodzenie / wyostrzanie):** każdy logit dzielimy przez `0,2`, czyli mnożymy razy 5! Różnica między `"NIP"` a `"konta"` rośnie z `0,7` do `3,5`, a $e^{3{,}5} \approx 33{,}1$. Lider zgarnia niemal całą pulę: `"NIP"` **97,1%**, `"konta"` **2,9%**, a pozostałe trzy spadają poniżej `0,05%`.
- **Przy $T = 0$ (wybór zachłanny, ang. *greedy decoding*):** nie dzielimy przez zero — po prostu zawsze bez losowania bierzemy token z najwyższym logitem (`"NIP"` **100,0%**).
- **Przy $T = 1{,}5$ (podgrzewanie / spłaszczanie):** dzielenie przez `1,5` zmniejsza różnice między logitami. Lider słabnie do **50,0%**, `"zamówienia"` rośnie z `7,4%` do **12,3%**, a absurdalny token `"smoka"` zwiększa swoją szansę ponad pięciokrotnie — z `0,2%` do **1,1%**.

W pięciotokenowym przykładzie `1,1%` na `"smoka"` wygląda niegroźnie. W prawdziwym słowniku `Qwen3` masz jednak nie jednego `"smoka"`, tylko ponad sto tysięcy niepasujących tokenów (fragmentów kodu, koreańskich sylab, chińskich znaków, symboli technicznych). Przy wysokiej temperaturze ich zsumowana szansa urasta do kilkudziesięciu procent — i w każdej kolejnej sekundzie generowania losowanie wpada w śmieciowy ogon.

## 2. Filtry ucinające ogon: `top_k`, `top_p` i `min_p`

Żeby móc podnosić różnorodność odpowiedzi bez dopuszczania bezsensownych tokenów, przed losowaniem przepuszcza się kandydatów przez potok filtrów, a po odcięciu słabszych kandydatów przelicza pozostałe szanse tak, żeby znowu sumowały się do 100% (renormalizacja).

```mermaid
flowchart LR
    L["Surowe logity<br/>(cały słownik)"] --> R["repeat_penalty<br/>(kara za powtórzenia)"]
    R --> S["temperature + softmax<br/>(prawdopodobieństwa)"]
    S --> F["Filtry ogona<br/>top_k / top_p / min_p"]
    F --> D["Losowanie tokenu<br/>(generator z seed)"]
```

Trzy najważniejsze filtry różnią się tym, **jak wybierają miejsce cięcia**:

- **`top_k`** zostawia sztywną liczbę $k$ najlepszych tokenów (np. `top_k=3` w naszym przykładzie zostawia `"NIP"`, `"konta"` i `"zamówienia"`, obcinając `"telefonu"` i `"smoka"`). Wada sztywnego progu ujawnia się w dwóch skrajnościach: gdy model jest pewien jedynej poprawnej odpowiedzi (np. `"Stolica Polski to "` → `"Warszawa"` ma 99%), `top_k=40` i tak wpuszcza 39 gorszych kandydatów; gdy z kolei zdanie można zacząć na sto dobrych sposobów, `top_k=10` sztucznie zawęża słownictwo.
- **`top_p`** (*nucleus sampling*, próbkowanie jądrowe) sortuje tokeny od najbardziej prawdopodobnego i bierze **najmniejszy prefiks, którego łączna szansa osiąga próg $p$**. Dla naszego przykładu przy $T = 1{,}0$ i `top_p=0,90`: `"NIP"` (`60,4%`) + `"konta"` (`30,0%`) = `90,4% >= 90%`, więc zostają tylko te dwa tokeny (po renormalizacji **66,8%** i **33,2%**). To dopasowuje liczbę kandydatów do pewności modelu, ale przy bardzo wysokiej temperaturze (`T=1,5`–`2,0`) rozkład jest płaski, więc nawet `top_p=0,90` potrafi wpuścić tysiące śmieciowych tokenów z ogona.
- **`min_p`** rozwiązuje ten problem prostym progiem **względnym wobec lidera**: zostają tylko te tokeny, których szansa wynosi co najmniej `min_p` × $p_{\max}$. Jeśli lider ma `60,4%`, a `min_p=0,05`, próg odcięcia to `0,05 × 60,4% = 3,02%`: przechodzą `"NIP"` (`60,4%`), `"konta"` (`30,0%`) i `"zamówienia"` (`7,4%`), natomiast `"telefonu"` (`2,0%`) i `"smoka"` (`0,2%`) odpadają. Co kluczowe: gdy model jest niemal pewien odpowiedzi ($p_{\max} = 0{,}95$, czyli `95%`), próg rośnie do `4,75%` i automatycznie blokuje słabe alternatywy; gdy model rozważa wiele równie dobrych słów ($p_{\max} = 0{,}15$, czyli `15%`), próg spada do `0,75%` i zachowuje bogactwo wyboru. Dlatego w nowoczesnych silnikach (`llama.cpp`) `min_p` w okolicach `0,05`–`0,10` jest najskuteczniejszym zabezpieczeniem przed bełkotem przy wyższej temperaturze.

## 3. Kara za powtórzenia (`repeat_penalty`) i pułapka dla JSON

Małe modele potrafią wpaść w pętlę powtórzeń (zwłaszcza przy `temperature=0` i dłuższych tekstach), powielając w kółko to samo zdanie lub frazę. Parametr **`repeat_penalty`** (kara za powtórzenia) obniża logity tokenów, które wystąpiły już niedawno w kontekście. Wartość `1,0` oznacza brak kary.

Zwróć uwagę na ważny szczegół implementacyjny stosowany w `llama.cpp`. Jeśli kara wynosi $c > 1$:
- dla **dodatniego** logitu dzielimy go przez karę: $z' = z / c$ (np. `"NIP"`: $4{,}2 / 1{,}3 \approx 3{,}23$ — spada z `60,4%` do `36,6%`, oddając prowadzenie `"konta"` `48,0%`),
- dla **ujemnego** logitu **mnożymy** go przez karę: $z' = z \times c$ (np. `"smoka"`: $-1{,}5 \times 1{,}5 = -2{,}25$).

Dlaczego dwa różne wzory? Gdybyś ujemny logit `-1,5` podzielił przez `1,5`, otrzymałbyś `-1,0`, czyli liczbę **większą** (bliższą zera) — kara za powtórzenie zamiast obniżać szansę tokenu, podniosłaby ją!

> **Pułapka:** wysoka kara `repeat_penalty` (np. `1,3`–`1,8`) jest zabójcza dla **JSON, kodu źródłowego, SQL i tabel Markdown**. W tablicy obiektów JSON tokeny takie jak `"`, `:`, `,`, `{`, `}`, `true`, `false` oraz nazwy pól muszą powtarzać się dziesiątki razy. Gdy zbyt mocno je ukarzesz, model zacznie desperacko wymyślać zamienniki: cudzysłowy drukarskie (`„”`, `«»`), pełnoszerokościowe dwukropki (`：`) albo pomieszaną wielkość liter (`stAtUs`, `oK`), niszcząc poprawność składni. Za chwilę zobaczysz to na żywym modelu.

## 4. Kod symulatora i eksperyment na żywym `llama-server`

Program `code/03-sampling/main.go` łączy dwa światy w jednym pliku:
- `-tryb demo` działa bez serwera i liczy dokładną tabelę rozkładów dla naszego pięciotokenowego przykładu (`Softmax`, `FiltrTopK`, `FiltrTopP`, `FiltrMinP`, `ZastosujRepeatPenalty`).
- `-tryb serwer` wysyła ten sam polski prompt na uruchomiony `llama-server` w czterech presetach samplingu i odczytuje z pola `logprobs` prawdziwe prawdopodobieństwa (`math.Exp(logprob) * 100%`) czterech najlepszych kandydatów na pierwszy token odpowiedzi.
- `-tryb json-kara` prosi model o tablicę sześciu obiektów JSON raz przy `repeat_penalty=1.0`, a raz przy `repeat_penalty=1.8`, i sprawdza wynik funkcją `json.Valid`.

Kluczowy fragment pokazujący implementację `FiltrMinP` oraz `ZastosujRepeatPenalty`:

```go nocheck
func FiltrMinP(we []Kandydat, minP float64) []Kandydat {
	posortowane := sortujIRenormalizuj(we)
	if minP <= 0 || len(posortowane) == 0 {
		return posortowane
	}
	prog := minP * posortowane[0].Prob
	var wybrane []Kandydat
	for _, k := range posortowane {
		if k.Prob >= prog {
			wybrane = append(wybrane, k)
		}
	}
	if len(wybrane) == 0 {
		wybrane = posortowane[:1]
	}
	return sortujIRenormalizuj(wybrane)
}
```

<details><summary>Pełny plik: <code>03-sampling/main.go</code> (368 linii)</summary>

```go
// plik: 03-sampling/main.go
package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
)

// Kandydat to pojedynczy token z surowym wynikiem (logitem) i prawdopodobieństwem.
type Kandydat struct {
	Token string
	Logit float64
	Prob  float64
}

// ZastosujRepeatPenalty obniża logity tokenów, które już wystąpiły w tekście.
// Zgodnie z llama.cpp: dodatni logit dzielimy przez karę, a ujemny mnożymy,
// dzięki czemu szansa powtórzonego tokenu zawsze spada.
func ZastosujRepeatPenalty(we []Kandydat, powtorzone map[string]bool, kara float64) ([]Kandydat, error) {
	if kara <= 0 {
		return nil, fmt.Errorf("repeat_penalty musi być dodatnie, podano %.2f", kara)
	}
	wynik := slices.Clone(we)
	if kara == 1.0 || len(powtorzone) == 0 {
		return wynik, nil
	}
	for i := range wynik {
		if !powtorzone[wynik[i].Token] {
			continue
		}
		if wynik[i].Logit > 0 {
			wynik[i].Logit /= kara
		} else {
			wynik[i].Logit *= kara
		}
	}
	return wynik, nil
}

// Softmax zamienia logity na prawdopodobieństwa z uwzględnieniem temperatury.
// Temperatura 0 oznacza wybór zachłanny (greedy): 100% na token z najwyższym logitem.
func Softmax(we []Kandydat, temperatura float64) ([]Kandydat, error) {
	if len(we) == 0 {
		return nil, fmt.Errorf("pusta lista kandydatów")
	}
	if temperatura < 0 {
		return nil, fmt.Errorf("temperatura nie może być ujemna: %.2f", temperatura)
	}
	wynik := slices.Clone(we)
	if temperatura == 0 {
		najlepszy := 0
		for i := 1; i < len(wynik); i++ {
			if wynik[i].Logit > wynik[najlepszy].Logit {
				najlepszy = i
			}
		}
		for i := range wynik {
			wynik[i].Prob = 0
		}
		wynik[najlepszy].Prob = 1.0
		return wynik, nil
	}

	// Odejmujemy maksimum przed exp(), żeby uniknąć przepełnienia float64.
	maks := wynik[0].Logit / temperatura
	for i := 1; i < len(wynik); i++ {
		if v := wynik[i].Logit / temperatura; v > maks {
			maks = v
		}
	}
	suma := 0.0
	for i := range wynik {
		e := math.Exp(wynik[i].Logit/temperatura - maks)
		wynik[i].Prob = e
		suma += e
	}
	for i := range wynik {
		wynik[i].Prob /= suma
	}
	return wynik, nil
}

func sortujIRenormalizuj(we []Kandydat) []Kandydat {
	wynik := slices.Clone(we)
	slices.SortFunc(wynik, func(a, b Kandydat) int {
		return cmp.Compare(b.Prob, a.Prob)
	})
	suma := 0.0
	for _, k := range wynik {
		suma += k.Prob
	}
	if suma > 0 {
		for i := range wynik {
			wynik[i].Prob /= suma
		}
	}
	return wynik
}

// FiltrTopK zostawia k najbardziej prawdopodobnych tokenów i renormalizuje rozkład.
func FiltrTopK(we []Kandydat, k int) []Kandydat {
	posortowane := sortujIRenormalizuj(we)
	if k <= 0 || k >= len(posortowane) {
		return posortowane
	}
	return sortujIRenormalizuj(posortowane[:k])
}

// FiltrTopP (nucleus sampling) zostawia najmniejszy zbiór tokenów o łącznej szansie >= p.
func FiltrTopP(we []Kandydat, p float64) []Kandydat {
	posortowane := sortujIRenormalizuj(we)
	if p >= 1.0 || len(posortowane) == 0 {
		return posortowane
	}
	if p <= 0 {
		return sortujIRenormalizuj(posortowane[:1])
	}
	var wybrane []Kandydat
	suma := 0.0
	for _, k := range posortowane {
		wybrane = append(wybrane, k)
		suma += k.Prob
		if suma >= p {
			break
		}
	}
	return sortujIRenormalizuj(wybrane)
}

// FiltrMinP odrzuca tokeny o szansie mniejszej niż minP * p_max.
func FiltrMinP(we []Kandydat, minP float64) []Kandydat {
	posortowane := sortujIRenormalizuj(we)
	if minP <= 0 || len(posortowane) == 0 {
		return posortowane
	}
	prog := minP * posortowane[0].Prob
	var wybrane []Kandydat
	for _, k := range posortowane {
		if k.Prob >= prog {
			wybrane = append(wybrane, k)
		}
	}
	if len(wybrane) == 0 {
		wybrane = posortowane[:1]
	}
	return sortujIRenormalizuj(wybrane)
}

func wypiszRozklad(etykieta string, lista []Kandydat) {
	fmt.Printf("%-34s", etykieta+":")
	for _, k := range lista {
		fmt.Printf("  %-11s %5.1f%%", k.Token, k.Prob*100)
	}
	fmt.Println()
}

func uruchomDemo() error {
	// Przykładowe logity po fragmencie: "W fakturze brakuje numeru "
	bazowe := []Kandydat{
		{Token: "NIP", Logit: 4.2},
		{Token: "konta", Logit: 3.5},
		{Token: "zamówienia", Logit: 2.1},
		{Token: "telefonu", Logit: 0.8},
		{Token: "smoka", Logit: -1.5},
	}

	fmt.Println("Symulacja samplingu na 5 kandydatach (surowe logity: NIP=4.2, konta=3.5, zamówienia=2.1, telefonu=0.8, smoka=-1.5)")
	for _, t := range []float64{0.0, 0.2, 1.0, 1.5} {
		r, err := Softmax(bazowe, t)
		if err != nil {
			return err
		}
		wypiszRozklad(fmt.Sprintf("Softmax T=%.1f", t), r)
	}

	fmt.Println()
	r1, err := Softmax(bazowe, 1.0)
	if err != nil {
		return err
	}
	wypiszRozklad("T=1.0 -> top_k=3", FiltrTopK(r1, 3))
	wypiszRozklad("T=1.0 -> top_p=0.90", FiltrTopP(r1, 0.90))
	wypiszRozklad("T=1.0 -> min_p=0.05", FiltrMinP(r1, 0.05))

	fmt.Println()
	poKarze, err := ZastosujRepeatPenalty(bazowe, map[string]bool{"NIP": true}, 1.3)
	if err != nil {
		return err
	}
	rKara, err := Softmax(poKarze, 1.0)
	if err != nil {
		return err
	}
	wypiszRozklad("repeat_penalty=1.3 na 'NIP' (T=1)", rKara)
	return nil
}

type preset struct {
	Nazwa         string
	Temperature   float64
	TopK          int
	TopP          float64
	MinP          float64
	RepeatPenalty float64
	Proby         int
	StalySeed     bool
	SeedBazowy    int
}

type zadanieChat struct {
	Model              string         `json:"model"`
	Messages           []wiadomosc    `json:"messages"`
	Temperature        float64        `json:"temperature"`
	TopK               int            `json:"top_k"`
	TopP               float64        `json:"top_p"`
	MinP               float64        `json:"min_p"`
	RepeatPenalty      float64        `json:"repeat_penalty"`
	Seed               int            `json:"seed"`
	MaxTokens          int            `json:"max_tokens"`
	Logprobs           bool           `json:"logprobs,omitempty"`
	TopLogprobs        int            `json:"top_logprobs,omitempty"`
	ChatTemplateKwargs map[string]any `json:"chat_template_kwargs,omitempty"`
}

type wiadomosc struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type wpisLogprob struct {
	Token   string  `json:"token"`
	Logprob float64 `json:"logprob"`
}

type odpowiedzChat struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		Logprobs struct {
			Content []struct {
				Token       string        `json:"token"`
				Logprob     float64       `json:"logprob"`
				TopLogprobs []wpisLogprob `json:"top_logprobs"`
			} `json:"content"`
		} `json:"logprobs"`
	} `json:"choices"`
}

func wyslijZapytanie(ctx context.Context, klient *http.Client, url string, z zadanieChat) (odpowiedzChat, error) {
	cialo, err := json.Marshal(z)
	if err != nil {
		return odpowiedzChat{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(url, "/")+"/v1/chat/completions", bytes.NewReader(cialo))
	if err != nil {
		return odpowiedzChat{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := klient.Do(req)
	if err != nil {
		return odpowiedzChat{}, fmt.Errorf("połączenie z %s nie powiodło się: %w", url, err)
	}
	defer resp.Body.Close()

	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return odpowiedzChat{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return odpowiedzChat{}, fmt.Errorf("serwer zwrócił status %d: %s", resp.StatusCode, strings.TrimSpace(string(dane)))
	}
	var odp odpowiedzChat
	if err := json.Unmarshal(dane, &odp); err != nil {
		return odpowiedzChat{}, fmt.Errorf("błąd dekodowania odpowiedzi: %w", err)
	}
	if len(odp.Choices) == 0 {
		return odpowiedzChat{}, fmt.Errorf("pusta lista choices")
	}
	return odp, nil
}

func wczytajKonfiguracje() (string, string, string, error) {
	profil := strings.ToLower(strings.TrimSpace(os.Getenv("SLM_PROFILE")))
	if profil == "" {
		profil = "neo"
	}
	domyslne := map[string]string{
		"neo": "Qwen/Qwen3-4B-GGUF:Q4_K_M",
		"pro": "Qwen/Qwen3-14B-GGUF:Q4_K_M",
	}
	modelDom, ok := domyslne[profil]
	if !ok {
		return "", "", "", fmt.Errorf("nieznany SLM_PROFILE=%q (dozwolone: neo, pro)", profil)
	}
	url := strings.TrimSpace(os.Getenv("SLM_URL"))
	if url == "" {
		url = "http://127.0.0.1:8080"
	}
	model := strings.TrimSpace(os.Getenv("SLM_MODEL"))
	if model == "" {
		model = modelDom
	}
	return profil, url, model, nil
}

func uruchomSerwer(ctx context.Context) error {
	profil, url, model, err := wczytajKonfiguracje()
	if err != nil {
		return err
	}
	klient := &http.Client{Timeout: 60 * time.Second}
	prompt := "Napisz dokładnie dwa zdania opisu małej kawiarni ukrytej w starej kamienicy."

	presety := []preset{
		{Nazwa: "deterministyczny (T=0)", Temperature: 0.0, TopK: 1, TopP: 1.0, MinP: 0.0, RepeatPenalty: 1.0, Proby: 3, StalySeed: true, SeedBazowy: 42},
		{Nazwa: "zrownowazony (T=0.6, min_p=0.05)", Temperature: 0.6, TopK: 20, TopP: 0.95, MinP: 0.05, RepeatPenalty: 1.05, Proby: 3, StalySeed: false, SeedBazowy: 100},
		{Nazwa: "kreatywny (T=1.2, min_p=0.08)", Temperature: 1.2, TopK: 0, TopP: 1.0, MinP: 0.08, RepeatPenalty: 1.05, Proby: 3, StalySeed: false, SeedBazowy: 100},
		{Nazwa: "bez filtrow (T=2.0, min_p=0)", Temperature: 2.0, TopK: 0, TopP: 1.0, MinP: 0.0, RepeatPenalty: 1.0, Proby: 1, StalySeed: true, SeedBazowy: 7},
	}

	fmt.Printf("Profil: %s | Model: %s | Serwer: %s\n", profil, model, url)
	fmt.Printf("Prompt: %q\n", prompt)

	for _, pr := range presety {
		fmt.Printf("\n=== Preset: %s ===\n", pr.Nazwa)
		for i := 1; i <= pr.Proby; i++ {
			seed := pr.SeedBazowy
			if !pr.StalySeed {
				seed = pr.SeedBazowy + i
			}
			topLP := 0
			if i == 1 {
				topLP = 4
			}
			odp, err := wyslijZapytanie(ctx, klient, url, zadanieChat{
				Model:              model,
				Messages:           []wiadomosc{{Role: "user", Content: prompt}},
				Temperature:        pr.Temperature,
				TopK:               pr.TopK,
				TopP:               pr.TopP,
				MinP:               pr.MinP,
				RepeatPenalty:      pr.RepeatPenalty,
				Seed:               seed,
				MaxTokens:          80,
				Logprobs:           i == 1,
				TopLogprobs:        topLP,
				ChatTemplateKwargs: map[string]any{"enable_thinking": false},
			})
			if err != nil {
				return err
			}
			tekst := strings.ReplaceAll(strings.TrimSpace(odp.Choices[0].Message.Content), "\n", " ")
			fmt.Printf("  [próba %d, seed=%d] %s\n", i, seed, tekst)
			if i == 1 && len(odp.Choices[0].Logprobs.Content) > 0 {
				pierwszy := odp.Choices[0].Logprobs.Content[0]
				var czesci []string
				for _, tp := range pierwszy.TopLogprobs {
					czesci = append(czesci, fmt.Sprintf("%q=%.1f%%", tp.Token, math.Exp(tp.Logprob)*100))
				}
				fmt.Printf("    top-4 dla 1. tokenu: %s\n", strings.Join(czesci, ", "))
			}
		}
	}
	return nil
}

func uruchomTestJSONKara(ctx context.Context) error {
	profil, url, model, err := wczytajKonfiguracje()
	if err != nil {
		return err
	}
	klient := &http.Client{Timeout: 60 * time.Second}
	prompt := `Wygeneruj WYŁĄCZNIE poprawną tablicę JSON z 6 obiektami o identycznym schemacie: [{"id":1,"status":"ok","retry":false}, ...] dla id od 1 do 6. Bez żadnego tekstu przed ani po JSON.`

	fmt.Printf("Test wpływu repeat_penalty na JSON (profil: %s, model: %s)\n", profil, model)
	for _, kara := range []float64{1.0, 1.8} {
		odp, err := wyslijZapytanie(ctx, klient, url, zadanieChat{
			Model:              model,
			Messages:           []wiadomosc{{Role: "user", Content: prompt}},
			Temperature:        0.0,
			TopK:               1,
			TopP:               1.0,
			MinP:               0.0,
			RepeatPenalty:      kara,
			Seed:               42,
			MaxTokens:          180,
			ChatTemplateKwargs: map[string]any{"enable_thinking": false},
		})
		if err != nil {
			return err
		}
		surowy := strings.TrimSpace(odp.Choices[0].Message.Content)
		poprawny := json.Valid([]byte(surowy))
		fmt.Printf("\nrepeat_penalty=%.1f | poprawny JSON: %v\n%s\n", kara, poprawny, surowy)
	}
	return nil
}

func main() {
	tryb := flag.String("tryb", "demo", "tryb działania: demo | serwer | json-kara")
	flag.Parse()

	ctx := context.Background()
	var err error
	switch *tryb {
	case "demo":
		err = uruchomDemo()
	case "serwer":
		err = uruchomSerwer(ctx)
	case "json-kara":
		err = uruchomTestJSONKara(ctx)
	default:
		err = fmt.Errorf("nieznany tryb %q (dozwolone: demo, serwer, json-kara)", *tryb)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "błąd: %v\n", err)
		os.Exit(1)
	}
}
```

</details>

<details><summary>Pełny plik testów: <code>03-sampling/main_test.go</code> (116 linii)</summary>

```go
// plik: 03-sampling/main_test.go
package main

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
)

func przykladLogity() []Kandydat {
	return []Kandydat{
		{Token: "NIP", Logit: 4.2},
		{Token: "konta", Logit: 3.5},
		{Token: "zamówienia", Logit: 2.1},
		{Token: "telefonu", Logit: 0.8},
		{Token: "smoka", Logit: -1.5},
	}
}

func TestSoftmax(t *testing.T) {
	greedy, err := Softmax(przykladLogity(), 0)
	if err != nil {
		t.Fatalf("Softmax T=0 zwrócił błąd: %v", err)
	}
	if greedy[0].Prob != 1.0 || greedy[1].Prob != 0.0 {
		t.Errorf("dla T=0 oczekiwano 1.0 na NIP, otrzymano %+v", greedy)
	}

	r1, err := Softmax(przykladLogity(), 1.0)
	if err != nil {
		t.Fatalf("Softmax T=1.0 zwrócił błąd: %v", err)
	}
	suma := 0.0
	for _, k := range r1 {
		suma += k.Prob
	}
	if math.Abs(suma-1.0) > 1e-9 {
		t.Errorf("suma prawdopodobieństw = %f, oczekiwano 1.0", suma)
	}

	rZimna, err := Softmax(przykladLogity(), 0.2)
	if err != nil {
		t.Fatalf("Softmax T=0.2 zwrócił błąd: %v", err)
	}
	rGoraca, err := Softmax(przykladLogity(), 1.5)
	if err != nil {
		t.Fatalf("Softmax T=1.5 zwrócił błąd: %v", err)
	}
	if !(rZimna[0].Prob > r1[0].Prob && r1[0].Prob > rGoraca[0].Prob) {
		t.Errorf("niższa temperatura powinna wyostrzać lidera: T=0.2(%.3f) > T=1.0(%.3f) > T=1.5(%.3f)",
			rZimna[0].Prob, r1[0].Prob, rGoraca[0].Prob)
	}

	if _, err := Softmax(przykladLogity(), -0.5); err == nil {
		t.Errorf("oczekiwano błędu dla ujemnej temperatury")
	}
}

func TestFiltrySamplingu(t *testing.T) {
	r, err := Softmax(przykladLogity(), 1.0)
	if err != nil {
		t.Fatalf("błąd Softmax: %v", err)
	}

	topK := FiltrTopK(r, 2)
	if len(topK) != 2 || topK[0].Token != "NIP" || topK[1].Token != "konta" {
		t.Errorf("FiltrTopK(2) zwrócił nieoczekiwaną listę: %+v", topK)
	}

	// Przy T=1.0: NIP ~60.1%, konta ~29.9%, razem ~90.0% -> top_p=0.85 zostawia 2 tokeny.
	topP := FiltrTopP(r, 0.85)
	if len(topP) != 2 {
		t.Errorf("FiltrTopP(0.85) zostawił %d tokenów, oczekiwano 2 (%+v)", len(topP), topP)
	}

	// min_p=0.10 przy p_max ~0.601 daje próg ~0.0601 -> zostają NIP (~0.601), konta (~0.299), zamówienia (~0.074).
	minP := FiltrMinP(r, 0.10)
	if len(minP) != 3 {
		t.Errorf("FiltrMinP(0.10) zostawił %d tokenów, oczekiwano 3 (%+v)", len(minP), minP)
	}
}

func TestRepeatPenalty(t *testing.T) {
	po, err := ZastosujRepeatPenalty(przykladLogity(), map[string]bool{"NIP": true, "smoka": true}, 1.5)
	if err != nil {
		t.Fatalf("nieoczekiwany błąd: %v", err)
	}
	// Dodatni logit maleje przez dzielenie (4.2 / 1.5 = 2.8), ujemny przez mnożenie (-1.5 * 1.5 = -2.25).
	if math.Abs(po[0].Logit-2.8) > 1e-9 {
		t.Errorf("NIP logit = %.4f, oczekiwano 2.8", po[0].Logit)
	}
	if math.Abs(po[4].Logit-(-2.25)) > 1e-9 {
		t.Errorf("smoka logit = %.4f, oczekiwano -2.25", po[4].Logit)
	}
}

func TestWyslijZapytanie(t *testing.T) {
	serwer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(`{"choices":[{"message":{"content":"Test."},"logprobs":{"content":[{"token":"Test","logprob":-0.1,"top_logprobs":[{"token":"Test","logprob":-0.1}]}]}}]}`))
		if err != nil {
			t.Errorf("błąd zapisu odpowiedzi testowej: %v", err)
		}
	}))
	defer serwer.Close()

	odp, err := wyslijZapytanie(context.Background(), serwer.Client(), serwer.URL, zadanieChat{Model: "test"})
	if err != nil {
		t.Fatalf("wyslijZapytanie zwróciło błąd: %v", err)
	}
	if odp.Choices[0].Message.Content != "Test." || len(odp.Choices[0].Logprobs.Content) != 1 {
		t.Errorf("nieoczekiwana odpowiedź: %+v", odp)
	}
}
```

</details>

### Uruchomienie i prawdziwe wyniki

Najpierw uruchom testy i symulację matematyczną z katalogu `code/03-sampling/` (wewnątrz `nix-shell`):

```console
cd code/03-sampling
go test -v ./...
go run . -tryb demo
```

```text
# Przykładowe wyjście (go run . -tryb demo)
Symulacja samplingu na 5 kandydatach (surowe logity: NIP=4.2, konta=3.5, zamówienia=2.1, telefonu=0.8, smoka=-1.5)
Softmax T=0.0:                      NIP         100.0%  konta         0.0%  zamówienia    0.0%  telefonu      0.0%  smoka         0.0%
Softmax T=0.2:                      NIP          97.1%  konta         2.9%  zamówienia    0.0%  telefonu      0.0%  smoka         0.0%
Softmax T=1.0:                      NIP          60.4%  konta        30.0%  zamówienia    7.4%  telefonu      2.0%  smoka         0.2%
Softmax T=1.5:                      NIP          50.0%  konta        31.4%  zamówienia   12.3%  telefonu      5.2%  smoka         1.1%

T=1.0 -> top_k=3:                   NIP          61.8%  konta        30.7%  zamówienia    7.6%
T=1.0 -> top_p=0.90:                NIP          66.8%  konta        33.2%
T=1.0 -> min_p=0.05:                NIP          61.8%  konta        30.7%  zamówienia    7.6%

repeat_penalty=1.3 na 'NIP' (T=1):  NIP          36.6%  konta        48.0%  zamówienia   11.8%  telefonu      3.2%  smoka         0.3%
```

Teraz w pierwszym terminalu uruchom `llama-server` z modelem `Qwen3-4B-Q4_K_M` (już w cache z lekcji 1; 2 381 MiB na dysku, ok. 2,8 GiB RAM przy `-np 1`):

```console
llama-server -hf Qwen/Qwen3-4B-GGUF:Q4_K_M --host 127.0.0.1 --port 8080 --ctx-size 2048 -np 1
```

A w drugim terminalu (katalog `code/03-sampling/`) uruchom oba eksperymenty:

```console
SLM_PROFILE=neo go run . -tryb serwer
SLM_PROFILE=neo go run . -tryb json-kara
```

```text
# Fragment wyjścia (Qwen/Qwen3-4B-GGUF:Q4_K_M, llama-cpp 1.1.1, Apple M4 Pro)
=== Preset: deterministyczny (T=0) ===
  [próba 1, seed=42] Własna kawiarnia ukryta w cienkiej ścianie starej kamienicy wydaje się tylko na pierwszy rzut oka – po prostu przestronna przestrzeń z wysokim stropem...
    top-4 dla 1. tokenu: "W"=90.4%, "Ma"=4.5%, "U"=3.7%, "Z"=0.7%
  [próba 2, seed=42] Własna kawiarnia ukryta w cienkiej ścianie starej kamienicy wydaje się tylko na pierwszy rzut oka – po prostu przestronna przestrzeń z wysokim stropem...
  [próba 3, seed=42] Własna kawiarnia ukryta w cienkiej ścianie starej kamienicy wydaje się tylko na pierwszy rzut oka – po prostu przestronna przestrzeń z wysokim stropem...

=== Preset: zrownowazony (T=0.6, min_p=0.05) ===
  [próba 1, seed=101] W ukrytej w starej kamienicy kawiarni panuje ciepły, przytulny atmosfera...
  [próba 2, seed=102] W środku ulicy, wśród drzwi z drewna i wyblakłe tabliczki...
  [próba 3, seed=103] Wąskie uliczki starzejšego miasta prowadzą do ukrytej kawiarni...

=== Preset: bez filtrow (T=2.0, min_p=0) ===
  [próba 1, seed=7] W urllib섯 CancellationTokenScope simpliciter a Nissan喹 Sorry, it seems there was an error in the previous response. Let me try again...
```

Spójrz na trzy rzeczy w tym wyjściu. Po pierwsze, przy `T=0` wszystkie trzy próby dały identyczny ciąg znaków, a odczyt `top-4` dla pierwszego tokenu pokazał, jak mocno model preferował literę `"W"` (`90,4%`) nad `"Ma"` (`4,5%`) i `"U"` (`3,7%`). Po drugie, przy `T=2,0` bez filtra `min_p` model niemal natychmiast zsunął się w śmieciowy ogon: po literze `"W"` wylosował kolejno `urllib`, koreańską sylabę `섯`, nazwę z C# `CancellationTokenScope`, łacińskie `simpliciter` i chiński znak `喹`. Po trzecie, warto uczciwie odnotować ograniczenie samego modelu: wielojęzyczny `Qwen3-4B` w polskiej prozie literackiej popełnia zgrzyty fleksyjne (*przytulny atmosfera*, *wyblakłe tabliczki*) nawet przy `T=0` — dobry sampling nie zastąpi modelu lepiej wytrenowanego na języku polskim.

Jeszcze dobitniejszy jest wynik testu `json-kara`, wykonany na obu modelach (`Qwen3-4B` oraz `Qwen3-14B`):

```text
# Przykładowe wyjście (Qwen/Qwen3-4B-GGUF:Q4_K_M, llama-cpp 1.1.1)
repeat_penalty=1.0 | poprawny JSON: true
[{"id":1,"status":"ok","retry":false},{"id":2,"status":"ok","retry":false},{"id":3,"status":"ok","retry":false},{"id":4,"status":"ok","retry":false},{"id":5,"status":"ok","retry":false},{"id":6,"status":"ok","retry":false}]

repeat_penalty=1.8 | poprawny JSON: false
[{"id”:1,” status”:" ok "," retry ": false }, {"id’:2,“ statuS ”: " oK ", “ reTry ’ : true}, { „ id ‟ ： 3 , « stAtUs »：「 Ok », 「 rEty ».false },{„iD″∶4,"status":"ok","retry":true},{\"ID\":5,\"STATUS\":\"OK\",\"RETRY\$: false},{"id”:6,” status “: " ok ",“ retry ” : true}]
```

Dokładnie tak samo zawiódł czternastomiliardowy `Qwen3-14B` (`repeat_penalty=1.0` → `poprawny JSON: true`; `repeat_penalty=1.8` → `poprawny JSON: false`, z zamianą cudzysłowów na apostrofy, znaków ASCII na pełnoszerokościowe `ｓｔａtｕＳ` i zmianą `"ok"` na `"error"`!). Gdy zabraniasz modelowi powtarzać cudzysłowy i klucze JSON, model posłusznie szuka innych znaków z Unicode, żeby ominąć karę.

## 5. Jak dobierać parametry i dlaczego `T=0` nie daje 100% determinizmu

W praktyce nie musisz zgadywać sześciu pokręteł dla każdego projektu. Wystarczą cztery sprawdzone punkty startowe:

| Zastosowanie | `temperature` | `min_p` | `top_p` / `top_k` | `repeat_penalty` | Powód |
|---|---:|---:|---|---:|---|
| **Ekstrakcja JSON, klasyfikacja, Tool Use** | `0,0` | `0,0` | wyłączone (`top_p=1`) | `1,0` (wyłączona) | Maksymalna powtarzalność i brak niszczenia składni powtarzalnych kluczy |
| **Generowanie kodu (Go / Dart / SQL)** | `0,0`–`0,2` | `0,05` | `top_p=0,95` | `1,0`–`1,05` | Drobna swoboda przy wielokrotnych próbach, bez ucieczki od słów kluczowych |
| **Czat techniczny, streszczanie, RAG** | `0,5`–`0,7` | `0,05` | `top_p=0,95`, `top_k=20–40` | `1,05`–`1,1` | Naturalny styl przy utrzymaniu wierności dostarczonym faktom |
| **Burza mózgów, copywriting, tekst kreatywny** | `0,9`–`1,2` | `0,08`–`0,10` | `top_p=1,0`, `top_k=0` | `1,05`–`1,15` | `min_p` odcina śmieciowy ogon nawet przy wyższej temperaturze |

> **W produkcji:** nawet gdy ustawisz `temperature=0` i stały `seed=42`, nie zakładaj w testach automatycznych, że dwa uruchomienia na różnych kartach GPU, przy innej wielkości wsadu (*batching*) albo po aktualizacji silnika zwrócą co do znaku identyczne zdanie. Mnożenie macierzy w `float16` nie jest łączne — zmiana kolejności sumowania potrafi przesunąć logit na szóstym miejscu po przecinku, co przy niemal równym remisie dwóch tokenów zmienia wybór pierwszego słowa i całą resztę zdania. Dlatego testy produkcyjne zawsze weryfikują **własności wyjścia** (poprawny JSON zgodny ze schematem, dozwolony zbiór kategorii, zakres liczb), a nie porównanie dosłownego napisu.

## Ćwiczenia

1. **Ratowanie `T=2.0` filtrem `min_p`.** Przy działającym `llama-server` (`Qwen3-4B-Q4_K_M`) wyślij dokładnie ten sam prompt z `seed=7` i `temperature=2.0`, ale zmień `min_p` z `0.0` na `0.10`:
   ```console
   curl -s http://127.0.0.1:8080/v1/chat/completions -H "Content-Type: application/json" \
     -d '{"model":"qwen3-4b","messages":[{"role":"user","content":"Napisz dokładnie dwa zdania opisu małej kawiarni ukrytej w starej kamienicy."}],"temperature":2.0,"top_k":0,"top_p":1.0,"min_p":0.10,"repeat_penalty":1.0,"seed":7,"max_tokens":80,"chat_template_kwargs":{"enable_thinking":false}}' | jq -r ".choices[0].message.content"
   ```
   Porównaj odpowiedź z presetem `bez filtrow (T=2.0, min_p=0)` z programu Go. Dlaczego sama zmiana jednego parametru z `0.0` na `0.10` usunęła obce alfabety i losowe identyfikatory?
2. **Próg zmiany lidera przy `repeat_penalty`.** W przykładzie z sekcji 1 surowe logity wynoszą `"NIP": 4,2` oraz `"konta": 3,5`. Policz na kartce, od jakiej minimalnej wartości `repeat_penalty` (nałożonej na samo słowo `"NIP"`) nowym liderem zostanie `"konta"`, a potem potwierdź swój wynik, dodając krótki przypadek w `code/03-sampling/main_test.go` i uruchamiając `go test -v ./...`.
3. **Dobór presetów (decyzja inżynierska).** Masz trzy usługi w jednym produkcie: (a) ekstraktor pozycji z faktur PDF do JSON, (b) asystent odpowiadający na pytania pracowników z bazy procedur (RAG), (c) generator pięciu różnych propozycji tytułów odcinka na YouTube. Zaproponuj konkretne wartości `temperature`, `min_p` i `repeat_penalty` dla każdej usługi i uzasadnij, co by się zepsuło po zamianie ustawień między (a) i (c).

<details><summary>Rozwiązania referencyjne</summary>

1. **Oczekiwany wynik (zweryfikowany na `Qwen3-4B-Q4_K_M`, `llama-cpp 1.1.1`):** przy `min_p=0.0` dostajemy bełkot wielojęzyczny (`W urllib섯 CancellationTokenScope...`), natomiast po zmianie na `min_p=0.10` (przy tym samym `T=2.0` i `seed=7`) odpowiedź wraca do spójnego polskiego tekstu o kawiarni w starej kamienicy (`Włosek kawiarni ukryty w podziemiach starej kamienicy...`).
   **Dlaczego:** w punkcie startowym lider (`"W"`) ma ~89% szansy, więc `min_p=0.10` odrzuca każdy token poniżej ~8,9% — cały 150-tysięczny ogon obcych słów i identyfikatorów wypada jeszcze przed losowaniem.
2. **Wyliczenie:** `"konta"` wyprzedzi `"NIP"`, gdy obniżony logit `"NIP"` spadnie poniżej `3,5`:
   $$\frac{4{,}2}{c} < 3{,}5 \implies c > \frac{4{,}2}{3{,}5} = \mathbf{1{,}20}$$
   Dla `c = 1,20` oba logity są równe (`3,5`), a dla `c = 1,21` `"NIP"` spada do `3,471` i liderem zostaje `"konta"`. Przykładowa asercja w `TestRepeatPenalty`:
   ```go nocheck
   poProgu, err := ZastosujRepeatPenalty(przykladLogity(), map[string]bool{"NIP": true}, 1.21)
   if err != nil || poProgu[0].Logit >= poProgu[1].Logit {
   	t.Errorf("dla kary 1.21 'konta' powinno wyprzedzić 'NIP'")
   }
   ```
3. **Rekomendacja:**
   - **(a) Ekstraktor faktur:** `temperature=0.0`, `min_p=0.0`, `repeat_penalty=1.0` — chcemy maksymalnej powtarzalności i zera zakłóceń w powtarzających się kluczach JSON.
   - **(b) RAG z procedur:** `temperature=0.3–0.5`, `min_p=0.05`, `repeat_penalty=1.05` — niska temperatura trzyma model przy faktach z kontekstu, a lekka swoboda poprawia naturalność zdań.
   - **(c) 5 propozycji tytułów:** `temperature=0.9–1.1`, `min_p=0.08`, `repeat_penalty=1.1` — wyższa temperatura daje różnorodne warianty, a `min_p` pilnuje poprawności językowej.
   - **Zamiana (a) ↔ (c):** ustawienia z (c) w ekstraktorze faktur wywołają błędy składni JSON i losowe podmiany cyfr/pól, a ustawienia z (a) w generatorze tytułów dadzą pięć niemal identycznych, monotonnych propozycji.

</details>

## Ściągawka

| Parametr | Co robi | Typowy zakres | Na co uważać |
|---|---|---|---|
| `temperature` | Dzieli logity przed `softmax` (`0` = greedy, wyżej = płaski rozkład) | `0,0` (JSON/kod) · `0,6` (czat) · `1,0–1,2` (kreatywnie) | Powyżej `1,2` bez `min_p` szybko prowadzi do bełkotu |
| `top_k` | Zostawia sztywno $k$ najlepszych tokenów | `20`–`40` (lub `0` = wyłączony) | Sztywny próg nie dostosowuje się do pewności modelu |
| `top_p` | Zostawia prefiks o łącznej szansie $\ge p$ | `0,90`–`0,95` | Przy bardzo wysokiej temperaturze wciąż przepuszcza długi ogon |
| `min_p` | Odrzuca tokeny o szansie poniżej `min_p` × $p_{\max}$ | `0,05`–`0,10` | Najskuteczniejszy filtr adaptacyjny w `llama.cpp` |
| `repeat_penalty` | Obniża logity powtórzonych tokenów (`>0`: dzieli, `<0`: mnoży) | `1,0` (JSON/kod) · `1,05–1,15` (proza) | Wartości `>= 1,3` psują JSON, kod i powtarzalną składnię |
| `seed` | Ziarno generatora liczb losowych | dowolna liczba całkowita | Pomaga w powtarzalności, ale GPU `float16` nie daje 100% gwarancji między środowiskami |

## Podsumowanie

1. Ostatnia warstwa modelu zwraca **logity** dla całego słownika; funkcja `softmax` z parametrem `temperature` zamienia je na prawdopodobieństwa (`T=0` wybiera deterministycznie maksimum, niższe `T` wyostrza lidera, wyższe `T` spłaszcza rozkład).
2. Filtry `top_k`, `top_p` i `min_p` ucinają długi ogon słabych tokenów przed losowaniem. Adaptacyjny `min_p` (próg względny względem lidera) chroni spójność języka nawet przy `T=2,0`.
3. `repeat_penalty` obniża logity powtórzonych tokenów (dzieląc dodatnie i mnożąc ujemne), ale ustawiony zbyt wysoko niszczy powtarzalną składnię JSON i kodu — co potwierdziliśmy na `Qwen3-4B` i `Qwen3-14B`.
4. Do ekstrakcji JSON i kodu używaj `temperature=0` oraz `repeat_penalty=1.0`, a do tekstów redakcyjnych łącz umiarkowaną temperaturę (`0,6`–`1,1`) z `min_p=0,05–0,08`.
5. Testy automatyczne modeli językowych zawsze sprawdzają **własności odpowiedzi** (poprawny schemat, zakresy, kategorie), nie identyczność tekstu znak po znaku.

<!-- nawigacja -->

---

**Poprzednia lekcja:** [2. Architektura Transformera w pigułce praktyka](02-transformer-tokeny-kv-cache.md) · **Następny moduł:** [Moduł 2: Sprzęt, formaty modeli i kwantyzacja](../02-sprzet-i-kwantyzacja/README.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
