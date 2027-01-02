---
id: "01"
title: "Prawo, licencje modeli open-weight oraz RODO / AI Act / HIPAA w sprzedaży B2B"
difficulty: "intermediate"
section: "12-komercjalizacja-tco-licencje"
prerequisites:
  - "11-ewaluacja-i-architektura-hybrydowa/01-evals-sedzia-i-routing.md"
---

# 1. Prawo, licencje modeli open-weight oraz RODO / AI Act / HIPAA w sprzedaży B2B

## Informacje o module

- **Poziom trudności:** intermediate
- **Wymagania wstępne:** [Moduł 11: Jakość, Evals i Architektura Hybrydowa](../11-ewaluacja-i-architektura-hybrydowa/README.md).
- **Profile sprzętowe:** oba (NEO 8 GB / PRO 48 GB — decyzje prawne dotyczą każdego wdrożenia).
- **Cele nauki:**
  1. Bezbłędnie odróżnić pełne licencje permisywne (**Apache 2.0, MIT, BSD, CC0**) od warunkowych licencji korporacyjnych (**Llama Community License**, **Gemma Terms of Use**, **CC-BY-NC**, **CPML**) oraz wiedzieć, jak archiwizować dowód licencyjny przed audytem klienta.
  2. Zrozumieć praktyczne konsekwencje **RODO (GDPR)**, **AI Act (UE)** oraz **HIPAA** dla aplikacji z lokalnymi SLM.
  3. Zamienić „100% przetwarzanie lokalne bez transferu danych poza firmę” w twardy argument sprzedażowy, który skraca proces zakupowy w sektorze B2B z miesięcy do tygodni.

---

## Problem: świetny prototyp wpada w wielomiesięczną blokadę działu prawnego klienta

Wyobraź sobie, że zbudowałeś znakomitego asystenta do analizy dokumentów dla 60-osobowej kancelarii albo sieci klinik. Prezentacja u zarządu kończy się brawami — a tydzień później dostajesz z działu prawnego (*Legal & Compliance*) kwestionariusz na 40 pytań: *„Gdzie trafiają dane pacjentów? Z jakimi podprocesorami w USA zawarto umowę powierzenia DPA? Na jakiej dokładnie licencji są wagi modelu, głosy lektorskie i użyte biblioteki? Czy model nie narusza unijnego AI Act?”*.

Jeśli twój produkt wywołuje amerykańskie API chmurowe albo zawiera model na licencji niekomercyjnej (`CC-BY-NC`, `CPML`), sprzedaż staje w miejscu. Jeśli jednak od pierwszego dnia projektowałeś produkt według zasad naszej serii (**100% Commercial-Safe + lokalne wykonanie on-premise / on-device**), odpowiadasz na ten kwestionariusz w jeden dzień — i wygrywasz przetarg z konkurencją opartą o chmurę!

*(Zastrzeżenie: poniższy materiał ma charakter inżyniersko-edukacyjny i pomaga właściwie przygotować architekturę produktu; przed podpisaniem umowy z dużym klientem korporacyjnym zawsze skonsultuj końcową dokumentację z radcą prawnym.)*

## 1. Licencje modeli open-weight: permisywne kontra warunkowe

W świecie AI określenie „open weights” (dostępne wagi) **nie oznacza automatycznie** „możesz to legalnie sprzedać”. Zestawmy pięć głównych kategorii licencji, które spotkasz na Hugging Face:

| Kategoria licencji | Przykłady zweryfikowane w tej serii | Użycie komercyjne i modyfikacja | Destylacja do innej rodziny | Ukryte wymogi / ryzyka |
|---|---|---|---|---|
| **Apache 2.0** | `Qwen3 / Qwen3.5`, `Qwen3-VL`, `Qwen3-Embedding`, `Qwen3-TTS`, `Bielik v3`, `Bielik-Guard`, `SmolLM3`, `Ministral 3`, `IBM Granite 4`, `OLMo 2`, `bge-reranker-v2-m3`, `Kokoro-82M` | **Pełna swoboda** | **Tak** | Wymaga dołączenia kopii pliku `LICENSE` i ewentualnego `NOTICE` (daje przy tym **jawną licencję patentową**!). |
| **MIT / BSD-3 / CC0** | `Phi-4`, `llama.cpp`, `Ollama`, `MLX`, `whisper.cpp`, `bge-m3`, `Chatterbox Multilingual`, `Piper` | **Pełna swoboda** | **Tak** | Minimalny obowiązek: zachowanie noty o prawach autorskich i treści licencji w pakiecie dystrybucyjnym. |
| **CC-BY-4.0** | `nvidia/parakeet-tdt-0.6b-v3` | Dozwolone | Tak | **Obowiązkowe wyraźne uznanie autorstwa** (wskazanie twórcy, link do licencji i opis zmian) w dokumentacji / ekranie „O programie”. |
| **Własnościowe licencje społecznościowe** | **Llama Community License** (`Llama 3.2/3.3/4`), **Gemma Terms of Use** (`Gemma 2/3`) | **Warunkowe** | **NIE (Llama zabrania trenowania innych modeli na swoich wynikach!)** | Limit skali (np. 700 mln MAU w Llama), obowiązek brandingu „Built with Llama”, własne *Prohibited Use Policy* — działy prawne B2B często odrzucają je z automatu. |
| **Niekomercyjne / badawcze** | `CC-BY-NC-*`, Coqui `CPML` (XTTS-v2), `Mistral Research` | **ZAKAZANE** | Zakazane | **Absolutny zakaz** w produktach płatnych, SaaS, usługach JDG i monetyzacji (np. YouTube). |

### Lista kontrolna higieny licencyjnej (*Bill of Materials — AI BOM*)

Zanim wypuścisz wersję `1.0` produktu, stwórz w repozytorium katalog `LICENSES/` i zapisz w nim dla **każdego** modelu (LLM, VLM, embedding, reranker, STT, TTS):
1. Dokładną nazwę repozytorium i **40-znakowy hash commitu `SHA`** z Hugging Face (zapisany m.in. przez nasz audytor `01-audyt-hf` z Modułu 3).
2. Zarchiwizowany plik `LICENSE` oraz `NOTICE` pobrany z tej konkretnej rewizji (oraz z repozytorium bazowego, jeśli używasz kwantyzacji GGUF przygotowanej przez społeczność!).
3. Krótki opis pochodzenia danych treningowych, jeśli korzystałeś z własnego fine-tuningu LoRA (np. „syntetyczne dane zdestylowane z `Qwen3-14B` na Apache 2.0 + wewnętrzne anonimizowane szablony”).

## 2. RODO, AI Act i HIPAA — dlaczego lokalność sprzedaje w B2B?

Dla klientów z Unii Europejskiej i branż regulowanych (finanse, prawo, medycyna, sektor publiczny, przemysł zbrojeniowy) architektura lokalna radykalnie upraszcza trzy najważniejsze reżimy regulacyjne:

### RODO (GDPR — UE)
- **Brak transferu poza EOG (Rozdział V RODO):** gdy cała inferencja (`llama-server`, `whisper.cpp`, baza SQLite) działa na serwerze w szafie klienta albo na laptopie pracownika, **dane osobowe nigdy nie przekraczają granic firmy ani granic Unii Europejskiej**.
- **Brak nowego podprocesora AI:** nie potrzebujesz wielostronicowych umów powierzenia (DPA) z zagranicznym dostawcą chmurowego API ani audytu, czy dostawca nie wykorzystuje promptów do trenowania kolejnych modeli.
- **Minimalizacja danych i *Privacy-by-Design* (Art. 25 RODO):** nasze narzędzia z Modułów 4 i 11 (**lokalny Privacy Proxy** maskujący PESEL/NIP/IBAN oraz **Privacy-first Observability** logujące wyłącznie skróty SHA-256 i czasy w milisekundach) wprost realizują wymogi techniczne Art. 25 RODO!

### AI Act (Rozporządzenie UE w sprawie sztucznej inteligencji)
AI Act nie reguluje „lokalności” samej w sobie, lecz **poziom ryzyka zastosowania** (*risk-based approach*):
1. **Praktyki zakazane** (np. scoring społeczny, nielegalna biometria w czasie rzeczywistym) — zakazane niezależnie od tego, czy model działa w chmurze, czy lokalnie.
2. **Systemy wysokiego ryzyka** (np. automatyczna selekcja kandydatów w HR, scoring kredytowy, diagnostyka medyczna) — wymagają m.in. nadzoru człowieka (*human-in-the-loop*, dokładnie jak nasz stan `ESKALACJA_DO_CZLOWIEKA` w Module 5!), dokumentacji technicznej i systematycznej oceny jakości (**nasz zestaw Evals z Modułu 11!**).
3. **Obowiązki przejrzystości (Art. 50 AI Act):** jeśli generujesz treści syntetyczne (np. głos lektora TTS w Module 13 albo wideo edukacyjne w Module 14) albo użytkownik rozmawia z botem, **należy jasno poinformować odbiorcę**, że treść została wygenerowana lub wspomagana przez AI.
4. **Dobra wiadomość dla open-source:** modele ogólnego przeznaczenia udostępniane na wolnych licencjach open-source (Apache 2.0 / MIT) korzystają w AI Act ze znacznie lżejszych obowiązków dla dostawców modeli (poza ryzykiem systemowym dla gigantów) — natomiast ty jako **twórca aplikacji (*deployer/provider* produktu końcowego)** odpowiadasz za dokumentację i bezpieczeństwo swojego konkretnego przypadku użycia.

### HIPAA (sektor medyczny USA) i tajemnica zawodowa (PL)
W ochronie zdrowia (HIPAA w USA, dokumentacja medyczna w Polsce) i kancelariach prawnych (tajemnica adwokacka/radcowska) wdrożenie **on-premise / air-gapped** (fizycznie odłączone od internetu po instalacji) eliminuje konieczność podpisywania umów BAA (*Business Associate Agreement*) z chmurowym dostawcą LLM — co dla małych i średnich dostawców oprogramowania bywa jedynym realnym sposobem wejścia na ten rynek!

## 3. Jak przekuć lokalność w argument sprzedażowy B2B?

Nie sprzedawaj klientowi „kwantyzacji Q4_K_M ani GGUF” — sprzedawaj mu **redukcję ryzyka i przewidywalność kosztów**:
- Zamiast mówić: *„Używamy Qwen3-14B w llama.cpp”*, mów: **„System działa w 100% w waszej sieci lokalnej; nawet po odłączeniu kabla od internetu analizuje faktury i umowy, więc żaden PESEL ani umowa klienta nie opuszcza biura”**.
- Zamiast obiecywać: *„Model jest bardzo mądry”*, pokaż klientowi **raport z waszego *Golden Dataset* (Moduł 11)** i **bramkę anty-halucynacyjną „Nie wiem” (Moduł 6)** — to język, który rozumie każdy dyrektor IT, CISO i IOD.

## Ćwiczenia

1. **Przygotowanie pliku `AI_BOM.md` dla własnego projektu.** Wypisz w tabeli 4 konkretne komponenty z dotychczasowych modułów (np. `Qwen3-4B-Q4_K_M`, `Qwen3-Embedding-0.6B`, `bge-reranker-v2-m3`, `whisper.cpp`) wraz z ich zweryfikowanymi licencjami, numerami SHA z naszych dzienników weryfikacji oraz jednym zdaniem obowiązku licencyjnego.
2. **Audyt ryzyk prawnych scenariusza HR.** Klient prosi cię o lokalnego asystenta do automatycznego odrzucania CV kandydatów na podstawie oceny SLM. Czy przeniesienie modelu z chmury na lokalny Mac Studio zwalnia ten system z wymogów **systemu wysokiego ryzyka** w unijnym AI Act? Uzasadnij.
3. **Która licencja blokuje destylację?** Zespół proponuje użyć dużego modelu `Llama-3.3-70B` jako „nauczyciela” do wygenerowania danych treningowych dla małego `Qwen3-4B`. Wskaż dokładny problem prawny i podaj bezpieczną alternatywę Commercial-Safe.

<details><summary>Rozwiązania referencyjne</summary>

1. **Wzór `AI_BOM.md`:** wszystkie cztery składniki mają licencje permisywne (`Apache 2.0` dla Qwen3-4B, Qwen3-Embedding-0.6B i bge-reranker-v2-m3; `MIT` dla `whisper.cpp` + `ggml-large-v3-turbo-q5_0.bin`). Obowiązek: dołączyć pliki `LICENSE` / `NOTICE` w katalogu instalacyjnym i zachować zapisane hashe `SHA`.
2. **AI Act a rekrutacja:** **Nie!** Lokalność rozwiązuje problem transferu danych (RODO), ale **nie zmienia klasyfikacji ryzyka w AI Act** — systemy rekrutacyjne / selekcjonujące CV należą do kategorii wysokiego ryzyka (Załącznik III AI Act) niezależnie od tego, czy działają w chmurze, czy lokalnie. Wymagają m.in. nadzoru człowieka (asystent *wspiera* rekrutera, nie odrzuca automatycznie), oceny jakości i logów audytowych.
3. **Zakaz destylacji z Llama:** Llama Community License wyraźnie zabrania wykorzystywania wyjść modeli Llama do ulepszania innych modeli językowych (poza samą rodziną Llama). Bezpieczna alternatywa Commercial-Safe: użycie **`Qwen3-32B`** lub **`Qwen3-14B`** (oba **Apache 2.0**) jako nauczyciela dla **`Qwen3-4B`** lub **`Bielik-1.5B/4.5B`** (również **Apache 2.0**).

</details>

## Ściągawka

| Pytanie działu prawnego klienta | Odpowiedź w architekturze SLM |
|---|---|
| Czy dane opuszczają firmę / UE? | **Nie** — 100% przetwarzania lokalnego (on-premise / on-device) |
| Czy licencja pozwala na sprzedaż i fine-tuning? | **Tak** — wyłącznie **Apache 2.0 / MIT / BSD / CC0** + `AI_BOM` |
| Jak przeciwdziałacie halucynacjom i błędom? | JSON Schema + deterministyczny walidator w aplikacji + bramka rerankera + *human-in-the-loop* |
| Co trafia do logów diagnostycznych? | Tylko metryki liczbowe i skrót SHA-256 (zero surowych PII) |

## Podsumowanie

1. Licencje **Apache 2.0** i **MIT** dają pełną swobodę komercyjną, w tym prawo do modyfikacji, kwantyzacji, destylacji i dystrybucji offline — w przeciwieństwie do licencji warunkowych (Llama, Gemma) czy niekomercyjnych (`CC-BY-NC`, `CPML`).
2. 100% lokalne przetwarzanie eliminuje transfer danych poza EOG (RODO) i konieczność podpisywania DPA/BAA z chmurowymi dostawcami LLM, ale **nie znosi** obowiązków przejrzystości ani wymogów dla systemów wysokiego ryzyka z unijnego **AI Act**.
3. W **Lekcji 2** policzymy twarde pieniądze: zbudujemy w Go kalkulator **TCO / ROI**, sprawdzimy, kiedy sprzęt lokalny zwraca się w 6–10 tygodni, oraz omówimy dystrybucję offline, *Moat* i najbardziej dochodowe nisze komercyjne.

<!-- nawigacja -->

---

**Poprzednia lekcja:** [Moduł 11, Lekcja 1: Ewaluacja, LLM-as-a-Judge i Routing](../11-ewaluacja-i-architektura-hybrydowa/01-evals-sedzia-i-routing.md) · **Następna lekcja:** [2. Ekonomia jednostkowa (TCO/ROI w Go), dystrybucja offline, *Moat* i nisze komercyjne](02-ekonomia-tco-roi-dystrybucja-moat.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
