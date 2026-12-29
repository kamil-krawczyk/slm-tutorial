---
id: "01"
title: "Rodziny modeli open-weight, licencje Commercial-Safe i karty Hugging Face"
difficulty: "beginner"
section: "03-ekosystem-i-optymalizacja"
prerequisites:
  - "02-sprzet-i-kwantyzacja/03-formaty-i-srodowiska-sprzetowe.md"
---

# 1. Rodziny modeli open-weight, licencje Commercial-Safe i karty Hugging Face

## Informacje o module

- **Poziom trudności:** beginner
- **Wymagania wstępne:** [Moduł 2, Lekcja 3: Formaty i środowiska sprzętowe](../02-sprzet-i-kwantyzacja/03-formaty-i-srodowiska-sprzetowe.md), dostęp do internetu do odpytania publicznego API Hugging Face.
- **Profile sprzętowe:** oba (NEO 8 GB / PRO 48 GB).
- **Cele nauki:**
  1. Dobrać rodzinę modeli open-weight na licencji permisywnej (**Apache 2.0 / MIT**) do projektu komercyjnego i rozumieć, dlaczego w serii pomijamy licencje niestandardowe (Llama, Gemma).
  2. Rozróżniać modele bazowe (*base*), instrukcyjne (*instruct*) i rozumujące (*thinking/reasoning*) oraz unikać ucięcia odpowiedzi przez zbyt mały `max_tokens`.
  3. Czytać krytycznie karty modeli na Hugging Face (licencja, dense vs MoE, kontekst, rozmiary GGUF) i rozpoznawać typowe pułapki benchmarków.
  4. Zautomatyzować audyt licencji i plików GGUF przez API Hugging Face w Go.

---

## Problem: tysiące repozytoriów, błyszczące wykresy i ukryte haczyki

Kiedy otworzysz Hugging Face i wpiszesz w wyszukiwarkę hasło `4B` albo `8B`, zobaczysz tysiące repozytoriów. Prawie każde z nich otwiera się efektownym wykresem słupkowym, na którym nowy model wygrywa z konkurencją o 2–4 punkty procentowe na MMLU, GSM8K albo HumanEval. Z perspektywy inżyniera budującego aplikację — szczególnie komercyjną — taki wykres to za mało, a często wręcz źródło kosztownego błędu.

W praktyce wybór złego modelu kosztuje na trzy sposoby. Po pierwsze, **ryzyko prawne**: wiele popularnych modeli określanych w mediach jako „open source” wcale nie jest na licencji open source, lecz na własnych umowach z limitami przychodu, ograniczeniami odsprzedaży albo wymogiem dziedziczenia nazwy produktu. Po drugie, **zły typ wariantu**: pobranie wariantu *base* zamiast *instruct* daje model, który zamiast odpowiedzieć na pytanie, zaczyna dopisywać ciąg dalszy tekstu jak autouzupełnianie; z kolei zostawienie domyślnego trybu rozumowania (*thinking*) z niskim `max_tokens` potrafi spalić cały budżet tokenów na wewnętrzne przemyślenia i uciąć odpowiedź zanim pojawi się właściwy wynik. Po trzecie, **złudzenie benchmarków**: model z wysokim wynikiem w angielskim teście wielokrotnego wyboru bywa zaskakująco słaby w polskiej fleksji, polskim formatowaniu faktur albo trzymaniu się sztywnego schematu JSON.

Zanim więc napiszemy choćby jedną linijkę integracji z serwerem inferencji, uporządkujmy krajobraz rodzin open-weight, zasady wyboru licencji **Commercial-Safe** oraz sposób czytania kart modeli jak inżynier, a nie odbiorca slajdów marketingowych.

## 1. Przegląd rodzin modeli Commercial-Safe (Apache 2.0 / MIT)

W całej serii trzymamy się żelaznej reguły **Commercial-Safe**: w projektach i kodzie używamy wyłącznie modeli oraz narzędzi na licencjach permisywnych (**Apache 2.0**, **MIT**, **BSD** lub **CC0**). Taka licencja pozwala bez opłat, bez proszenia producenta o zgodę i bez limitów liczby użytkowników wbudować wagi modelu w produkt B2B, aplikację desktopową lub serwer on-premise u klienta.

Na rynku open-weight masz dziś siedem dojrzałych, zweryfikowanych przez API Hugging Face rodzin modeli o pełnych licencjach permisywnych, pokrywających oba nasze profile sprzętowe (`neo` 8 GB oraz `pro` 48 GB):

| Rodzina | Przykładowe repozytoria (zweryfikowane na HF) | Licencja | Typowe rozmiary | Profil | Najmocniejsze strony w praktyce |
|---|---|---|---|---|---|
| **Qwen3 / Qwen3.5** | `Qwen/Qwen3-4B-GGUF`, `Qwen/Qwen3-14B-GGUF`, `Qwen/Qwen3-32B-GGUF`, `Qwen/Qwen3.5-4B`, `Qwen/Qwen3.5-9B` | **Apache 2.0** | 0,6B, 1,7B, 4B, 8B, 14B, 32B (+ MoE) | NEO i PRO | Bardzo silny kod, JSON, wielojęzyczność (w tym dobry polski) oraz przełączalny tryb myślenia (`enable_thinking`). Główna rodzina referencyjna tej serii. |
| **Bielik v3** (SpeakLeash) | `speakleash/Bielik-1.5B-v3.0-Instruct-GGUF`, `speakleash/Bielik-4.5B-v3.0-Instruct-GGUF`, `speakleash/Bielik-11B-v3.2-Instruct-GGUF` | **Apache 2.0** | 1,5B, 4,5B, 11B | NEO i PRO | Specjalizowany model polski: naturalna polszczyzna, wysoka wydajność tokenizacji (w Module 1 zużył ok. 23% mniej tokenów na polskim zdaniu niż `Qwen3-4B`), świetny do dokumentów urzędowych i firmowych po polsku. |
| **Phi-4** (Microsoft) | `microsoft/Phi-4-mini-instruct`, `microsoft/phi-4` | **MIT** | 3,8B (mini), 14B | NEO i PRO | Bardzo wysoka gęstość rozumowania i logiki na miliard parametrów dzięki danym syntetycznym wysokiej jakości; świetny w zadaniach analitycznych po angielsku. |
| **SmolLM3** (Hugging Face) | `HuggingFaceTB/SmolLM3-3B` | **Apache 2.0** | 3B | NEO | Lekki model 3B projektowany pod krawędź (*edge*) z przełączalnym trybem rozumowania i długim kontekstem; w pełni otwarty przepis treningowy. |
| **Ministral 3** (Mistral AI) | `mistralai/Ministral-3-3B-Instruct-2512`, `mistralai/Ministral-3-8B-Instruct-2512` | **Apache 2.0** | 3B, 8B | NEO i PRO | Zaprojektowany pod edge i lokalne wdrożenia z dobrą obsługą języków europejskich i wywoływania narzędzi (*tool calling*). *(Uwaga: wcześniejsze wersje Ministral 8B miały licencję Mistral Research — zawsze sprawdzaj konkretną rewizję!)* |
| **IBM Granite 4** | `ibm-granite/granite-4.0-micro`, `ibm-granite/granite-4.2-3b`, `ibm-granite/granite-4.2-8b`, `ibm-granite/granite-4.0-h-tiny` | **Apache 2.0** | ~3B, 7B–8B, 30B (w tym warianty hybrydowe Mamba-2 / Transformer) | NEO i PRO | Rodzina projektowana ściśle pod korporacyjne compliance (audytowane zbiory treningowe, RAG, wywoływanie funkcji, małe zużycie KV Cache w wariantach hybrydowych `-h-`). |
| **OLMo 2** (AllenAI) | `allenai/OLMo-2-1124-7B-Instruct` | **Apache 2.0** | 7B, 13B, 32B | PRO | W pełni otwarty (*open-data + open-weights + open-code*) projekt badawczy; punkt odniesienia, gdy klient wymaga pełnej przejrzystości pochodzenia danych treningowych. |

Zwróć uwagę na bardzo praktyczny wniosek z tej tabeli: jeszcze dwa lata temu licencja permisywna oznaczała kompromis jakościowy. Dziś tak nie jest — od mikro-modeli `0.6B–1.5B` aż po ciężkie lokalne `32B` masz pełny wybór modeli na **Apache 2.0** i **MIT**.

### Dlaczego w projektach komercyjnych pomijamy modele jak Llama czy Gemma?

W celach orientacji rynkowej warto wiedzieć, dlaczego w kodzie tej serii celowo nie używamy dwóch bardzo znanych rodzin: **Meta Llama** (`Llama 3.2`, `Llama 3.3`, `Llama 4`) oraz **Google Gemma** (`Gemma 2`, `Gemma 3`). Nie chodzi o ich jakość techniczną, lecz o konstrukcję ich licencji:

- **Llama Community License** (np. `llama3.2` w `meta-llama/Llama-3.2-3B-Instruct`) jest **niestandardową licencją własnościową** z warunkami, których nie ma w Apache 2.0 ani MIT: m.in. progiem 700 mln aktywnych użytkowników miesięcznie wymagającym osobnej zgody, obowiązkiem oznaczania produktów frazą „Built with Llama” oraz zakazem używania wyników modelu do trenowania i destylacji innych rodzin modeli (co bezpośrednio zablokowałoby legalną destylację z Modułu 8).
- **Gemma Terms of Use** również nie jest licencją OSI open source: zawiera własną politykę dopuszczalnego użycia (*Prohibited Use Policy*) oraz zapisy pozwalające wydawcy aktualizować warunki dla kolejnych wydań, a dodatkowo część klientów korporacyjnych (szczególnie w sektorze prawnym, finansowym i medycznym) w ramach audytu zgodności (*legal review*) z góry odrzuca niestandardowe licencje AI.

Jeśli budujesz produkt dla klientów, użycie modelu **Apache 2.0** lub **MIT** oszczędza tygodnie konsultacji prawnych i daje pełną swobodę: możesz kwantyzować wagi, robić fine-tuning LoRA, destylować mniejszy model (Moduł 8) i dystrybuować produkt offline bez dodatkowych umów. Pełną analizę prawną, RODO oraz AI Act rozwiniemy w Module 12.

## 2. Modele bazowe (*base*), instrukcyjne (*instruct*) i rozumujące (*thinking*)

Jedna nazwa rodziny — na przykład `Qwen3-4B` albo `Bielik-11B` — kryje zazwyczaj kilka odmian wag o zupełnie innym zachowaniu. Wybór złej odmiany to jeden z najczęstszych błędów na starcie.

**Model bazowy (*base / pretrained*)** przeszedł wyłącznie fazę wstępnego treningu (*pre-training*): uczył się przewidywać kolejny token na bilionach słów z internetu, książek i kodu. Nie rozumie pojęcia rozmowy, ról `system`/`user`/`assistant` ani kiedy ma przestać pisać. Jeśli wyślesz mu pytanie `"Ile dni ma luty w roku przestępnym?"`, model bazowy może dopisać `"A ile ma marzec? Sprawdź poniżej w quizie!"` — bo widział takie ciągi na stronach z pytaniami. Modeli bazowych używa się głównie jako punktu wyjścia do specjalistycznego treningu lub klasycznego dopełniania kodu (*Fill-in-the-Middle*, FIM), a **nie** jako czatu czy ekstraktora JSON.

**Model instrukcyjny (*instruct / chat*)** przeszedł dodatkowo strojenie na parach polecenie → odpowiedź (*SFT — Supervised Fine-Tuning*) oraz wyrównanie preferencji (*alignment*, np. DPO/RLHF). Rozumie szablon rozmowy (*chat template*, np. znaczniki `<|im_start|>user ... <|im_end|>`), przestrzega instrukcji systemowych i kończy wypowiedź tokenem końca tury (*EOS / end-of-turn*). To domyślny typ modelu do codziennych zadań aplikacyjnych.

**Model rozumujący (*reasoning / thinking*)** — oraz nowoczesne **modele hybrydowe** takie jak **Qwen3 / Qwen3.5** czy **SmolLM3** — potrafią przed udzieleniem odpowiedzi użytkownikowi wygenerować wewnętrzny brudnopis w bloku `<think>...</think>` (w odpowiedzi API `llama-server` ląduje on zwykle w osobnym polu `reasoning_content`). Daje to wyraźny skok dokładności w zadaniach wieloetapowych (matematyka, analiza kodu, łamigłówki logiczne), ale ma bardzo konkretną cenę w czasie i tokenach.

Zobaczmy to na prawdziwym pomiarze wykonanym na naszym lokalnym `Qwen3-4B-Q4_K_M` (`llama-server`, pytanie o mutację wycinka *slice* w Go przez funkcję `append` — zadanie `K2` z Modułu 2):

- Przy **`enable_thinking: false`** (tryb czysto instrukcyjny) model odpowiedział w `462` tokenach i popełnił błąd logiczny (podał `22` zamiast `20`, myląc realokację tablicy bazowej przy `cap`).
- Przy **`enable_thinking: true`** z ustawionym limitem `max_tokens: 512` model wygenerował `1 436` znaków bardzo sensownej analizy wewnątrz pola `reasoning_content`... i **został ucięty przez limit `max_tokens: 512` zanim w ogóle przeszedł do pola `content` z finalną odpowiedzią**!

To cenna lekcja inżynierska, do której wrócimy szczegółowo w Module 4 (sekcja *Thinking Budget*):
1. Do prostych, powtarzalnych zadań (klasyfikacja, ekstrakcja JSON, anonimizacja PII) **wyłączaj tryb myślenia** (`chat_template_kwargs: {"enable_thinking": false}`), inaczej zapłacisz 5–10× wyższą latencją za zbędny monolog.
2. Gdy włączasz tryb myślenia dla trudnego zadania logicznego lub analizy kodu, **zawsze zarezerwuj odpowiednio duży `max_tokens`** (np. `1536–4096`) albo osobny budżet na fazę myślenia — w przeciwnym razie użytkownik dostanie pustą odpowiedź `content: ""`.

## 3. Jak czytać kartę modelu na Hugging Face i nie dać się nabrać na benchmarki

Zanim rozbierzemy kartę modelu na czynniki pierwsze, wyjaśnijmy wprost, **czym w ogóle jest Hugging Face Hub** (`huggingface.co`): to centralna platforma hostingowa dla otwartego AI — odpowiednik **GitHuba zaprojektowany pod gigantyczne pliki binarne** (wagi sieci neuronowych ważące po kilka–kilkadziesiąt gigabajtów, przechowywane w Git + LFS/Xet). Platforma składa się z trzech głównych działów: **Models** (repozytoria wag modeli), **Datasets** (zbiory danych treningowych i ewaluacyjnych) oraz **Spaces** (hostowane dema aplikacji).

Każde repozytorium modelu ma adres `<organizacja>/<nazwa-modelu>` (np. `Qwen/Qwen3-4B-GGUF`) i zawiera jak zwykłe repozytorium Git historię commitów (każdy plik da się przypiąć niezmiennym 40-znakowym hashem `SHA`!), plik `README.md` (czyli kartę modelu), plik `LICENSE`, konfigurację architektury (`config.json`), tokenizer (`tokenizer.json`) oraz właściwe pliki wag (`*.safetensors` lub `*.gguf`). W praktyce spotkasz na Hugging Face dwa rodzaje repozytoriów:
- **Repozytoria oficjalne (wydawcy modelu):** np. `Qwen/Qwen3-4B`, `speakleash/Bielik-4.5B-v3.0-Instruct`, `mistralai/...` — źródło prawdy o licencji i oryginalnych wagach w `BF16` (`safetensors`).
- **Repozytoria skonwertowane / skwantyzowane przez społeczność:** np. `mlx-community/Qwen3-4B-4bit` (gotowe wagi dla Apple MLX) albo `*-GGUF` (gotowe kwantyzacje dla `llama.cpp`). Zawsze sprawdzaj powiązane `base_model`, bo konwersja nie zmienia licencji oryginału! *(Uwaga dla sieci air-gapped: w zamkniętej serwerowni nie łączysz się z publicznym Hugging Face — pobierasz przypięty commit w strefie kwarantanny, weryfikujesz SHA-256 i format w Module 14, a w produkcji ustawiasz `HF_HUB_OFFLINE=1` i korzystasz wyłącznie z lokalnego mirrorowanego katalogu/rejestru).*

Karta modelu (*Model Card*, plik `README.md` w repozytorium na Hugging Face) oraz metadane API są dla inżyniera tym, czym nota katalogowa (*datasheet*) dla elektronika. Zamiast patrzeć najpierw na wykresy na samej górze strony, sprawdzaj kartę w stałej kolejności pięciu punktów:

1. **Licencja (pole `license` + plik `LICENSE` w zakładce *Files*).** Zdarza się, że tag na górze karty mówi `other`, a dopiero plik `LICENSE` ujawnia ograniczenia komercyjne. Jeśli repozytorium jest kwantyzacją przygotowaną przez społeczność (np. konwersja do GGUF), sprawdź również licencję **repozytorium bazowego** (`base_model`), bo kwantyzacja nie znosi ograniczeń licencyjnych oryginału.
2. **Architektura i liczba parametrów aktywnych vs całkowitych.** W opisie szukaj, czy model jest gęsty (*dense*, np. 4B aktywnych z 4B), czy jest mieszanką ekspertów (**MoE**, *Mixture of Experts*, np. `30B-A3B` — 30 miliardów parametrów w RAM, ale tylko 3 miliardy aktywne na token). Model MoE generuje tokeny z prędkością modelu 3B, lecz **w pamięci RAM zajmuje miejsce jak model 30B** (na profil `neo` 8 GB się więc nie zmieści!).
3. **Natywne okno kontekstowe i wymagany szablon czatu.** Sprawdź, czy deklarowane `128k` to okno natywne, czy dopiero po włączeniu skalowania RoPE (np. YaRN), które przy długich tekstach pogarsza precyzję wydobywania szczegółów. Zwróć uwagę na wymagane domyślne parametry samplingu: przykładowo autorzy Qwen3 wyraźnie rozdzielają zalecane parametry dla trybu `thinking` (`temperature=0.6`, `top_p=0.95`) oraz `non-thinking` (`temperature=0.7`, `top_p=0.8`).
4. **Kwantyzacje i rozmiary plików w zakładce *Files*.** Przy plikach GGUF sprawdzaj dokładny rozmiar pliku (w GiB) i to, czy w repozytorium jest wybrany poziom kwantyzacji (w Module 0 przekonaliśmy się na własnej skórze, że oficjalne `Qwen/Qwen3-1.7B-GGUF` ma `Q8_0`, ale nie ma pliku `Q4_K_M`).
5. **Krytyczne spojrzenie na tabelę benchmarków.** Publiczne rankingi cierpią na cztery dobrze udokumentowane skrzywienia:
   - **Zanieczyszczenie danych (*benchmark contamination*):** pytania z popularnych testów (MMLU, GSM8K, HumanEval) krążą w publicznym internecie i łatwo trafiają do zbioru treningowego. Wysoki wynik może oznaczać zapamiętanie testu, a nie zdolność generalizacji.
   - **Różnice w protokole oceny:** jeden autor podaje wynik *0-shot* (bez przykładów), inny *5-shot* z łańcuchem myśli (*CoT*) lub *pass@10* zamiast *pass@1*. Dwie liczby w tej samej kolumnie bywają nieporównywalne.
   - **Anglocentryczność:** model z wynikiem 80% na angielskim MMLU potrafi generować kalki językowe lub gubić polską odmianę, jeśli polski stanowił ułamek procenta jego korpusu treningowego.
   - **Brak metryk aplikacyjnych:** benchmarki akademickie prawie nigdy nie mierzą odporności na *Prompt Injection*, stabilności schematu JSON ani dokładności ekstrakcji z brudnego tekstu OCR. Jedynym wiarygodnym benchmarkiem dla twojego produktu jest **twój własny zestaw testowy (*golden dataset*)**, który zbudujesz w Module 11.

## 4. Automatyczny audyt licencji i plików GGUF w Go

Ręczne klikanie w piętnaście kart modeli przed wyborem kandydata jest wolne i podatne na przeoczenie (np. gdy jedno z repozytoriów w zespole okaże się na licencji `llama3.2` albo nie ma w ogóle jawnego pola `license`). Napiszmy małe, w pełni testowalne narzędzie CLI w Go, które odpytuje publiczne API Hugging Face (`/api/models/<repo>?blobs=true`), sprawdza licencję względem naszej białej listy **Commercial-Safe** i wypisuje liczbę oraz przykładowy rozmiar plików `.gguf`.

```go
// plik: 01-audyt-hf/main.go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// DozwoloneLicencje to zbiór permisywnych licencji Commercial-Safe używanych w serii.
var DozwoloneLicencje = map[string]bool{
	"apache-2.0":   true,
	"mit":          true,
	"bsd-3-clause": true,
	"bsd-2-clause": true,
	"cc0-1.0":      true,
}

// PlikRepo reprezentuje pojedynczy plik w repozytorium Hugging Face.
type PlikRepo struct {
	Nazwa      string `json:"rfilename"`
	RozmiarB   int64  `json:"size"`
}

// OdpowiedzHF mapuje pola zwracane przez https://huggingface.co/api/models/<repo>?blobs=true.
type OdpowiedzHF struct {
	ID       string   `json:"id"`
	SHA      string   `json:"sha"`
	Tags     []string `json:"tags"`
	CardData struct {
		License string `json:"license"`
	} `json:"cardData"`
	Siblings []PlikRepo `json:"siblings"`
}

// RaportAudytu podsumowuje status licencyjny i dostępne pliki GGUF repozytorium.
type RaportAudytu struct {
	Repo           string
	SHA            string
	Licencja       string
	CommercialSafe bool
	Powod          string
	PlikiGGUF      []PlikRepo
}

// OcenRepozytorium sprawdza licencję karty modelu (oraz tagi license:*) i wybiera pliki GGUF.
func OcenRepozytorium(o OdpowiedzHF) RaportAudytu {
	lic := strings.ToLower(strings.TrimSpace(o.CardData.License))
	if lic == "" {
		for _, tag := range o.Tags {
			if v, ok := strings.CutPrefix(strings.ToLower(tag), "license:"); ok {
				lic = v
				break
			}
		}
	}

	var gguf []PlikRepo
	for _, s := range o.Siblings {
		if strings.HasSuffix(strings.ToLower(s.Nazwa), ".gguf") {
			gguf = append(gguf, s)
		}
	}

	r := RaportAudytu{
		Repo:      o.ID,
		SHA:       o.SHA,
		Licencja:  lic,
		PlikiGGUF: gguf,
	}
	if lic == "" {
		r.Powod = "brak jawnej licencji w karcie modelu (wymagana ręczna weryfikacja pliku LICENSE)"
		return r
	}
	if DozwoloneLicencje[lic] {
		r.CommercialSafe = true
		r.Powod = "licencja permisywna (Commercial-Safe)"
		return r
	}
	r.Powod = fmt.Sprintf("licencja %q ma ograniczenia lub nie jest na liście permisywnych", lic)
	return r
}

// PobierzMetadaneHF pobiera JSON metadanych repozytorium z API Hugging Face.
func PobierzMetadaneHF(ctx context.Context, klient *http.Client, bazaURL, repo string) (OdpowiedzHF, error) {
	url := fmt.Sprintf("%s/api/models/%s?blobs=true", strings.TrimRight(bazaURL, "/"), repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return OdpowiedzHF{}, err
	}
	resp, err := klient.Do(req)
	if err != nil {
		return OdpowiedzHF{}, fmt.Errorf("zapytanie do %s nie powiodło się: %w", url, err)
	}
	defer resp.Body.Close()

	dane, err := io.ReadAll(resp.Body)
	if err != nil {
		return OdpowiedzHF{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return OdpowiedzHF{}, fmt.Errorf("API zwróciło status %d dla %s", resp.StatusCode, repo)
	}
	var odp OdpowiedzHF
	if err := json.Unmarshal(dane, &odp); err != nil {
		return OdpowiedzHF{}, fmt.Errorf("błąd dekodowania JSON dla %s: %w", repo, err)
	}
	return odp, nil
}

func main() {
	repozytoria := os.Args[1:]
	if len(repozytoria) == 0 {
		repozytoria = []string{
			"Qwen/Qwen3-4B-GGUF",
			"microsoft/Phi-4-mini-instruct",
			"HuggingFaceTB/SmolLM3-3B",
			"speakleash/Bielik-1.5B-v3.0-Instruct-GGUF",
			"meta-llama/Llama-3.2-3B-Instruct",
		}
	}

	klient := &http.Client{Timeout: 20 * time.Second}
	ctx := context.Background()

	fmt.Printf("%-44s %-16s %-16s %s\n", "Repozytorium", "Licencja", "Status", "Pliki GGUF / Uwaga")
	for _, repo := range repozytoria {
		odp, err := PobierzMetadaneHF(ctx, klient, "https://huggingface.co", repo)
		if err != nil {
			fmt.Printf("%-44s %-16s %-16s %v\n", repo, "?", "BŁĄD", err)
			continue
		}
		r := OcenRepozytorium(odp)
		status := "ODRZUCONY"
		if r.CommercialSafe {
			status = "COMMERCIAL-SAFE"
		}
		licWysw := r.Licencja
		if licWysw == "" {
			licWysw = "(brak)"
		}
		info := r.Powod
		if r.CommercialSafe && len(r.PlikiGGUF) > 0 {
			info = fmt.Sprintf("GGUF: %d plików (np. %s %.2f GiB)",
				len(r.PlikiGGUF), r.PlikiGGUF[0].Nazwa, float64(r.PlikiGGUF[0].RozmiarB)/(1024*1024*1024))
		}
		fmt.Printf("%-44s %-16s %-16s %s\n", r.Repo, licWysw, status, info)
	}
}
```

Zwróć uwagę na dwa detale projektowe w tym kodzie:
- `OcenRepozytorium` jest czystą funkcją bez efektów ubocznych — dzięki temu w [main_test.go](code/01-audyt-hf/main_test.go) sprawdzamy osobno licencję w tagach (`license:apache-2.0`), odrzucenie `llama3.2` oraz przypadek braku licencji, bez żadnego dostępu do sieci.
- `PobierzMetadaneHF` przyjmuje `bazaURL` i `*http.Client`, więc test jednostkowy używa lokalnego `httptest.NewServer` i nie zależy od dostępności internetu.
- Jeśli pole `cardData.license` jest puste (zdarza się w starszych repozytoriach), funkcja szuka zapasowego tagu `license:*`, a gdy i jego brakuje — **domyślnie odrzuca model** (*fail-closed*). W produkcji nigdy nie zakładaj, że brak licencji oznacza zgodę na użycie komercyjne!

Uruchom testy i samo narzędzie z katalogu `03-ekosystem-i-optymalizacja/code/01-audyt-hf/` (wewnątrz `nix-shell` z `03-ekosystem-i-optymalizacja/`):

```console
# katalog: 03-ekosystem-i-optymalizacja/code/01-audyt-hf
go test -v ./... && go run .
```

Rzeczywisty wynik uruchomienia na naszej maszynie (2026-12-28):

```text
=== RUN   TestOcenRepozytorium
--- PASS: TestOcenRepozytorium (0.00s)
=== RUN   TestPobierzMetadaneHF
--- PASS: TestPobierzMetadaneHF (0.00s)
PASS
ok  	audyt_hf	0.335s
Repozytorium                                 Licencja         Status           Pliki GGUF / Uwaga
Qwen/Qwen3-4B-GGUF                           apache-2.0       COMMERCIAL-SAFE  GGUF: 5 plików (np. Qwen3-4B-Q4_K_M.gguf 2.33 GiB)
microsoft/Phi-4-mini-instruct                mit              COMMERCIAL-SAFE  licencja permisywna (Commercial-Safe)
HuggingFaceTB/SmolLM3-3B                     apache-2.0       COMMERCIAL-SAFE  licencja permisywna (Commercial-Safe)
speakleash/Bielik-1.5B-v3.0-Instruct-GGUF    apache-2.0       COMMERCIAL-SAFE  GGUF: 2 plików (np. Bielik-1.5B-v3.0-Instruct-fp16.gguf 2.98 GiB)
meta-llama/Llama-3.2-3B-Instruct             llama3.2         ODRZUCONY        licencja "llama3.2" ma ograniczenia lub nie jest na liście permisywnych
```

Taki audyt trwa ułamek sekundy i świetnie nadaje się jako bramka w CI/CD albo skrypt wstępny przed dodaniem nowego modelu do firmowej listy zatwierdzonych wag.

> **W produkcji:** samo pole `cardData.license` w API Hugging Face pochodzi z nagłówka YAML karty modelu, który wpisuje autor repozytorium. Przed wdrożeniem produkcyjnym (zwłaszcza przy repozytoriach kwantyzowanych przez osoby trzecie) zawsze dodatkowo pobierz i zarchiwizuj plik `LICENSE` oraz zapisz dokładny commit `SHA` repozytorium — dokładnie tak, jak robimy to w naszych dziennikach weryfikacji.

## Ćwiczenia

1. **Audyt rodzin PRO i nowych wydań.** Z katalogu `03-ekosystem-i-optymalizacja/code/01-audyt-hf/` uruchom `go run .` podając jako argumenty 4 dodatkowe repozytoria: `mistralai/Ministral-3-8B-Instruct-2512`, `ibm-granite/granite-4.2-8b`, `allenai/OLMo-2-1124-7B-Instruct` oraz `speakleash/Bielik-11B-v3.2-Instruct-GGUF`. Które z nich mają gotowe pliki `.gguf`, a które zawierają wyłącznie wagi źródłowe (np. `safetensors`)?
2. **Sprawdzenie pułapki `base` vs `instruct` i budżetu `<think>`.** W `OcenRepozytorium` z `main.go` dodaj pole `WymagaKonwersji bool` (ustawiane na `true`, gdy `len(gguf) == 0`) i wypisz tę informację w tabeli. Napisz krótki test w `main_test.go`, który weryfikuje, że dla repozytorium bez `.gguf` pole `WymagaKonwersji` wynosi `true`.
3. **Analiza kandydata MoE pod oba profile.** Załóż, że znajdziesz na Hugging Face model `30B-A3B` na licencji Apache 2.0 (30 mld parametrów całkowitych, 3 mld aktywnych na token, kwantyzacja `Q4_K_M` ~18 GiB). Odpowiedz: *(a)* czy uruchomi się na profilu `neo` (8 GB), *(b)* czy uruchomi się na profilu `pro` (48 GB), *(c)* jakiej rzędu prędkości `tok/s` się spodziewasz w porównaniu do gęstego modelu 32B na tym samym sprzęcie?

<details><summary>Rozwiązania referencyjne</summary>

1. **Wynik audytu (zweryfikowany przez API HF):** wszystkie cztery repozytoria mają licencję `apache-2.0` (`COMMERCIAL-SAFE`). Gotowe pliki `.gguf` zawiera `speakleash/Bielik-11B-v3.2-Instruct-GGUF`; pozostałe trzy (`Ministral-3-8B-Instruct-2512`, `granite-4.2-8b`, `OLMo-2-1124-7B-Instruct`) dystrybuują oryginalne wagi w `safetensors` — do użycia w `llama.cpp` należy sięgnąć po ich wariant GGUF lub skonwertować je lokalnie.
2. **Rozszerzenie w Go:** dodaj pole `WymagaKonwersji: len(gguf) == 0` w strukturze `RaportAudytu`, a w `TestOcenRepozytorium` sprawdź `if !r2.WymagaKonwersji` (albo dla dodatkowego przypadku z `Siblings: nil` i licencją `mit`).
3. **Analiza `30B-A3B` MoE:**
   - *(a)* **Nie** na `neo` (8 GB) — mimo że na każdy token aktywowane jest tylko 3B parametrów, **wszystkie 30B wag (~18 GiB) muszą być dostępne w pamięci**, żeby router mógł w każdej warstwie wybrać właściwych ekspertów.
   - *(b)* **Tak** na `pro` (48 GB) — 18 GiB wag mieści się z dużym zapasem w budżecie ~36 GiB.
   - *(c)* Będzie **wielokrotnie szybszy** niż gęsty model 32B (`~12 tok/s` na M4 Pro), ponieważ w każdym kroku *decode* GPU odczytuje z pamięci tylko wagi aktywnych ekspertów (~3B, czyli ok. 1,8–2 GiB zamiast 18 GiB) — prędkość zbliży się więc do gęstego modelu 3B–4B!

</details>

## Ściągawka

| Potrzeba | Wybór Commercial-Safe | Uwaga praktyczna |
|---|---|---|
| Uniwersalny model startowy (kod + JSON + PL) | `Qwen3-4B` (NEO) / `Qwen3-14B` lub `32B` (PRO) | Wyłączaj `enable_thinking` przy prostym JSON i klasyfikacji |
| Naturalny język polski i oszczędna tokenizacja | `Bielik-1.5B` / `4.5B` (NEO) · `Bielik-11B` (PRO) | Licencja `apache-2.0`; oficjalne repozytoria `*-GGUF` |
| Lekki edge / długi kontekst / korporacyjne compliance | `SmolLM3-3B`, `Ministral-3-3B/8B`, `IBM Granite 4`, `Phi-4` | Zawsze weryfikuj rewizję i plik `LICENSE` |
| Bramka przed wdrożeniem w firmie | `01-audyt-hf` + zapis `SHA` i pliku `LICENSE` | Odrzucaj *fail-closed* brak licencji oraz licencje niestandardowe |

## Podsumowanie

1. Całe spektrum rozmiarów od `0.6B` do `32B+` ma dziś silne modele na licencjach permisywnych (**Apache 2.0 / MIT**): **Qwen3/3.5**, **Bielik v3**, **Phi-4**, **SmolLM3**, **Ministral 3**, **IBM Granite 4** i **OLMo 2**.
2. Modele z własnościowymi licencjami społecznościowymi (np. **Llama**, **Gemma**) pomijamy w projektach komercyjnych, żeby uniknąć barier prawnych, limitów skali i zakazu destylacji.
3. Do aplikacji wybieraj warianty **instruct**, a w modelach hybrydowych świadomie steruj trybem **thinking** (wyłączaj go do prostej ekstrakcji, a gdy go włączasz — pilnuj odpowiednio dużego `max_tokens`).
4. Czytaj karty Hugging Face od licencji, architektury (dense vs MoE) i rozmiarów plików — a publiczne benchmarki traktuj wyłącznie jako wstępny filtr przed własnym testem na swoich danych.

<!-- nawigacja -->

---

**Poprzednia lekcja:** [Moduł 2, Lekcja 3: Formaty i środowiska sprzętowe](../02-sprzet-i-kwantyzacja/03-formaty-i-srodowiska-sprzetowe.md) · **Następna lekcja:** [2. Silniki inferencji: `llama.cpp`, Ollama, MLX i vLLM](02-silniki-inferencji.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
