---
id: slm-18-02
title: Voice B2B (contact center) i techniczne playbooki sektorowe
difficulty: Zaawansowany
section: Faza B2B — Bezpieczeństwo i utrzymanie on-premise
prerequisites:
  - 01-three-way-match-erp-i-edge.md
  - ../07-multimodalnosc-vision-audio/02-lokalne-audio-stt-i-tts.md
  - ../19-projekt-lokalny-tts-slm/03-serwer-tts-streaming-go.md
---

# 2. Voice B2B (contact center) i techniczne playbooki sektorowe

## Informacje o module

- **Poziom trudności:** Zaawansowany.
- **Wymagania wstępne:** [Lekcja 1](01-three-way-match-erp-i-edge.md), [Moduł 7: Audio STT/TTS](../07-multimodalnosc-vision-audio/README.md) oraz [Moduł 19: Lokalny serwer TTS w Go](../19-projekt-lokalny-tts-slm/README.md). Nie musisz znać przepisów branżowych — poniższe playbooki to **wyłącznie schematy techniczne**; w obszarach regulowanych (medycyna, prawo, finanse) ocena zgodności należy do prawnika i specjalistów branżowych.
- **Cele nauki:** Po tej lekcji potrafisz:
  1. Zaplanować budżet opóźnień dla lokalnego łańcucha **Voice B2B** (*audio → STT → maskowanie PII → SLM → akcja / TTS*) z obsługą przerwania rozmowy (*barge-in*).
  2. Dobrać gotowy zestaw mechanizmów z Modułów 1–17 pod pięć typowych sektorów B2B (przemysł, prawo, finanse, medycyna, administracja publiczna) wraz z ich kluczowymi ryzykami i testami.

---

W wielu firmach najważniejsze procesy nie zaczynają się od pliku PDF, lecz od rozmowy telefonicznej z działem obsługi albo zgłoszenia serwisowego. Jednocześnie architektura lokalnego SLM w szpitalu wygląda inaczej niż w hali produkcyjnej czy w urzędzie. W tej lekcji łączymy klocki z poprzednich modułów w budżet głosowy Voice B2B oraz pięć zwięzłych, technicznych playbooków sektorowych.

## 1. Voice B2B (*contact center*) — budżet opóźnień, maskowanie w locie i *barge-in*

W rozmowie telefonicznej opóźnienie powyżej `1,5–2,0 s` od końca zdania rozmówcy do początku odpowiedzi bota brzmi jak zerwane połączenie. Dlatego w lokalnym *contact center* (na silnikach z Modułów 7 i 13) liczymy twardy **budżet opóźnień** (*latency budget*):

```mermaid
flowchart LR
    MIC["Audio 16 kHz + VAD<br/>(~150 ms detekcja ciszy)"] --> STT["Lokalny STT (whisper.cpp / Parakeet)<br/>(~200–350 ms)"]
    STT --> PII["PIIVault (< 1 ms)<br/>(maskowanie PESEL/kart w locie)"]
    PII --> SLM["SLM (NEO 4B, /no_think)<br/>TTFT ~65–150 ms"]
    SLM --> TTS["Streaming TTS (Moduł 19)<br/>TTFA ~150–300 ms"]
```

Łączny budżet od końca wypowiedzi klienta do pierwszego dźwięku odpowiedzi zamyka się w **`~570–950 ms`** (przy strumieniowaniu zdań z SLM bezpośrednio do dekodera TTS). Dwie krytyczne zasady produkcyjne:
1. **Maskowanie PII w locie przed logowaniem:** transkrypcja ze STT przechodzi przez `PIIVault` z Modułu 13 w `< 1 ms`, zanim trafi do logu audytowego lub CRM — numery kart i PESEL podawane przez telefon nie zapisują się otwartym tekstem.
2. **Obsługa *barge-in* (przerwania rozmowy):** gdy detektor mowy (VAD) wykryje, że rozmówca zaczął mówić w trakcie odtwarzania odpowiedzi, serwer aplikacji natychmiast przerywa aktywne żądanie SLM i strumień TTS (w Go przez `cancel()` na `context.Context` — mechanizm z [Modułu 19, Lekcja 3](../19-projekt-lokalny-tts-slm/03-serwer-tts-streaming-go.md)), zwalniając slot KV w `llama-server`.

## 2. Techniczne playbooki sektorowe

Poniżej znajduje się pięć skondensowanych wzorców wdrożeniowych. Każdy wykorzystuje te same, przetestowane klocki z naszej serii — różnią się proporcjami i zestawem obowiązkowych testów akceptacyjnych.

### Playbook 1: Przemysł i serwis terenowy
- **Architektura:** Flutter offline-first (Moduł 10) + lokalny SLM `1.5B–4B` (NEO) na tablecie + lokalny RAG z instrukcjami maszyn + synchronizacja *edge* (`ScalOfflineLWW`, Lekcja 1) po powrocie do sieci zakładowej.
- **Główne ryzyka:** brak zasięgu w hali, przegrzewanie tabletu (*thermal throttling*), nieaktualna rewizja instrukcji serwisowej.
- **Kluczowe testy:** praca przy wyłączonym Wi-Fi (`TransportAirGapped`), wykrywanie konfliktu wersji instrukcji (Moduł 13/02), pomiar `tok/s` po 20 minutach pracy ciągłej.

### Playbook 2: Prawo, audyt i compliance
- **Architektura:** serwer PRO (48 GB+, `Qwen3-14B/32B` lub `Bielik 11B`, Apache 2.0) + RAG z pre-filteringiem ACL (Moduł 13/01) + wersjonowanie regulaminów + weryfikacja cytowań Poziom 1 i Poziom 2 + niezmienny log audytowy SHA-256.
- **Główne ryzyka:** zmyślone cytowanie paragrafu, pomieszanie wersji umowy, wyciek akt między klientami kancelarii (*multi-tenant*).
- **Kluczowe testy:** 0 wycieków między najemcami, 0 zmyślonych indeksów `[n]`, test integralności łańcucha audytowego.

### Playbook 3: Finanse i ubezpieczenia
- **Architektura:** VLM/OCR (Moduł 7) → JSON Schema (Moduł 4) → deterministyczny *3-way match* w kodzie aplikacji (arytmetyka w groszach, Lekcja 1) → kolejka ERP z `idempotency_key` + kolejka HITL + `PIIVault` (IBAN mod 97, Luhn, PESEL).
- **Główne ryzyka:** błędy arytmetyczne modelu, podwójne księgowanie przy ponowieniu, wyciek numerów kont i kart do logów.
- **Kluczowe testy:** zestaw przypadków *3-way match* (100% wykrytych niezgodności WZ/cen/sum), test idempotencji ERP, test mutacyjny maskowania IBAN/kart.

### Playbook 4: Medycyna i farmacja
- **Architektura:** w 100% on-premise bez wyjścia do internetu + `PIIVault` (anonimizacja danych pacjenta przed indeksacją i logami) + lokalny STT do dyktowania notatek (Moduł 7) + wsparcie strukturyzacji dokumentacji z obowiązkowym zatwierdzeniem lekarza (HITL).
- **Główne ryzyka:** wyciek wrażliwych danych zdrowotnych, halucynacja dawki lub wyniku badania w streszczeniu.
- **Kluczowe testy:** weryfikacja braku ruchu zewnętrznego (`TransportAirGapped`), weryfikacja cytowań Poziom 1+2, pełne usunięcie dokumentu z indeksu i cache.
- **Zastrzeżenie:** granica między narzędziem wspierającym pracę administracyjną/dokumentacyjną a **wyrobem medycznym** (MDR) wymaga indywidualnej oceny prawnej i regulacyjnej — ten playbook opisuje wyłącznie warstwę techniczną, nie stanowi porady prawnej ani medycznej.

### Playbook 5: Administracja publiczna
- **Architektura:** wdrożenie *air-gapped* z paczki offline (Moduł 14/02) + podpisany rejestr modeli Ed25519 + SBOM i skan `govulncheck` + wyłącznie licencje Commercial-Safe (Apache 2.0 / MIT) + brak telemetrii + atomowy backup i SLO (Moduł 15).
- **Główne ryzyka:** nieudokumentowane pochodzenie wag, niekontrolowane połączenia wychodzące, brak możliwości odtworzenia dokładnie tej samej wersji modelu podczas kontroli.
- **Kluczowe testy:** instalacja i weryfikacja paczki offline bez sieci, test `TransportAirGapped`, test atomowego rollbacku do poprzedniego wydania.

### Playbook 6: Obronność, służby i infrastruktura krytyczna (NATO / NIS2 / Sovereign Air-Gap)
- **Architektura:** fizycznie odcięta enklawa **Linux + NVIDIA GPU (K3s/Podman z `imagePullPolicy: Never` i `egress: []`)** albo węzły taktyczne **SWaP-C / DIL** (Moduł 16) + **Multi-Level Security (Bell-LaPadula: *No Read Up* / *No Write Down*)** z osobnymi enklawami RAG, KV Cache i LoRA per klauzula (*high-watermark*, Moduł 13/04) + szyfrowanie w spoczynku **AES-256-GCM / TPM 2.0 / HSM** i *crypto-shredding* + **Model Intake Gate** (zakaz `pickle`, skan `chat_template` Jinja, Offline Red-Teaming przed promocją) + pełny **Push-Based Air-Gap** (OCI `@sha256:`, `vendor`, lokalne CA mTLS) + jednokierunkowa **Dioda Danych** eksportująca zdarzenia **SIEM CEF** (Moduły 14/03 i 15/03).
- **Główne ryzyka:** wyciek między klauzulami tajności przez wspólny indeks/KV Cache/LoRA, backdoor lub `pickle` RCE w zewnętrznych wagach, ukryta telemetria OS/bibliotek, awaria zasilania/łączności w środowisku DIL.
- **Kluczowe testy:** test Bell-LaPadula (*No Read Up / No Write Down*) i AAD na zaszyfrowanych rekordach, test blokady `HIDDEN_PICKLE` i SSTI Jinja, audyt manifestu K3s (`egress: []`), test jednokierunkowej Diody Danych (HMAC + detekcja utraconych pakietów) oraz test routingu DIL z eskalacją do operatora HITL bez chmury.

## Ćwiczenia

1. **Analiza budżetu Voice B2B:** Jeśli zamienisz model `Qwen3-4B` (`TTFT = 65 ms`) na `Qwen3-14B` (`TTFT = 420 ms`), jak zmieni się łączny czas reakcji w łańcuchu *audio → STT (250 ms) → PII (1 ms) → SLM → TTS (250 ms)* i czy nadal zmieścisz się w progu naturalnej rozmowy (`< 1,0 s`)?
2. **Dobór playbooka:** Klient z branży księgowej obsługujący 15 spółek z o.o. na jednym serwerze prosi o asystenta faktur i regulaminów. Wypisz 4 obowiązkowe mechanizmy z Modułów 19–17, bez których nie wolno podpisać odbioru wdrożenia.

<details>
<summary>Rozwiązania referencyjne</summary>

1. Z `Qwen3-4B` (plus 150 ms VAD): `150 + 250 + 1 + 65 + 250 = 716 ms` (bardzo płynna rozmowa). Z `Qwen3-14B`: `150 + 250 + 1 + 420 + 250 = 1071 ms` — przekraczamy próg 1 s już przy jednym dzwoniącym; przy kilku równoległych rozmowach kolejka podniesie czas powyżej 2 s. Do Voice B2B pierwszym wyborem jest szybki model klasy NEO (4B) z `/no_think`.
2. (1) Pre-filtering *multi-tenant* po `tenant_id` (izolacja 15 spółek, Moduł 13/01), (2) deterministyczny *3-way match* w groszach `int64` + kolejka HITL (Moduł 17/01), (3) `PIIVault` (IBAN/NIP/PESEL) + niezmienny log audytowy SHA-256 (Moduł 13/03), (4) atomowy backup indeksu + kontrola przyjęć `429` (Moduł 15).

</details>

## Ściągawka

| Sektor | Priorytet nr 1 | Kluczowy mechanizm serii |
|---|---|---|
| Przemysł / serwis | Praca offline + aktualne instrukcje | Flutter offline + `ScalOfflineLWW` + wersjonowanie |
| Prawo / compliance | Cytowania + brak wycieków | Pre-filtering ACL + cytowania P1/P2 + log SHA-256 |
| Finanse | Zero błędów kwot i duplikatów | *3-way match* (`int64`) + `idempotency_key` + HITL |
| Medycyna *(tech only)* | Prywatność + kontrola lekarza | On-premise air-gap + `PIIVault` + obowiązkowy HITL |
| Administracja | Suwerenność i odtwarzalność | Paczka offline + Ed25519 + SBOM + rollback |
| Obronność / NIS2 | Fizyczny air-gap, klauzule i DIL | MLS + AES-GCM/TPM + zakaz `pickle` + Dioda Danych + K3s/SWaP-C |

## Podsumowanie

1. Płynny lokalny Voice B2B wymaga zmieszczenia całego łańcucha *VAD + STT + PII + SLM + TTS* poniżej `1 s`, co wymusza szybki model klasy NEO, maskowanie PII w locie oraz natychmiastowy *barge-in* przez `context.Context`.
2. Różne sektory B2B korzystają z tych samych fundamentów technicznych (ACL, cytowania, PII, audyt, supply-chain, Day-2 Ops, *3-way match*), zmieniając wyłącznie akcenty i kryteria odbioru.

---

**Poprzednia lekcja:** [1. SLM + reguły deterministyczne (*3-way match*), integracje ERP i praca na brzegu (*edge*)](01-three-way-match-erp-i-edge.md) · **Następny moduł:** [Moduł 18: Projekt flagowy — „Bezpieczny Procesor Dokumentów On-Premise”](../18-projekt-b2b-procesor-dokumentow/README.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
