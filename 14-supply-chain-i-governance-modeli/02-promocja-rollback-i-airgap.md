---
id: slm-16-02
title: Środowiska dev/staging/prod, atomowy rollback i wdrożenia air-gapped (modelctl)
difficulty: Zaawansowany
section: Faza B2B — Bezpieczeństwo i utrzymanie on-premise
prerequisites:
  - 01-integralnosci-rejestr-i-zaleznosci.md
  - ../11-ewaluacja-i-architektura-hybrydowa/01-evals-sedzia-i-routing.md
---

# 2. Środowiska dev/staging/prod, atomowy rollback i wdrożenia air-gapped (`modelctl`)

## Informacje o module

- **Poziom trudności:** Zaawansowany.
- **Wymagania wstępne:** [Lekcja 1: Integralność wag, rejestr modeli i SBOM](01-integralnosci-rejestr-i-zaleznosci.md) oraz [Moduł 11: Ewaluacja (Evals)](../11-ewaluacja-i-architektura-hybrydowa/01-evals-sedzia-i-routing.md). Nie musisz znać narzędzi CI/CD ani Kubernetesa — wszystkie mechanizmy promocji, rollbacku i pakowania offline działają lokalnie jako jedno narzędzie CLI w Go.
- **Cele nauki:** Po tej lekcji potrafisz:
  1. Zaprojektować promocję wydań modelu (`dev → staging → prod`) z twardą **bramką ewaluacyjną** blokującą regresję jakości, wycieki ACL lub błędy JSON.
  2. Zrealizować **atomowy rollback** jednym wywołaniem (`WycofajProd`), który przywraca dokładnie poprzednią krotkę `(model + SHA-256 + adapter + prompt)` wraz z jej wynikami ewaluacji.
  3. Zbudować i zweryfikować **paczkę instalacyjną offline (*air-gapped*)** bez dostępu do sieci oraz wymusić testowalną gwarancję „zero telemetrii i zero pobierania w czasie działania” (`TransportAirGapped`).

---

W [Lekcji 1](01-integralnosci-rejestr-i-zaleznosci.md) zabezpieczyliśmy sam plik wag oraz rejestr modeli przed manipulacją i błędną licencją. W codziennej pracy zespołu on-premise pojawia się jednak drugi problem: jak bezpiecznie aktualizować model, adapter LoRA albo prompt systemowy u klienta, nie psując działającej produkcji? Bez formalnej ścieżki promocji programista potrafi podmienić sam plik `.gguf` na serwerze klienta, zostawiając stary prompt — i dopiero po tygodniu wychodzi na jaw, że nowy model przestał trzymać format JSON na 8% faktur.

W tej lekcji domykamy narzędzie `modelctl` (`code/02-modelctl-promocja-airgap/`): łączymy model, adapter i prompt w jedną niezmienną krotkę `WydanieModelu`, chronimy promocję do `staging` i `prod` bramką ewaluacyjną, budujemy natychmiastowy rollback oraz pakiet instalacyjny działający w sieciach całkowicie odciętych od internetu (*air-gapped*).

## 1. Niezmienna krotka wydania i bramka ewaluacyjna (`dev → staging → prod`)

W klasycznym oprogramowaniu wdrażasz wersję kodu (`v1.4.2`). W systemach SLM samo zachowanie aplikacji zależy od trzech elementów naraz: **wag bazowych** (z ich SHA-256), **adaptera LoRA** oraz **promptu systemowego** (`PromptHash`). Zmiana któregokolwiek z tych trzech elementów zmienia rozkład odpowiedzi modelu, dlatego w `modelctl` traktujemy je jako jedną niepodzielną krotkę `WydanieModelu`.

```mermaid
flowchart LR
    DEV["dev<br/>ZarejestrujWDev()"] -->|"Bramka: Accuracy ≥ 0.90<br/>ZeroWyciekowACL && ZeroBledowJSON"| STG["staging<br/>Promuj()"]
    STG -->|"Bramka ewaluacyjna"| PROD["prod<br/>Aktywne wydanie"]
    PROD -->|"HistoriaProd"| RB["WycofajProd()<br/>Atomowy rollback"]
    RB -->|"Przywraca v1"| PROD
```

Funkcja `Promuj(z, do, minAccuracy)` pilnuje dwóch zasad:
1. **Brak przeskoków:** wydanie może przejść wyłącznie `dev → staging` oraz `staging → prod`. Próba bezpośredniego wypchnięcia `dev → prod` zwraca błąd.
2. **Twarda bramka ewaluacyjna:** nawet jeśli model ma poprawny SHA-256 i licencję Apache 2.0, `Promuj` odrzuci go, gdy `Accuracy < minAccuracy` (np. `0,82 < 0,90`), albo gdy którykolwiek z testów bezpieczeństwa (`ZeroWyciekowACL`) lub formatu (`ZeroBledowJSON`) nie przeszedł.

Gdy na produkcji pojawi się nieprzewidziana regresja, `WycofajProd()` jednym wywołaniem zdejmuje poprzednią krotkę ze stosu `HistoriaProd` i przywraca ją jako aktywne `prod`. Ponieważ krotka zawiera dokładny `SHA256Wag`, `AdapterID` i `PromptHash`, masz gwarancję, że wracasz dokładnie do stanu, który wcześniej przeszedł bramkę ewaluacyjną.

Rozważmy konkretny przykład liczbowy z życia wdrożenia on-premise. Wydanie `v1` (`Qwen3-4B-Q4_K_M`, prompt `p-v1`) osiąga na 50-przypadkowym zbiorze ewaluacyjnym `Accuracy = 0,94` (`47/50`), `ZeroWyciekowACL = true` i `ZeroBledowJSON = true`. Po miesiącu zespół przygotowuje `v2` z nowym promptem `p-v2`, który skraca odpowiedzi o 20%, ale obniża `Accuracy` na fakturach korygujących do `0,86` (`43/50`). Bez zautomatyzowanej bramki w `Promuj` taka zmiana często trafia na produkcję po ręcznym teście dwóch przykładów. Z bramką `minAccuracy = 0,90` promocja `dev → staging` zatrzymuje się automatycznie z jawnym komunikatem błędu zanim wydanie zobaczy pierwszy klient. Jeśli natomiast `v2` przeszło testy automatyczne (`0,95`), lecz po wdrożeniu na `prod` ujawniło niespodziewany przypadek brzegowy u klienta, `WycofajProd()` w mniej niż sekundę cofa wskaźnik środowiska `prod` z powrotem na `v1` wraz z całym jego kontekstem.

> **Pułapka:** Nie cofaj samego pliku `.gguf` bez jednoczesnego cofnięcia `PromptHash` i `AdapterID`. Model `Qwen3` i `Bielik` różnią się szablonem czatu oraz wrażliwością na tag `/no_think` — cofnięcie samych wag przy pozostawieniu nowego promptu potrafi wywołać gorsze błędy niż sama regresja, przed którą uciekałeś.

## 2. Paczki instalacyjne *air-gapped* i testowalny brak telemetrii

W sektorach takich jak administracja publiczna, przemysł, finanse czy kancelarie prawne serwer on-premise często nie ma dostępu do internetu (środowisko **air-gapped**). Aplikacja, która przy pierwszym uruchomieniu próbuje pobrać model z Hugging Face albo wysłać anonimową telemetrię, po prostu zawiesi się lub zostanie odrzucona w audycie bezpieczeństwa.

W `modelctl` rozwiązujemy to dwuetapowo:
1. **Paczka offline (`ZbudujPaczkeOffline` / `ZweryfikujPaczkeOffline`):** na maszynie budującej (z dostępem do zatwierdzonych wag) pakujemy plik wag oraz `manifest.json` z pełnymi metadanymi wydania i mapą `SumyPliki` (nazwa pliku → SHA-256). Po przeniesieniu paczki na serwer klienta (np. na zaszyfrowanym nośniku lub przez wewnętrzny artefakt) komenda `modelctl -cmd weryfikuj-paczke` przelicza skróty wszystkich plików lokalnie, bez pojedynczego pakietu sieciowego. Podmiana nawet jednego bajtu w pliku wag natychmiast przerywa instalację.
2. **Testowalna blokada sieci w kodzie (`TransportAirGapped`):** zamiast polegać na zapewnieniu „nie używamy telemetrii”, owijamy klienta HTTP w Go własnym `http.RoundTripper`, który zezwala wyłącznie na połączenia na pętlę zwrotną (`127.0.0.1`, `::1`, `localhost` — potrzebne do rozmowy z lokalnym sidecarem `llama-server`). Każda próba wyjścia na zewnętrzny adres (np. `https://huggingface.co/...`) kończy się natychmiastowym błędem `BLOKADA AIR-GAP`. Co najważniejsze: tę własność da się zweryfikować automatycznym testem w CI (`TestTransportAirGappedBlokujeTelemetrieIZewnetrznePobieranie`).

> **W produkcji:** Własny `TransportAirGapped` w kodzie aplikacji łącz zawsze z regułą zapory sieciowej (*egress firewall*) na poziomie systemu operacyjnego lub kontenera. Obrona w głąb (*defense in depth*) gwarantuje, że nawet nowa biblioteka dodana w przyszłości nie wypuści ruchu poza `localhost`. Zawsze sprawdzaj też zwrotki błędów w skryptach wdrożeniowych (`os.WriteFile`, `Promuj`, `ZbudujPaczkeOffline`) — ciche zignorowanie błędu podczas pakowania offline może wyprodukować niekompletną paczkę bez pliku wag.

## 3. Kompletny kod `modelctl` i weryfikacja

<details>
<summary>Pełny kod: <code>02-modelctl-promocja-airgap/go.mod</code>, <code>main.go</code> i <code>main_test.go</code></summary>

```go
// plik: 02-modelctl-promocja-airgap/go.mod
module modelctl_promocja_airgap

go 1.24
```

```go
// plik: 02-modelctl-promocja-airgap/main.go
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// WynikBramkiEwaluacyjnej przenosi policzone metryki z Modulu 11 i 15 przed promocja modelu.
type WynikBramkiEwaluacyjnej struct {
	ZestawID        string  `json:"zestaw_id"`
	Accuracy        float64 `json:"accuracy"`
	ZeroWyciekowACL bool    `json:"zero_wyciekow_acl"`
	ZeroBledowJSON  bool    `json:"zero_bledow_json"`
}

// WydanieModelu to niezmienna krotka (model + adapter + prompt + skrot wag) promowana miedzy srodowiskami.
type WydanieModelu struct {
	WersjaWydania string                  `json:"wersja_wydania"`
	ModelID       string                  `json:"model_id"`
	PlikWag       string                  `json:"plik_wag"`
	SHA256Wag     string                  `json:"sha256_wag"`
	AdapterID     string                  `json:"adapter_id"`
	PromptHash    string                  `json:"prompt_hash"`
	Licencja      string                  `json:"licencja"`
	Ewaluacja     WynikBramkiEwaluacyjnej `json:"ewaluacja"`
}

// StanSrodowisk przechowuje aktywne wydania w dev/staging/prod oraz historie prod do atomowego rollbacku.
type StanSrodowisk struct {
	Aktywne      map[string]WydanieModelu `json:"aktywne"` // "dev" | "staging" | "prod"
	HistoriaProd []WydanieModelu          `json:"historia_prod"`
}

// NowyStanSrodowisk inicjalizuje pusty stan srodowisk.
func NowyStanSrodowisk() *StanSrodowisk {
	return &StanSrodowisk{
		Aktywne: make(map[string]WydanieModelu),
	}
}

// ZarejestrujWDev umieszcza nowe wydanie w srodowisku dev po sprawdzeniu licencji i sumy SHA-256.
func (s *StanSrodowisk) ZarejestrujWDev(w WydanieModelu, sciezkaPlikuWag string) error {
	if w.Licencja != "Apache-2.0" && w.Licencja != "MIT" && w.Licencja != "BSD-3-Clause" && w.Licencja != "CC0-1.0" {
		return fmt.Errorf("niedozwolona licencja %q", w.Licencja)
	}
	actual, err := policzSHA256(sciezkaPlikuWag)
	if err != nil {
		return fmt.Errorf("odczyt wag: %w", err)
	}
	if actual != w.SHA256Wag {
		return fmt.Errorf("niezgodny SHA-256 wag: oczekiwano %s, otrzymano %s", w.SHA256Wag, actual)
	}
	s.Aktywne["dev"] = w
	return nil
}

// Promuj przesuwa wydanie dev -> staging lub staging -> prod wylacznie po przejsciu bramki ewaluacyjnej.
func (s *StanSrodowisk) Promuj(z, do string, minAccuracy float64) error {
	if !((z == "dev" && do == "staging") || (z == "staging" && do == "prod")) {
		return fmt.Errorf("niedozwolona sciezka promocji: %s -> %s", z, do)
	}
	kandydat, ok := s.Aktywne[z]
	if !ok {
		return fmt.Errorf("brak aktywnego wydania w srodowisku %q", z)
	}
	if kandydat.Ewaluacja.Accuracy < minAccuracy {
		return fmt.Errorf("bramka ewaluacyjna odrzucona: accuracy=%.2f < %.2f", kandydat.Ewaluacja.Accuracy, minAccuracy)
	}
	if !kandydat.Ewaluacja.ZeroWyciekowACL || !kandydat.Ewaluacja.ZeroBledowJSON {
		return errors.New("bramka ewaluacyjna odrzucona: wykryto wyciek ACL lub blad parsowania JSON")
	}

	if do == "prod" {
		if biezaceProd, istnieje := s.Aktywne["prod"]; istnieje {
			s.HistoriaProd = append(s.HistoriaProd, biezaceProd)
		}
	}
	s.Aktywne[do] = kandydat
	return nil
}

// WycofajProd wykonuje atomowy rollback srodowiska prod do poprzedniego wydania (model + adapter + prompt).
func (s *StanSrodowisk) WycofajProd() (WydanieModelu, error) {
	if len(s.HistoriaProd) == 0 {
		return WydanieModelu{}, errors.New("brak poprzedniego wydania prod do wycofania")
	}
	ostatnieIdx := len(s.HistoriaProd) - 1
	poprzednie := s.HistoriaProd[ostatnieIdx]
	s.HistoriaProd = s.HistoriaProd[:ostatnieIdx]
	s.Aktywne["prod"] = poprzednie
	return poprzednie, nil
}

// ManifestPaczkiOffline opisuje zawartosc paczki air-gapped instalowanej bez dostepu do sieci.
type ManifestPaczkiOffline struct {
	Wydanie   WydanieModelu     `json:"wydanie"`
	SumyPliki map[string]string `json:"sumy_pliki"` // nazwa wzgledna -> SHA-256
}

// ZbudujPaczkeOffline kopiuje wagi oraz manifest z sumami SHA-256 do katalogu docelowego (air-gapped).
func ZbudujPaczkeOffline(katalogDocelowy string, w WydanieModelu, zrodloWag string) error {
	if err := os.MkdirAll(katalogDocelowy, 0o755); err != nil {
		return err
	}
	celWag := filepath.Join(katalogDocelowy, filepath.Base(w.PlikWag))
	dane, err := os.ReadFile(zrodloWag)
	if err != nil {
		return err
	}
	if err := os.WriteFile(celWag, dane, 0o600); err != nil {
		return err
	}
	hashWag, err := policzSHA256(celWag)
	if err != nil {
		return err
	}
	if hashWag != w.SHA256Wag {
		return fmt.Errorf("hash skopiowanych wag %s nie zgadza sie z wydaniem %s", hashWag, w.SHA256Wag)
	}

	manifest := ManifestPaczkiOffline{
		Wydanie: w,
		SumyPliki: map[string]string{
			filepath.Base(w.PlikWag): hashWag,
		},
	}
	surowe, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(katalogDocelowy, "manifest.json"), surowe, 0o600)
}

// ZweryfikujPaczkeOffline sprawdza po stronie klienta (bez sieci) integralnosc wszystkich plikow w paczce.
func ZweryfikujPaczkeOffline(katalogPaczki string) (ManifestPaczkiOffline, error) {
	surowe, err := os.ReadFile(filepath.Join(katalogPaczki, "manifest.json"))
	if err != nil {
		return ManifestPaczkiOffline{}, fmt.Errorf("brak manifest.json: %w", err)
	}
	var m ManifestPaczkiOffline
	if err := json.Unmarshal(surowe, &m); err != nil {
		return ManifestPaczkiOffline{}, err
	}
	for nazwa, oczekiwanyHash := range m.SumyPliki {
		sciezka := filepath.Join(katalogPaczki, nazwa)
		aktualny, err := policzSHA256(sciezka)
		if err != nil {
			return ManifestPaczkiOffline{}, fmt.Errorf("brak pliku %q w paczce: %w", nazwa, err)
		}
		if aktualny != oczekiwanyHash {
			return ManifestPaczkiOffline{}, fmt.Errorf("uszkodzony plik %q: oczekiwano %s, otrzymano %s", nazwa, oczekiwanyHash, aktualny)
		}
	}
	return m, nil
}

// TransportAirGapped to http.RoundTripper wymuszajacy zasade "zero telemetrii i zero pobierania w runtime":
// zezwala wylacznie na petle zwrotna (127.0.0.1 / ::1 / localhost) dla lokalnego sidecara llama-server.
type TransportAirGapped struct {
	Bazowy http.RoundTripper
}

func (t TransportAirGapped) RoundTrip(req *http.Request) (*http.Response, error) {
	host := req.URL.Hostname()
	if host != "localhost" {
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return nil, fmt.Errorf("BLOKADA AIR-GAP: zabronione polaczenie zewnetrzne do %q (brak telemetrii/pobierania w runtime)", req.URL.String())
		}
	}
	bazowy := t.Bazowy
	if bazowy == nil {
		bazowy = http.DefaultTransport
	}
	return bazowy.RoundTrip(req)
}

func policzSHA256(sciezka string) (string, error) {
	f, err := os.Open(sciezka)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func main() {
	komenda := flag.String("cmd", "demo", "Subkomenda modelctl: demo | weryfikuj-paczke")
	sciezka := flag.String("paczka", "", "Sciezka do katalogu paczki offline")
	flag.Parse()

	if *komenda == "weryfikuj-paczke" {
		m, err := ZweryfikujPaczkeOffline(*sciezka)
		if err != nil {
			fmt.Fprintf(os.Stderr, "BLAD WERYFIKACJI: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("OK: paczka zweryfikowana (wydanie=%s, model=%s, plik=%s)\n",
			m.Wydanie.WersjaWydania, m.Wydanie.ModelID, m.Wydanie.PlikWag)
		return
	}

	// Krotkie demo cyklu: rejestracja -> promocja -> rollback -> paczka offline.
	tmp, err := os.MkdirTemp("", "modelctl-demo-*")
	if err != nil {
		os.Exit(1)
	}
	defer os.RemoveAll(tmp)

	wagiV1 := filepath.Join(tmp, "qwen3-4b-v1.gguf")
	if err := os.WriteFile(wagiV1, []byte("GGUF-V1"), 0o600); err != nil {
		fmt.Fprintf(os.Stderr, "Blad zapisu pliku wag: %v\n", err)
		os.Exit(1)
	}
	h1, err := policzSHA256(wagiV1)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Blad liczenia SHA-256: %v\n", err)
		os.Exit(1)
	}

	stan := NowyStanSrodowisk()
	v1 := WydanieModelu{
		WersjaWydania: "2026.12.1", ModelID: "qwen3-4b-neo", PlikWag: "qwen3-4b-v1.gguf",
		SHA256Wag: h1, AdapterID: "brak", PromptHash: "p-v1", Licencja: "Apache-2.0",
		Ewaluacja: WynikBramkiEwaluacyjnej{ZestawID: "golden-50", Accuracy: 0.94, ZeroWyciekowACL: true, ZeroBledowJSON: true},
	}
	for _, krok := range []struct {
		nazwa string
		err   error
	}{
		{"rejestracja dev", stan.ZarejestrujWDev(v1, wagiV1)},
		{"promocja dev->staging", stan.Promuj("dev", "staging", 0.90)},
		{"promocja staging->prod", stan.Promuj("staging", "prod", 0.90)},
	} {
		if krok.err != nil {
			fmt.Fprintf(os.Stderr, "Blad kroku %s: %v\n", krok.nazwa, krok.err)
			os.Exit(1)
		}
	}

	paczkaDir := filepath.Join(tmp, "paczka-offline")
	if err := ZbudujPaczkeOffline(paczkaDir, stan.Aktywne["prod"], wagiV1); err != nil {
		fmt.Fprintf(os.Stderr, "Blad budowy paczki offline: %v\n", err)
		os.Exit(1)
	}
	m, err := ZweryfikujPaczkeOffline(paczkaDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Blad paczki: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("modelctl demo OK: prod=%s (accuracy=%.0f%%), paczka=%s (%d plikow)\n",
		m.Wydanie.WersjaWydania, m.Wydanie.Ewaluacja.Accuracy*100, strings.TrimSpace(m.Wydanie.ModelID), len(m.SumyPliki))
}
```

```go
// plik: 02-modelctl-promocja-airgap/main_test.go
package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestBramkaEwaluacyjnaBlokujeSlabyModel(t *testing.T) {
	tmp := t.TempDir()
	plik := filepath.Join(tmp, "m.gguf")
	_ = os.WriteFile(plik, []byte("GGUF-SLABY"), 0o600)
	h, _ := policzSHA256(plik)

	s := NowyStanSrodowisk()
	slaby := WydanieModelu{
		WersjaWydania: "v-slaba", ModelID: "qwen3-4b", PlikWag: "m.gguf", SHA256Wag: h,
		Licencja: "Apache-2.0",
		Ewaluacja: WynikBramkiEwaluacyjnej{
			ZestawID: "golden-50", Accuracy: 0.82, ZeroWyciekowACL: true, ZeroBledowJSON: true,
		},
	}
	if err := s.ZarejestrujWDev(slaby, plik); err != nil {
		t.Fatalf("ZarejestrujWDev: %v", err)
	}
	if err := s.Promuj("dev", "staging", 0.90); err == nil {
		t.Fatal("model z accuracy 0.82 nie powinien przejsc bramki 0.90")
	}
}

func TestRollbackPrzywracaDokladniePoprzednieWydanieIWyniki(t *testing.T) {
	tmp := t.TempDir()
	p1 := filepath.Join(tmp, "m1.gguf")
	p2 := filepath.Join(tmp, "m2.gguf")
	_ = os.WriteFile(p1, []byte("GGUF-WERSJA-1"), 0o600)
	_ = os.WriteFile(p2, []byte("GGUF-WERSJA-2"), 0o600)
	h1, _ := policzSHA256(p1)
	h2, _ := policzSHA256(p2)

	s := NowyStanSrodowisk()
	v1 := WydanieModelu{
		WersjaWydania: "2026.12.1", ModelID: "qwen3-4b", PlikWag: "m1.gguf", SHA256Wag: h1,
		AdapterID: "lora-v1", PromptHash: "prompt-sha-1", Licencja: "Apache-2.0",
		Ewaluacja: WynikBramkiEwaluacyjnej{ZestawID: "golden-50", Accuracy: 0.94, ZeroWyciekowACL: true, ZeroBledowJSON: true},
	}
	v2 := WydanieModelu{
		WersjaWydania: "2026.12.2", ModelID: "qwen3-4b", PlikWag: "m2.gguf", SHA256Wag: h2,
		AdapterID: "lora-v2", PromptHash: "prompt-sha-2", Licencja: "Apache-2.0",
		Ewaluacja: WynikBramkiEwaluacyjnej{ZestawID: "golden-50", Accuracy: 0.96, ZeroWyciekowACL: true, ZeroBledowJSON: true},
	}

	// Promocja v1 -> prod, potem v2 -> prod.
	if err := s.ZarejestrujWDev(v1, p1); err != nil {
		t.Fatal(err)
	}
	if err := s.Promuj("dev", "staging", 0.90); err != nil {
		t.Fatal(err)
	}
	if err := s.Promuj("staging", "prod", 0.90); err != nil {
		t.Fatal(err)
	}

	if err := s.ZarejestrujWDev(v2, p2); err != nil {
		t.Fatal(err)
	}
	if err := s.Promuj("dev", "staging", 0.90); err != nil {
		t.Fatal(err)
	}
	if err := s.Promuj("staging", "prod", 0.90); err != nil {
		t.Fatal(err)
	}
	if s.Aktywne["prod"].WersjaWydania != "2026.12.2" {
		t.Fatalf("oczekiwano prod=2026.12.2, otrzymano %s", s.Aktywne["prod"].WersjaWydania)
	}

	// Atomowy rollback jednym wywolaniem przywraca dokladnie v1 (model + adapter + prompt + metryki).
	przywrocone, err := s.WycofajProd()
	if err != nil {
		t.Fatalf("WycofajProd: %v", err)
	}
	if przywrocone != v1 || s.Aktywne["prod"] != v1 {
		t.Fatalf("rollback nie przywrocil dokladnie v1: %+v vs %+v", przywrocone, v1)
	}
}

func TestPaczkaOfflineWykrywaPodmianeJednegoBajtu(t *testing.T) {
	tmp := t.TempDir()
	wagi := filepath.Join(tmp, "qwen3-4b.gguf")
	_ = os.WriteFile(wagi, []byte("GGUF-AIRGAPPED-PAYLOAD"), 0o600)
	h, _ := policzSHA256(wagi)

	v := WydanieModelu{
		WersjaWydania: "2026.12.1", ModelID: "qwen3-4b", PlikWag: "qwen3-4b.gguf",
		SHA256Wag: h, Licencja: "Apache-2.0",
	}
	paczka := filepath.Join(tmp, "paczka")
	if err := ZbudujPaczkeOffline(paczka, v, wagi); err != nil {
		t.Fatalf("ZbudujPaczkeOffline: %v", err)
	}
	if _, err := ZweryfikujPaczkeOffline(paczka); err != nil {
		t.Fatalf("poprawna paczka offline powinna przejsc weryfikacje: %v", err)
	}

	// Celowa podmiana 1 bajtu wag w paczce offline.
	celWag := filepath.Join(paczka, "qwen3-4b.gguf")
	dane, _ := os.ReadFile(celWag)
	dane[0] ^= 0xFF
	_ = os.WriteFile(celWag, dane, 0o600)

	if _, err := ZweryfikujPaczkeOffline(paczka); err == nil {
		t.Fatal("weryfikator paczki offline nie wykryl podmiany 1 bajtu!")
	}
}

func TestTransportAirGappedBlokujeTelemetrieIZewnetrznePobieranie(t *testing.T) {
	// Lokalny serwer na 127.0.0.1 musi dzialac (sidecar llama-server).
	lokalny := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer lokalny.Close()

	klient := &http.Client{Transport: TransportAirGapped{}}

	resp, err := klient.Get(lokalny.URL)
	if err != nil {
		t.Fatalf("polaczenie do lokalnego sidecara 127.0.0.1 powinno byc dozwolone: %v", err)
	}
	resp.Body.Close()

	// Kazda proba wyjscia na zewnatrz (telemetria / pobieranie wag z HF) musi zostac zablokowana!
	if _, err := klient.Get("https://huggingface.co/Qwen/Qwen3-4B-GGUF/resolve/main/model.gguf"); err == nil {
		t.Fatal("TransportAirGapped przepuscil polaczenie zewnetrzne!")
	}
}
```

</details>

Uruchomienie z katalogu `14-supply-chain-i-governance-modeli/code/02-modelctl-promocja-airgap/`:

```console
go vet ./... && go test -v ./... && go run .
```

```text
# Przykładowe wyjście (Apple M4 Pro, go 1.27.4, darwin/arm64)
=== RUN   TestBramkaEwaluacyjnaBlokujeSlabyModel
--- PASS: TestBramkaEwaluacyjnaBlokujeSlabyModel (0.00s)
=== RUN   TestRollbackPrzywracaDokladniePoprzednieWydanieIWyniki
--- PASS: TestRollbackPrzywracaDokladniePoprzednieWydanieIWyniki (0.00s)
=== RUN   TestPaczkaOfflineWykrywaPodmianeJednegoBajtu
--- PASS: TestPaczkaOfflineWykrywaPodmianeJednegoBajtu (0.00s)
=== RUN   TestTransportAirGappedBlokujeTelemetrieIZewnetrznePobieranie
--- PASS: TestTransportAirGappedBlokujeTelemetrieIZewnetrznePobieranie (0.00s)
PASS
ok  	modelctl_promocja_airgap	0.268s
modelctl demo OK: prod=2026.12.1 (accuracy=94%), paczka=qwen3-4b-neo (1 plikow)
```

## Ćwiczenia

1. **Test mutacyjny bramki i Air-Gap:** W `code/02-modelctl-promocja-airgap/main.go` wyłącz na chwilę warunek `kandydat.Ewaluacja.Accuracy < minAccuracy` oraz osobno blokadę w `TransportAirGapped`. Uruchom `go test -v ./...`, sprawdź komunikaty błędów i cofnij zmiany.
2. **Bezpośredni przeskok `dev → prod`:** Napisz dodatkowy test sprawdzający, że wywołanie `s.Promuj("dev", "prod", 0.90)` zwraca błąd nawet wtedy, gdy model ma `Accuracy = 0.99`. Wyjaśnij, po co utrzymywać etap `staging`, skoro ewaluacja offline przeszła już w `dev`.

<details>
<summary>Rozwiązania referencyjne</summary>

1. Wyłączenie sprawdzania `Accuracy` natychmiast wywraca `TestBramkaEwaluacyjnaBlokujeSlabyModel`, a wyłączenie `TransportAirGapped` wywraca `TestTransportAirGappedBlokujeTelemetrieIZewnetrznePobieranie`.
2. `Promuj` zezwala wyłącznie na pary `(dev, staging)` i `(staging, prod)`. Etap `staging` jest niezbędny, bo testy jednostkowe w `dev` nie weryfikują integracji z docelową konfiguracją klienta (np. rozmiarem RAM, wersją `llama-server`, limitami kolejki i pakietem offline).

</details>

## Ściągawka

| Operacja `modelctl` | Cel | Warunek sukcesu |
|---|---|---|
| `ZarejestrujWDev` | Przyjęcie wydania | Permisywna licencja + zgodny SHA-256 wag |
| `Promuj` | `dev → staging → prod` | `Accuracy ≥ próg` + `ZeroWyciekowACL` + `ZeroBledowJSON` |
| `WycofajProd` | Atomowy rollback | Przywrócenie całej krotki `(model + adapter + prompt)` |
| `ZweryfikujPaczkeOffline` | Instalacja air-gapped | Zgodność SHA-256 wszystkich plików z `manifest.json` |
| `TransportAirGapped` | Brak telemetrii/pobierania | Ruch wyłącznie do `localhost` / `127.0.0.1` / `::1` |

## Podsumowanie

1. Model, adapter LoRA i prompt systemowy trzeba wersjonować jako jedną niezmienną krotkę `WydanieModelu`.
2. Promocja do `staging` i `prod` powinna być technicznie zablokowana bez przejścia bramki ewaluacyjnej, a rollback musi przywracać całą poprzednią krotkę jednym poleceniem.
3. Wdrożenia air-gapped wymagają paczki offline weryfikowanej lokalnie po SHA-256 oraz testowalnej blokady wychodzącego ruchu sieciowego (`TransportAirGapped`).

---

**Poprzednia lekcja:** [1. Integralność wag, rejestr modeli, podpisy i kontrola zależności (SBOM)](01-integralnosci-rejestr-i-zaleznosci.md) · **Następna lekcja:** [3. Bezpieczeństwo formatów (Pickle/Jinja), Offline Red-Teaming, Push-Based Air-Gap i Dioda Danych](03-bezpieczenstwo-formatow-redteam-push-airgap-i-dioda-danych.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
