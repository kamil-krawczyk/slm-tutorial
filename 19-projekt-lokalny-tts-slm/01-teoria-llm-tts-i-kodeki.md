---
id: 13-01-teoria-llm-tts-i-kodeki
title: "Jak mały LLM generuje mowę: teoria LLM-TTS, kodeki audio i licencje"
difficulty: zaawansowany
section: "Moduł 19: Projekt praktyczny — Lokalny TTS oparty na SLM i Aplikacja Lektorska"
prerequisites:
  - "Moduł 1 (Tokenizacja i architektura Transformera)"
  - "Moduł 7 (Multimodalność Audio — STT i przegląd TTS)"
  - "Moduł 12 (Audyt licencji Commercial-Safe)"
---

## Informacje o module

- **Poziom:** Zaawansowany
- **Cel:** Zrozumieć architekturę nowoczesnych syntezatorów **LLM-TTS** (jak mały model językowy generuje dyskretne tokeny audio zamiast tekstu), poznać rolę **kodeków neuronowych** (`Qwen3-TTS 12Hz Tokenizer`, `SNAC`, `WavTokenizer`) oraz dobrać w 100% komercyjnie bezpieczny (Apache 2.0 / MIT) silnik TTS dopasowany do profili **NEO (8 GB)** i **PRO (48 GB)**.
- **Wymagany profil sprzętowy:**
  - **NEO (8 GB):** `Qwen3-TTS-12Hz-0.6B` (8-bit / 4-bit w MLX), `Kokoro-82M` (Apache 2.0) lub `Piper` (klasyczny VITS).
  - **PRO (48 GB):** `Qwen3-TTS-12Hz-1.7B` (`CustomVoice`, `VoiceDesign`, `Base` 8-bit/bf16), `Chatterbox Multilingual` (MIT — natywny język polski) oraz dotrenowywanie adapterów LoRA (Lekcja 5).
- **Czas realizacji:** ~30–40 minut.

## Od „robota” VITS do lektora z emocjami: dlaczego klasyczny TTS nie wystarcza

Jeśli uruchamiałeś klasyczne syntezatory mowy offline (takie jak **Piper** oparty na architekturze **VITS** albo starsze silniki fonemowe), znasz ich największą zaletę i największą wadę. Zaleta jest bezdyskusyjna: są błyskawiczne (potrafią wygenerować 10 sekund mowy w 0,1 sekundy na samym CPU, ważąc zaledwie 30–60 MiB). Wada również staje się oczywista po trzech minutach słuchania audiobooka albo filmu edukacyjnego: **brak głębokiego rozumienia kontekstu i emocji**.

Klasyczny pipeline TTS działa sztywno, krok po kroku:

```
Tekst ──► G2P (fonemy: espeak-ng) ──► Model akustyczny (VITS / spektrogram) ──► Wokoder (HiFi-GAN) ──► Fala PCM/WAV
```

Ponieważ taki model widzi wyłącznie sekwencję fonemów (często bez szerszego kontekstu semantycznego), czyta zdanie *„Naprawdę?! To niesamowite!”* niemal tą samą melodią co ostrzeżenie z regulaminu. Nie potrafisz powiedzieć klasycznemu VITS-owi: *„przeczytaj to ciepłym głosem lektora dokumentalnego, lekko zwolnij przy puencie”*, ani sklonować nowego głosu z 4-sekundowej próbki bez wielogodzinnego treningu.

**LLM-based TTS** (syntezatory oparte na małym modelu językowym, takie jak **Qwen3-TTS** czy **Chatterbox**) rozwiązują ten problem w sposób uderzająco elegancki: **zamiast budować osobną sieć akustyczną od zera, uczą mały Transformer (0,5B–1,7B) mówić tokenami dźwięku dokładnie tak samo, jak w Modułach 1–4 generował tokeny tekstu!**

## Jak dźwięk zamienia się w tokeny: kodeki neuronowe (`12Hz`, `SNAC`, `WavTokenizer`)

Żeby zwykły Transformer autoregresywny mógł przewidywać dźwięk słowo po słowie (a właściwie ramka po ramce), ciągłą falę akustyczną (np. `24 000` próbek PCM na każdą sekundę audio) trzeba skompresować do krótkiej sekwencji **dyskretnych liczb całkowitych (tokenów audio)** — i umieć ją z powrotem bezstratnie dla ludzkiego ucha odtworzyć. Tym właśnie zajmują się **kodeki neuronowe (Neural Audio Codecs)** z kwantyzacją wektorową (**RVQ — *Residual Vector Quantization***):

```
[Trening / Klonowanie]  Fala PCM (24 kHz) ──► Enkoder kodeka ──► Tokeny dyskretne (np. 12 ramek/s)
                                                                          │
                                                                 SLM (Transformer 0.6B / 1.7B)
                                                                 generuje kolejne tokeny audio
                                                                          │
[Synteza na żywo]       Tokeny dyskretne  ──► Dekoder kodeka ──► Fala PCM (24 kHz, 16-bit WAV)
```

Dlaczego częstotliwość tokenów kodeka (**frame rate**, mierzona w hercach — ile ramek przypada na sekundę mowy) jest krytyczna dla szybkości na laptopie NEO 8 GB? Sprawdźmy prostą matematykę:

- Starsze kodeki (jak EnCodec przy 75 Hz i 8 księgach kodowych) generowały `75 × 8 = 600` tokenów na **jedną sekundę mowy**. Dla 20-sekundowego akapitu to `12 000` tokenów — mały model na 8 GB RAM dławiłby się na samym KV Cache!
- **Qwen3-TTS 12Hz Tokenizer** pracuje z częstotliwością zaledwie **12–12,5 Hz** (ok. 12 ramek czasowych na sekundę mowy, z wielowarstwową reprezentacją semantyczno-akustyczną). Jedna sekunda mowy to tylko ~12 kroków głównego modelu językowego, co pozwala dekodować dźwięk **strumieniowo (pakiet po pakiecie)** jeszcze zanim model skończy zdanie!
- **SNAC (*Multi-Scale Neural Audio Codec*)** stosuje hierarchiczne tokeny o różnej rozdzielczości czasowej (grube tokeny prozodii co ~12 Hz + drobniejsze detale barwy głosu), osiągając bitrate poniżej 1 kbps (popularny m.in. w otwartych projektach LLM-TTS jak Orpheus).
- **WavTokenizer** idzie jeszcze dalej w stronę prostoty — kompresuje mowę do **jednej pojedynczej księgi kodowej** (*single-codebook*, 40 lub 75 tokenów/s), dzięki czemu standardowy dekoder Transformera może ją generować bez żadnej dodatkowej „głowy” wielokanałowej.

### Dlaczego w LLM-TTS mamy te same parametry samplingu co w czacie?

Ponieważ sercem **Qwen3-TTS** jest autoregresywny SLM, podczas generowania głosu działają **dokładnie te same mechanizmy samplingu z Modułu 1**: `temperature`, `top_k`, `top_p` i `repetition_penalty`!
- Zbyt niska temperatura (`0.0`) bywa zbyt monotonna lub wpada w pętle powtórzeń pauzy.
- Zbyt wysoka temperatura (`> 1.2`) wprowadza artefakty, zacinanie się lub nagłą zmianę barwy głosu w połowie zdania.
- Dobre wartości domyślne (`temperature ≈ 0.7–0.9`, `top_p ≈ 0.9–1.0`, `repetition_penalty ≈ 1.05–1.2`) dają naturalną, żywą intonację przy stabilnej barwie głosu.

## Macierz modeli Commercial-Safe dla NEO (8 GB) i PRO (48 GB)

Zgodnie z kontraktem prawnym z Modułu 12, w tym projekcie budujemy wyłącznie na modelach i silnikach **w 100% wolnych komercyjnie (Apache 2.0 / MIT)** — bez ograniczeń przychodowych, bez pułapu użytkowników i bez zakazu użycia komercyjnego. Poniższą tabelę zweryfikowaliśmy bezpośrednio w API Hugging Face oraz PyPI (2026-12-28):

| Model / Narzędzie | Architektura | Licencja (zweryfikowana) | Profil | Język polski | Zastosowanie w Module 13 |
|---|---|---|---|---|---|
| **`Qwen/Qwen3-TTS-12Hz-0.6B-*`** (`mlx-community/*-8bit`, SHA `049ef77f`, `50f45ef0`) | LLM-TTS + kodek 12Hz | **Apache 2.0** (`gated=False`) | **NEO (8 GB)** i PRO | Wymaga fine-tuningu LoRA (10 jęz. z pudełka: EN, ZH, JA, KO, DE, FR, RU, PT, ES, IT) | Lekki, główny silnik SLM-TTS (`CustomVoice` + `Base` zero-shot cloning) |
| **`Qwen/Qwen3-TTS-12Hz-1.7B-*`** (`mlx-community/*-8bit`, SHA `41d3337e`, `f90d6177`) | LLM-TTS + kodek 12Hz | **Apache 2.0** (`gated=False`) | **PRO (48 GB)** | Wymaga fine-tuningu LoRA | Najwyższa ekspresja, `VoiceDesign` (projektowanie głosu z opisu), nauczyciel |
| **`ResembleAI/chatterbox`** (Multilingual, SHA `5bb1f6ee`) | LLM-TTS (0.5B) + flow matching | **MIT** (`gated=False`) | **NEO / PRO** | **Natywny polski z pudełka!** (23 języki, w tym `pl`) | Gotowy polski głos + klonowanie bez treningu (Lekcja 5 i Moduł 20) |
| **`hexgrad/Kokoro-82M`** (SHA `f3ff3571`) | Lekki StyleTTS2 (82M) | **Apache 2.0** (`gated=False`) | **NEO (8 GB)** | Brak natywnego PL (świetny EN/FR/ES/IT/JA/ZH) | Ultraszybki punkt odniesienia / fallback dla anglojęzycznych nagrań |
| **`rhasspy/piper-voices`** (SHA `21413ff6`) | Klasyczny VITS (ONNX) | Wagi **MIT** *(uwaga na runtime poniżej!)* | **NEO (8 GB)** / CPU | **Natywny polski** (`pl_PL-gosia`, `pl_PL-darkman`) | Błyskawiczny fallback CPU w środowiskach bez GPU |
| **`mlx-audio` (`0.6.13`)** | Runtime MLX (Apple Silicon) | **MIT** (PyPI) | **NEO & PRO (Mac)** | Zależnie od modelu | Wspólny, natywny silnik uruchamiający Qwen3-TTS, Chatterbox i Kokoro |

> [!WARNING]
> **Krytyczne odkrycie audytu licencyjnego (PyPI, `piper-tts 1.9.2`):** oryginalny `rhasspy/piper` (`<= 1.2.0`) był wydany na licencji MIT, natomiast nowsza paczka PyPI **`piper-tts 1.9.2`** (utrzymywana w linii `OHF-Voice/piper1-gpl` z linkowaniem `espeak-ng`) ma w metadanych PyPI licencję **`GPL-3.0-or-later`**! Jeśli w komercyjnym produkcie zamkniętym linkujesz kod na GPL bezpośrednio do własnej aplikacji, grozi ci obowiązek udostępnienia kodu źródłowego (efekt copyleft). Dlatego w naszym głównym stosie komercyjnym stawiamy na **`mlx-audio` (MIT)** + **`Qwen3-TTS` (Apache 2.0)** + **`Chatterbox Multilingual` (MIT)**, a `piper` (jeśli używany) powinien działać wyłącznie jako oddzielny, wymienny proces CLI lub z weryfikacją wersji licencji konkretnego głosu.

### Dlaczego świadomie odrzucamy popularne modele niekomercyjne?

W sieci znajdziesz dziesiątki tutoriali o **XTTS-v2 (Coqui)**, **Orpheus-3B (Llama)** czy **F5-TTS**. Zanim włożysz którykolwiek z nich do produktu na sprzedaż (np. w JDG), sprawdź ich licencje:
- **XTTS-v2** korzysta z **Coqui Public Model License (CPML)** — zakazuje użycia komercyjnego bez płatnej licencji, a firma Coqui zakończyła działalność (nie ma nawet od kogo jej kupić!).
- Modele TTS bazujące na **Llama 3** (np. warianty oparte o Llama-3.2-3B) dziedziczą **Llama Community License** (wymogi brandingu „Built with Llama”, limity i ograniczenia polityki użycia).
- Wybierając **Qwen3-TTS (Apache 2.0)** oraz **Chatterbox Multilingual (MIT)** śpisz spokojnie zarówno przy sprzedaży aplikacji B2C we Flutterze, jak i przy komercyjnej monetyzacji kanału YouTube w Module 14.

## Trzy warianty rodziny Qwen3-TTS — który wybrać?

Alibaba wydała Qwen3-TTS w trzech wyspecjalizowanych wariantach, każdy na Apache 2.0:

1. **`CustomVoice` (`0.6B` i `1.7B`)** — ma zestaw wbudowanych, dopracowanych głosów lektorskich (`Ryan`, `Aiden`, `Vivian`, `Serena`, `Dylan`, `Eric`, `Ono_Anna`, `Sohee`, `Uncle_Fu`) i obsługuje pole `instruct` sterujące emocją i stylem (np. *"Warm, clear documentary narrator voice"* albo *"Speak slowly with calm authority"*). To nasz główny wybór do Lekcji 2–4.
2. **`VoiceDesign` (`1.7B`)** — nie używa listy gotowych lektorów; **projektujesz zupełnie nowy głos samym opisem tekstowym** (wiek, płeć, tempo, barwa, emocja), co idealnie nadaje się do prototypowania postaci do gier i audiobooków na Profilu PRO.
3. **`Base` (`0.6B` i `1.7B`)** — wariant bazowy służący do **zero-shot voice cloning** (podajesz 3–5 sekund czystej próbki głosu `ref_audio` + jej transkrypcję `ref_text`) oraz jako punkt startowy do **fine-tuningu LoRA pod język polski** (Lekcja 5).

## Architektura całego projektu „Lokalny Lektor SLM” (Lekcje 2–5)

W kolejnych czterech lekcjach zbudujesz krok po kroku kompletny, produkcyjny system:

```
┌──────────────────────────────┐     HTTP POST /v1/audio/speech (WAV)
│  Aplikacja Flutter (L4)      │     HTTP POST /v1/audio/stream (NDJSON)
│  "Lokalny Lektor SLM"        ├────────────────────────────────────────┐
│  • edytor + wybór głosu      │                                        ▼
│  • podświetlanie zdania      │                        ┌───────────────────────────────┐
│  • Czytaj / Pauza / Stop     │                        │  Serwer TTS w Go (L3)         │
│  • eksport .wav              │                        │  • dzielenie na zdania        │
└──────────────────────────────┘                        │  • cache fraz SHA-256 na dysku│
                                                        │  • kolejka + cancel (Context) │
                                                        └──────────────┬────────────────┘
                                                                       │ HTTP / stdio (lokalnie)
                                                                       ▼
                                                        ┌───────────────────────────────┐
                                                        │  Silnik MLX-Audio (L2 & L5)   │
                                                        │  • normalizator tekstu PL     │
                                                        │  • Qwen3-TTS 0.6B/1.7B (MLX)  │
                                                        │  • Chatterbox PL / LoRA (L5)  │
                                                        └───────────────────────────────┘
```

Zwróć uwagę na czysty podział odpowiedzialności: **Python (`mlx-audio`) robi wyłącznie to, w czym jest bezkonkurencyjny** (uruchomienie wag MLX na GPU Apple Silicon), **Go** pilnuje współbieżności, dzielenia na zdania, anulowania zapytań (*barge-in*) i cache'owania na dysku, a **Flutter** daje lekki, responsywny interfejs użytkownika gotowy na macOS, Windows, Linux i urządzenia mobilne.

## Ćwiczenia

1. **Matematyka przepustowości tokenów kodeka.** Oblicz, ile kroków autoregresywnych musi wykonać główny Transformer modelu `Qwen3-TTS-12Hz`, żeby wygenerować 15-sekundowy akapit mowy, i porównaj tę liczbę ze starszym kodekiem działającym przy 75 Hz. Jaki ma to wpływ na czas do pierwszego dźwięku (TTFA) i rozmiar KV Cache na laptopie 8 GB RAM?
2. **Audyt licencji w swoim projekcie.** Przeprowadź za pomocą `curl` i API Hugging Face (`https://huggingface.co/api/models/<repo>`) sprawdzenie pola `tags` (`license:*`) oraz `gated` dla dwóch repozytoriów: `mlx-community/Qwen3-TTS-12Hz-0.6B-CustomVoice-8bit` oraz `ResembleAI/chatterbox`.
3. **Dobór silnika pod wymagania klienta.** Klient z kancelarii prawnej chce aplikację desktopową czytającą polskie pisma sądowe w 100% offline na MacBookach z 8 GB RAM, z budżetem wdrożeniowym 1 tydzień (brak czasu na zbieranie korpusu i trening LoRA). Który z silników z macierzy powyżej rekomendujesz jako wariant startowy i dlaczego odrzucasz XTTS-v2 oraz linkowanie biblioteki `piper-tts 1.9.2` wewnątrz zamkniętej binarki?

<details><summary>Rozwiązania referencyjne</summary>

1. **Matematyka kodeka:** dla `12 Hz` i `15 s` model wykonuje $12 \times 15 = 180$ kroków głównych (dla `12,5 Hz`: ~188 kroków). Dla kodeka `75 Hz` to aż $75 \times 15 = 1125$ kroków — ponad **6× dłuższa sekwencja**! Krótsza sekwencja 12 Hz oznacza 6× mniejszy KV Cache (kluczowe na 8 GB RAM) i możliwość wygenerowania pierwszego słyszalnego fragmentu audio (TTFA) już po kilkunastu krokach modelu.
2. **Polecenie audytu HF:**
   ```console
   curl -fsSL https://huggingface.co/api/models/mlx-community/Qwen3-TTS-12Hz-0.6B-CustomVoice-8bit | jq '{id, sha: .sha[0:8], gated, lic: [.tags[] | select(startswith("license:"))]}'
   curl -fsSL https://huggingface.co/api/models/ResembleAI/chatterbox | jq '{id, sha: .sha[0:8], gated, lic: [.tags[] | select(startswith("license:"))]}'
   ```
   Oba zwracają `gated: false` oraz permisywne licencje (`license:apache-2.0` i `license:mit`).
3. **Rekomendacja dla kancelarii:** przy twardym terminie 1 tygodnia i wymogu gotowego języka polskiego bez treningu najlepiej wdrożyć **Chatterbox Multilingual (MIT)** uruchomiony lokalnie (albo jako lekki proces zewnętrzny CLI **Piper** w zweryfikowanej, bezpiecznej licencyjnie konfiguracji z głosami MIT), a w kolejnym etapie zbudować własny polski adapter LoRA na `Qwen3-TTS-0.6B-Base` (Apache 2.0). **XTTS-v2** odpada bezwarunkowo (zakaz komercji w CPML), a bezpośrednie linkowanie `piper-tts 1.9.2` (GPL-3.0-or-later) w zamkniętym produkcie naraziłoby kod klienta na copyleft.

</details>

## Ściągawka

| Pojęcie | Znaczenie w LLM-TTS |
|---|---|
| **Kodek neuronowy (`12Hz`, `SNAC`, `WavTokenizer`)** | Zamienia ciągłą falę PCM (24 kHz) na dyskretne tokeny i z powrotem |
| **RTF (*Real-Time Factor*)** | $\text{czas generacji} / \text{długość audio}$; **RTF < 1,0** = szybciej niż mowa w czasie rzeczywistym |
| **TTFA (*Time To First Audio*)** | Czas od wysłania tekstu do uzyskania pierwszego odtwarzalnego bloku PCM |
| **`CustomVoice` vs `VoiceDesign` vs `Base`** | Gotowi lektorzy + emocje (`instruct`) vs głos z opisu tekstowego vs klonowanie + LoRA |
| **Bezpieczny stos M13** | `mlx-audio` (MIT) + `Qwen3-TTS` (Apache 2.0) + `Chatterbox` (MIT) + Go + Flutter |

## Podsumowanie

1. Nowoczesny **LLM-TTS** (taki jak `Qwen3-TTS` z kodekiem **12 Hz**) zastępuje sztywny pipeline fonemowy małym Transformerem generującym tokeny dźwięku — dając naturalną prozodię, kontrolę emocji opisem (`instruct`) i klonowanie głosu z kilku sekund nagrania.
2. Zweryfikowałeś w API Hugging Face i PyPI licencje całego stosu komercyjnego: `Qwen3-TTS` (**Apache 2.0**), `Chatterbox` (**MIT**), `Kokoro-82M` (**Apache 2.0**) i `mlx-audio 0.6.13` (**MIT**), wykrywając przy okazji pułapkę **`GPL-3.0-or-later`** w nowej paczce PyPI `piper-tts 1.9.2`.
3. W **Lekcji 2** uruchomisz na żywo `Qwen3-TTS-12Hz-0.6B` (NEO) i `1.7B` (PRO) w `mlx-audio`, zbudujesz przetestowany normalizator polskiego tekstu i zmierzysz realne **RTF** oraz **TTFA**.

<!-- nawigacja -->

---

**Poprzednia lekcja:** [Moduł 18, Lekcja 2: Panel zatwierdzeń HITL we Flutterze](../18-projekt-b2b-procesor-dokumentow/02-panel-zatwierdzen-hitl-flutter.md) · **Następna lekcja:** [2. Silnik Qwen3-TTS (MLX) i benchmark RTF/TTFA](02-qwen3-tts-mlx-i-benchmark.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
