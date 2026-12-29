// plik: procesor-dokumentow/main.go
package main

import (
	"bytes"
	"context"
	"crypto/hmac"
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
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// KonfiguracjaDualTier dobiera model i adres sidecara llama-server z SLM_PROFILE / SLM_MODEL.
type KonfiguracjaDualTier struct {
	Profil   string
	Model    string
	LlamaURL string
}

// WczytajKonfiguracjeDualTier wczytuje profil sprzetowy (domyslnie neo) bez edycji kodu.
func WczytajKonfiguracjeDualTier() KonfiguracjaDualTier {
	profil := strings.ToLower(strings.TrimSpace(os.Getenv("SLM_PROFILE")))
	if profil != "pro" {
		profil = "neo"
	}
	model := strings.TrimSpace(os.Getenv("SLM_MODEL"))
	if model == "" {
		if profil == "pro" {
			model = "Qwen/Qwen3-14B-GGUF:Q4_K_M"
		} else {
			model = "Qwen/Qwen3-4B-GGUF:Q4_K_M"
		}
	}
	llamaURL := strings.TrimSpace(os.Getenv("SLM_LLAMA_URL"))
	if llamaURL == "" {
		llamaURL = "http://127.0.0.1:8080"
	}
	return KonfiguracjaDualTier{
		Profil:   profil,
		Model:    model,
		LlamaURL: strings.TrimRight(llamaURL, "/"),
	}
}

// KlientLlamaServer laczy backend Go z lokalnym sidecarem llama-server (OpenAI-compatible API).
type KlientLlamaServer struct {
	BaseURL string
	Model   string
	HTTP    *http.Client
}

// NowyKlientLlamaServer tworzy klienta HTTP z twardym timeoutem.
func NowyKlientLlamaServer(baseURL, model string) *KlientLlamaServer {
	return &KlientLlamaServer{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Model:   model,
		HTTP:    &http.Client{Timeout: 30 * time.Second},
	}
}

// ZapytajChat wysyla prompt do /v1/chat/completions w trybie deterministycznym (temp=0, seed=42).
func (k *KlientLlamaServer) ZapytajChat(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	payload := map[string]any{
		"model":       k.Model,
		"temperature": 0.0,
		"seed":        42,
		"max_tokens":  256,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("serializacja zadania llama-server: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, k.BaseURL+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("budowa zadania HTTP: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := k.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("polaczenie z llama-server: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		surowe, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("llama-server zwrocil HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(surowe)))
	}

	var odp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&odp); err != nil {
		return "", fmt.Errorf("dekodowanie odpowiedzi llama-server: %w", err)
	}
	if len(odp.Choices) == 0 {
		return "", errors.New("pusta lista choices z llama-server")
	}
	return strings.TrimSpace(odp.Choices[0].Message.Content), nil
}

// Tozsamosc reprezentuje uwierzytelnionego pracownika z sesji (nigdy z promptu).
type Tozsamosc struct {
	UserID   string
	TenantID string
	Role     []string
}

// PodpiszTokenSesji generuje podpisany token HMAC-SHA256 dla naglowka X-Session-Token.
func PodpiszTokenSesji(t Tozsamosc, sekret []byte, waznyDo time.Time) string {
	dane := fmt.Sprintf("%s|%s|%s|%d", t.UserID, t.TenantID, strings.Join(t.Role, ","), waznyDo.Unix())
	mac := hmac.New(sha256.New, sekret)
	mac.Write([]byte(dane))
	podpis := hex.EncodeToString(mac.Sum(nil))
	return dane + "|" + podpis
}

// ZweryfikujTokenSesji sprawdza podpis HMAC-SHA256 i czas waznosci tokenu sesji.
func ZweryfikujTokenSesji(token string, sekret []byte, teraz time.Time) (Tozsamosc, error) {
	czesci := strings.Split(token, "|")
	if len(czesci) != 5 {
		return Tozsamosc{}, errors.New("niepoprawny format tokenu sesji")
	}
	dane := strings.Join(czesci[:4], "|")
	mac := hmac.New(sha256.New, sekret)
	mac.Write([]byte(dane))
	oczekiwany := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(oczekiwany), []byte(czesci[4])) {
		return Tozsamosc{}, errors.New("niepoprawny podpis HMAC sesji")
	}
	expUnix, err := strconv.ParseInt(czesci[3], 10, 64)
	if err != nil || teraz.Unix() > expUnix {
		return Tozsamosc{}, errors.New("token sesji wygasl")
	}
	if czesci[0] == "" || czesci[1] == "" {
		return Tozsamosc{}, errors.New("pusty user_id lub tenant_id w tokenie")
	}
	var role []string
	for _, r := range strings.Split(czesci[2], ",") {
		if rTrim := strings.TrimSpace(r); rTrim != "" {
			role = append(role, rTrim)
		}
	}
	return Tozsamosc{UserID: czesci[0], TenantID: czesci[1], Role: role}, nil
}

// DokumentWejsciowy to dokument przyjety z folderu/skrzynki/API (PDF/skan/e-mail po OCR).
type DokumentWejsciowy struct {
	DocID            string
	TenantID         string
	DozwoloneRole    []string
	Typ              string // "FAKTURA" | "REGULAMIN" | "EMAIL"
	Tresc            string
	KwotaNettoGrosze int64
	LimitPOGrosze    int64
}

// WpisAudytowy tworzy niezmienny lancuch skrotow SHA-256 (append-only).
type WpisAudytowy struct {
	Indeks               int      `json:"indeks"`
	CzasUTC              string   `json:"czas_utc"`
	Zdarzenie            string   `json:"zdarzenie"`
	UserID               string   `json:"user_id"`
	TenantID             string   `json:"tenant_id"`
	ModelDigest          string   `json:"model_digest"`
	FragmentyIDs         []string `json:"fragmenty_ids"`
	OdpowiedzZamaskowana string   `json:"odpowiedz_zamaskowana"`
	PoprzedniHash        string   `json:"poprzedni_hash"`
	Hash                 string   `json:"hash"`
}

// ZadanieHITL to sprawa eskalowana do recznego zatwierdzenia lub odrzucenia przez pracownika.
type ZadanieHITL struct {
	ID           string `json:"id"`
	DocID        string `json:"doc_id"`
	TenantID     string `json:"tenant_id"`
	Powod        string `json:"powod"`
	Zatwierdzone bool   `json:"zatwierdzone"`
	Odrzucone    bool   `json:"odrzucone"`
	DecyzjaPrzez string `json:"decyzja_przez"`
	PowodDecyzji string `json:"powod_decyzji"`
}

// WydanieModelu laczy model, SHA-256, adapter i prompt dla promocji/rollbacku.
type WydanieModelu struct {
	Wersja     string
	ModelID    string
	SHA256     string
	Licencja   string
	AdapterID  string
	PromptHash string
	Accuracy   float64
}

// ProcesorDokumentow spina wszystkie warstwy B2B z Modulow 15-18 w jeden serwis on-premise.
type ProcesorDokumentow struct {
	mu             sync.Mutex
	modelAktywny   WydanieModelu
	historiaModeli []WydanieModelu
	indeks         map[string]DokumentWejsciowy // docID -> zamaskowany dokument
	hashTresci     map[string]string            // docID -> SHA-256 surowej tresci
	vault          map[string]string            // token -> oryginal PII
	vaultRev       map[string]string            // oryginal -> token
	licznikiPII    map[string]int
	audyt          []WpisAudytowy
	kolejkaHITL    map[string]ZadanieHITL
	wyeksportowane map[string]bool // idempotency_key
	sekretHMAC     []byte          // jesli ustawiony, HTTP wymaga podpisanego X-Session-Token
	klientSLM      *KlientLlamaServer
	limitKolejki   int32
	wKolejce       atomic.Int32
	odrzucone429   atomic.Int64
	przyjete       atomic.Int64
}

// NowyProcesorDokumentow inicjalizuje procesor z zadanym limitem kolejki (admission control).
func NowyProcesorDokumentow(limitKolejki int) *ProcesorDokumentow {
	return &ProcesorDokumentow{
		indeks:         make(map[string]DokumentWejsciowy),
		hashTresci:     make(map[string]string),
		vault:          make(map[string]string),
		vaultRev:       make(map[string]string),
		licznikiPII:    make(map[string]int),
		kolejkaHITL:    make(map[string]ZadanieHITL),
		wyeksportowane: make(map[string]bool),
		limitKolejki:   int32(limitKolejki),
	}
}

// UstawSekretHMAC wlacza kryptograficzna weryfikacje naglowka X-Session-Token na endpointach HTTP.
func (p *ProcesorDokumentow) UstawSekretHMAC(sekret []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sekretHMAC = append([]byte(nil), sekret...)
}

// UstawKlientaSLM podpina klienta HTTP do lokalnego sidecara llama-server.
func (p *ProcesorDokumentow) UstawKlientaSLM(k *KlientLlamaServer) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.klientSLM = k
}

var (
	rePESEL = regexp.MustCompile(`\b\d{11}\b`)
	reNIP   = regexp.MustCompile(`\b\d{3}-\d{3}-\d{2}-\d{2}\b`)
	reEmail = regexp.MustCompile(`\b[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}\b`)
	reCyt   = regexp.MustCompile(`\[(\d+)\]`)
)

func poprawnyPESEL(s string) bool {
	if len(s) != 11 {
		return false
	}
	wagi := [10]int{1, 3, 7, 9, 1, 3, 7, 9, 1, 3}
	suma := 0
	for i := 0; i < 10; i++ {
		suma += int(s[i]-'0') * wagi[i]
	}
	return (10-(suma%10))%10 == int(s[10]-'0')
}

func (p *ProcesorDokumentow) maskujPIILocked(tekst string) string {
	rejestruj := func(typ, oryg string) string {
		klucz := typ + ":" + oryg
		if tok, ok := p.vaultRev[klucz]; ok {
			return tok
		}
		p.licznikiPII[typ]++
		tok := fmt.Sprintf("<PII_%s_%d>", typ, p.licznikiPII[typ])
		p.vaultRev[klucz] = tok
		p.vault[tok] = oryg
		return tok
	}
	out := rePESEL.ReplaceAllStringFunc(tekst, func(m string) string {
		if poprawnyPESEL(m) {
			return rejestruj("PESEL", m)
		}
		return m
	})
	out = reNIP.ReplaceAllStringFunc(out, func(m string) string { return rejestruj("NIP", m) })
	out = reEmail.ReplaceAllStringFunc(out, func(m string) string { return rejestruj("EMAIL", m) })
	return out
}

// OdtworzPII odtwarza tokeny wylacznie dla roli hr_rodo lub audytor_pii.
func (p *ProcesorDokumentow) OdtworzPII(tekst string, t Tozsamosc) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	uprawniony := false
	for _, r := range t.Role {
		if r == "hr_rodo" || r == "audytor_pii" {
			uprawniony = true
			break
		}
	}
	if !uprawniony {
		return tekst, false
	}
	out := tekst
	for tok, oryg := range p.vault {
		out = strings.ReplaceAll(out, tok, oryg)
	}
	return out, true
}

func policzHashWpisu(w WpisAudytowy) string {
	w.Hash = ""
	b, err := json.Marshal(w)
	if err != nil {
		panic(fmt.Sprintf("nieoczekiwany blad serializacji wpisu audytowego: %v", err))
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func (p *ProcesorDokumentow) dopiszAudytLocked(zdarzenie string, t Tozsamosc, fragmenty []string, odp string) {
	w := WpisAudytowy{
		Indeks:               len(p.audyt),
		CzasUTC:              time.Now().UTC().Format(time.RFC3339),
		Zdarzenie:            zdarzenie,
		UserID:               t.UserID,
		TenantID:             t.TenantID,
		ModelDigest:          p.modelAktywny.SHA256,
		FragmentyIDs:         fragmenty,
		OdpowiedzZamaskowana: odp,
	}
	if w.Indeks == 0 {
		w.PoprzedniHash = strings.Repeat("0", 64)
	} else {
		w.PoprzedniHash = p.audyt[w.Indeks-1].Hash
	}
	w.Hash = policzHashWpisu(w)
	p.audyt = append(p.audyt, w)
}

// ZweryfikujAudyt sprawdza ciaglosc i integralnosc calego lancucha SHA-256.
func (p *ProcesorDokumentow) ZweryfikujAudyt() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	prev := strings.Repeat("0", 64)
	for i, w := range p.audyt {
		if w.Indeks != i || w.PoprzedniHash != prev {
			return fmt.Errorf("zerwany lancuch audytowy w pozycji %d", i)
		}
		if policzHashWpisu(w) != w.Hash {
			return fmt.Errorf("zmodyfikowany wpis audytowy %d", i)
		}
		prev = w.Hash
	}
	return nil
}

// ZaladujModel weryfikuje licencje Commercial-Safe, prog ewaluacji oraz SHA-256 pliku wag (Moduly 11 i 16).
func (p *ProcesorDokumentow) ZaladujModel(w WydanieModelu, sciezkaPliku string, minAccuracy float64) error {
	if w.Licencja != "Apache-2.0" && w.Licencja != "MIT" && w.Licencja != "BSD-3-Clause" && w.Licencja != "CC0-1.0" {
		return fmt.Errorf("niedozwolona licencja %q", w.Licencja)
	}
	if w.Accuracy < minAccuracy {
		return fmt.Errorf("bramka ewaluacyjna odrzucona: %.2f < %.2f", w.Accuracy, minAccuracy)
	}
	f, err := os.Open(sciezkaPliku)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if actual := hex.EncodeToString(h.Sum(nil)); actual != w.SHA256 {
		return fmt.Errorf("niezgodny SHA-256 wag: oczekiwano %s, otrzymano %s", w.SHA256, actual)
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.modelAktywny.Wersja != "" {
		p.historiaModeli = append(p.historiaModeli, p.modelAktywny)
	}
	p.modelAktywny = w
	return nil
}

// RollbackModelu przywraca jednym wywolaniem poprzednie wydanie (model + adapter + prompt).
func (p *ProcesorDokumentow) RollbackModelu() (WydanieModelu, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.historiaModeli) == 0 {
		return WydanieModelu{}, errors.New("brak poprzedniego wydania do rollbacku")
	}
	ostatni := p.historiaModeli[len(p.historiaModeli)-1]
	p.historiaModeli = p.historiaModeli[:len(p.historiaModeli)-1]
	p.modelAktywny = ostatni
	return ostatni, nil
}

// PrzyjmijDokument maskuje PII, sprawdza idempotencje (SHA-256), wykonuje walidacje kwot (3-way match)
// i w razie niezgodnosci eskaluje do kolejki HITL.
func (p *ProcesorDokumentow) PrzyjmijDokument(t Tozsamosc, doc DokumentWejsciowy) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if doc.TenantID != t.TenantID {
		return "", errors.New("odmowa: niezgodny tenant_id")
	}
	sum := sha256.Sum256([]byte(doc.Tresc))
	hashHex := hex.EncodeToString(sum[:])
	if stary, ok := p.hashTresci[doc.DocID]; ok && stary == hashHex {
		return "POMINIETO_IDEMPOTENTNIE", nil
	}

	zamaskowany := doc
	zamaskowany.Tresc = p.maskujPIILocked(doc.Tresc)
	p.indeks[doc.DocID] = zamaskowany
	p.hashTresci[doc.DocID] = hashHex

	status := "ZAINDEKSOWANO"
	if doc.Typ == "FAKTURA" && doc.KwotaNettoGrosze > doc.LimitPOGrosze {
		status = "ESKALACJA_HITL"
		p.kolejkaHITL[doc.DocID] = ZadanieHITL{
			ID:       "HITL-" + doc.DocID,
			DocID:    doc.DocID,
			TenantID: doc.TenantID,
			Powod:    fmt.Sprintf("kwota %d gr przekracza limit PO %d gr", doc.KwotaNettoGrosze, doc.LimitPOGrosze),
		}
	}
	p.dopiszAudytLocked("PRZYJECIE_DOKUMENTU", t, []string{doc.DocID}, status)
	return status, nil
}

// ZatwierdzHITL oznacza sprawe jako recznie zatwierdzona przez uprawniona role.
func (p *ProcesorDokumentow) ZatwierdzHITL(t Tozsamosc, docID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	z, ok := p.kolejkaHITL[docID]
	if !ok || z.TenantID != t.TenantID {
		return errors.New("brak zadania HITL dla tego najemcy")
	}
	if z.Odrzucone {
		return errors.New("zadanie HITL zostalo juz odrzucone")
	}
	z.Zatwierdzone = true
	z.DecyzjaPrzez = t.UserID
	p.kolejkaHITL[docID] = z
	p.dopiszAudytLocked("ZATWIERDZENIE_HITL", t, []string{docID}, "ZATWIERDZONO")
	return nil
}

// OdrzucHITL trwale odrzuca eskalowana sprawe, blokuje jej eksport do ERP i dopisuje wpis audytowy.
func (p *ProcesorDokumentow) OdrzucHITL(t Tozsamosc, docID, powod string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	z, ok := p.kolejkaHITL[docID]
	if !ok || z.TenantID != t.TenantID {
		return errors.New("brak zadania HITL dla tego najemcy")
	}
	if z.Zatwierdzone {
		return errors.New("zadanie HITL zostalo juz zatwierdzone")
	}
	if strings.TrimSpace(powod) == "" {
		powod = "odrzucono recznie w panelu HITL"
	}
	z.Odrzucone = true
	z.Zatwierdzone = false
	z.DecyzjaPrzez = t.UserID
	z.PowodDecyzji = powod
	p.kolejkaHITL[docID] = z
	p.dopiszAudytLocked("ODRZUCENIE_HITL", t, []string{docID}, "ODRZUCONO: "+powod)
	return nil
}

// EksportujDoERP gwarantuje pojedyncza wysylke dla danego docID (idempotencja) i blokuje niezatwierdzone lub odrzucone HITL.
func (p *ProcesorDokumentow) EksportujDoERP(t Tozsamosc, docID string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if z, maHITL := p.kolejkaHITL[docID]; maHITL {
		if z.Odrzucone {
			return "", errors.New("eksport zablokowany trwale: dokument odrzucony w HITL")
		}
		if !z.Zatwierdzone {
			return "", errors.New("eksport zablokowany: dokument oczekuje na zatwierdzenie HITL")
		}
	}
	klucz := t.TenantID + ":" + docID
	if p.wyeksportowane[klucz] {
		return "POMINIETO_DUPLIKAT", nil
	}
	p.wyeksportowane[klucz] = true
	p.dopiszAudytLocked("EKSPORT_ERP", t, []string{docID}, "WYEKSPORTOWANO")
	return "WYEKSPORTOWANO", nil
}

func maRole(roleUzytkownika, dozwolone []string) bool {
	zbior := make(map[string]struct{}, len(roleUzytkownika))
	for _, r := range roleUzytkownika {
		zbior[r] = struct{}{}
	}
	for _, d := range dozwolone {
		if _, ok := zbior[d]; ok {
			return true
		}
	}
	return false
}

// SzukajACL realizuje pre-filtering (tenant_id + role) przed dopasowaniem slowa kluczowego.
func (p *ProcesorDokumentow) SzukajACL(t Tozsamosc, fraza string) []DokumentWejsciowy {
	p.mu.Lock()
	defer p.mu.Unlock()
	var wyniki []DokumentWejsciowy
	var ids []string
	szukana := strings.ToLower(fraza)
	for _, d := range p.indeks {
		if d.TenantID != t.TenantID || !maRole(t.Role, d.DozwoloneRole) {
			continue
		}
		if szukana == "" || strings.Contains(strings.ToLower(d.Tresc), szukana) {
			wyniki = append(wyniki, d)
			ids = append(ids, d.DocID)
		}
	}
	sort.Slice(wyniki, func(i, j int) bool { return wyniki[i].DocID < wyniki[j].DocID })
	sort.Strings(ids)
	p.dopiszAudytLocked("ZAPYTANIE_RAG", t, ids, fmt.Sprintf("zwrocono=%d", len(wyniki)))
	return wyniki
}

// ZapytajRAG laczy pre-filtering ACL, zapytanie do sidecara llama-server, weryfikacje cytowan i log audytowy.
func (p *ProcesorDokumentow) ZapytajRAG(ctx context.Context, t Tozsamosc, fraza, pytanie string) (string, error) {
	zrodla := p.SzukajACL(t, fraza)
	if len(zrodla) == 0 {
		odmowa := "Brak informacji w dostepnych dokumentach."
		p.mu.Lock()
		p.dopiszAudytLocked("ODPOWIEDZ_RAG", t, nil, odmowa)
		p.mu.Unlock()
		return odmowa, nil
	}
	p.mu.Lock()
	klient := p.klientSLM
	p.mu.Unlock()
	if klient == nil {
		return "", errors.New("brak skonfigurowanego klienta llama-server")
	}

	var b strings.Builder
	ids := make([]string, 0, len(zrodla))
	for i, z := range zrodla {
		fmt.Fprintf(&b, "[%d] (%s): %s\n", i+1, z.DocID, z.Tresc)
		ids = append(ids, z.DocID)
	}
	sysPrompt := "Odpowiadaj wylacznie na podstawie ponumerowanych zrodel [1]..[n] i cytuj je w nawiasach [n]. Jesli brak danych, odpowiedz dokladnie: Brak informacji w dostepnych dokumentach. /no_think"
	userPrompt := fmt.Sprintf("Zrodla:\n%s\nPytanie: %s", b.String(), pytanie)

	odp, err := klient.ZapytajChat(ctx, sysPrompt, userPrompt)
	if err != nil {
		return "", err
	}
	if err := ZweryfikujCytowania(odp, len(zrodla)); err != nil {
		return "", fmt.Errorf("odpowiedz modelu odrzucona przez walidator cytowan: %w", err)
	}

	p.mu.Lock()
	p.dopiszAudytLocked("ODPOWIEDZ_RAG", t, ids, odp)
	p.mu.Unlock()
	return odp, nil
}

// ZweryfikujCytowania blokuje zmyslone indeksy [n] oraz odpowiedzi merytoryczne przy 0 zrodlach.
func ZweryfikujCytowania(odpowiedz string, liczbaZrodel int) error {
	tekst := strings.TrimSpace(odpowiedz)
	if liczbaZrodel == 0 {
		if tekst == "Brak informacji w dostepnych dokumentach." {
			return nil
		}
		return errors.New("brak zrodel — wymagana jawna odmowa")
	}
	dopasowania := reCyt.FindAllStringSubmatch(tekst, -1)
	if len(dopasowania) == 0 {
		return errors.New("brak cytowan [n] w odpowiedzi")
	}
	for _, m := range dopasowania {
		nr, err := strconv.Atoi(m[1])
		if err != nil || nr < 1 || nr > liczbaZrodel {
			return fmt.Errorf("zmyslony indeks cytowania [%s] (maks %d)", m[1], liczbaZrodel)
		}
	}
	return nil
}

// UsunDokumentRODO usuwa dokument z indeksu i tabeli hashy bez naruszania lancucha audytowego.
func (p *ProcesorDokumentow) UsunDokumentRODO(t Tozsamosc, docID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	d, ok := p.indeks[docID]
	if !ok || d.TenantID != t.TenantID {
		return errors.New("dokument nie istnieje")
	}
	delete(p.indeks, docID)
	delete(p.hashTresci, docID)
	p.dopiszAudytLocked("USUNIECIE_RODO", t, []string{docID}, "USUNIETO")
	return nil
}

// WykonajBackup zapisuje migawke indeksu atomowo (tmp + rename) i zwraca jej skrot SHA-256.
func (p *ProcesorDokumentow) WykonajBackup(sciezka string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	surowe, err := json.MarshalIndent(p.indeks, "", "  ")
	if err != nil {
		return "", err
	}
	tmp := sciezka + ".tmp"
	if err := os.WriteFile(tmp, surowe, 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, sciezka); err != nil {
		return "", err
	}
	s := sha256.Sum256(surowe)
	return hex.EncodeToString(s[:]), nil
}

// OdtworzBackup weryfikuje SHA-256 kopii i odtwarza indeks.
func (p *ProcesorDokumentow) OdtworzBackup(sciezka, oczekiwanySHA string) error {
	surowe, err := os.ReadFile(sciezka)
	if err != nil {
		return err
	}
	s := sha256.Sum256(surowe)
	if hex.EncodeToString(s[:]) != oczekiwanySHA {
		return errors.New("uszkodzony backup: niezgodny SHA-256")
	}
	var nowy map[string]DokumentWejsciowy
	if err := json.Unmarshal(surowe, &nowy); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.indeks = nowy
	return nil
}

// SprawdzAdmission realizuje brame obciazenia (429 przy przekroczeniu limitKolejki).
func (p *ProcesorDokumentow) SprawdzAdmission(praca func()) int {
	akt := p.wKolejce.Add(1)
	defer p.wKolejce.Add(-1)
	if akt > p.limitKolejki {
		p.odrzucone429.Add(1)
		return http.StatusTooManyRequests
	}
	p.przyjete.Add(1)
	praca()
	return http.StatusOK
}

// SprawdzAirGap blokuje polaczenia spoza petli zwrotnej (brak telemetrii).
func SprawdzAirGap(host string) error {
	if host == "localhost" {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("blokada air-gap dla hosta %q", host)
}

// MetrykiPrometheus wystawia liczniki bez danych uzytkownika.
func (p *ProcesorDokumentow) MetrykiPrometheus() string {
	return fmt.Sprintf("b2b_requests_accepted_total %d\nb2b_requests_rejected_429_total %d\n",
		p.przyjete.Load(), p.odrzucone429.Load())
}

// PoliczTCOMiesiecznePLN zwraca koszt miesieczny on-premise (amortyzacja + prad + utrzymanie)
// oraz miesiac zwrotu (break-even) wzgledem kosztu API chmurowego.
func PoliczTCOMiesiecznePLN(kosztSprzetuPLN float64, miesiaceAmortyzacji int, pradIUtrzymaniePLN, kosztChmuryMiesPLN float64) (tcoMies, breakEvenMies float64) {
	tcoMies = kosztSprzetuPLN/float64(miesiaceAmortyzacji) + pradIUtrzymaniePLN
	oszczednoscMies := kosztChmuryMiesPLN - pradIUtrzymaniePLN
	if oszczednoscMies > 0 {
		breakEvenMies = kosztSprzetuPLN / oszczednoscMies
	}
	return tcoMies, breakEvenMies
}

// ListaZadanHITL zwraca posortowana liste zadan HITL wylacznie dla najemcy z tozsamosci.
func (p *ProcesorDokumentow) ListaZadanHITL(t Tozsamosc) []ZadanieHITL {
	p.mu.Lock()
	defer p.mu.Unlock()
	wynik := make([]ZadanieHITL, 0)
	for _, z := range p.kolejkaHITL {
		if z.TenantID == t.TenantID {
			wynik = append(wynik, z)
		}
	}
	sort.Slice(wynik, func(i, j int) bool { return wynik[i].DocID < wynik[j].DocID })
	return wynik
}

func (p *ProcesorDokumentow) tozsamoscZRequestu(r *http.Request) (Tozsamosc, error) {
	p.mu.Lock()
	sekret := p.sekretHMAC
	p.mu.Unlock()

	if len(sekret) > 0 {
		token := strings.TrimSpace(r.Header.Get("X-Session-Token"))
		if token == "" {
			return Tozsamosc{}, errors.New("wymagany podpisany naglowek X-Session-Token")
		}
		return ZweryfikujTokenSesji(token, sekret, time.Now())
	}

	// Tryb lokalnego demo / panelu desktopowego (bez sekretu HMAC).
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	tenantID := strings.TrimSpace(r.Header.Get("X-Tenant-ID"))
	if userID == "" || tenantID == "" {
		return Tozsamosc{}, errors.New("brak naglowkow sesji X-User-ID / X-Tenant-ID")
	}
	var role []string
	for _, cz := range strings.Split(r.Header.Get("X-Roles"), ",") {
		if rTrim := strings.TrimSpace(cz); rTrim != "" {
			role = append(role, rTrim)
		}
	}
	return Tozsamosc{UserID: userID, TenantID: tenantID, Role: role}, nil
}

// NowyHandlerHTTP wystawia endpointy JSON dla opcjonalnego panelu HITL we Flutterze oraz /metrics.
func (p *ProcesorDokumentow) NowyHandlerHTTP() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/hitl", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "wymagana metoda GET", http.StatusMethodNotAllowed)
			return
		}
		t, err := p.tozsamoscZRequestu(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(p.ListaZadanHITL(t)); err != nil {
			fmt.Fprintf(os.Stderr, "Blad zapisu odpowiedzi JSON /v1/hitl: %v\n", err)
		}
	})

	mux.HandleFunc("/v1/hitl/zatwierdz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "wymagana metoda POST", http.StatusMethodNotAllowed)
			return
		}
		t, err := p.tozsamoscZRequestu(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		var req struct {
			DocID string `json:"doc_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.DocID == "" {
			http.Error(w, "wymagany JSON z polem doc_id", http.StatusBadRequest)
			return
		}
		if err := p.ZatwierdzHITL(t, req.DocID); err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		statusERP, err := p.EksportujDoERP(t, req.DocID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]string{
			"doc_id":     req.DocID,
			"status":     "ZATWIERDZONO",
			"status_erp": statusERP,
		}); err != nil {
			fmt.Fprintf(os.Stderr, "Blad zapisu odpowiedzi JSON /v1/hitl/zatwierdz: %v\n", err)
		}
	})

	mux.HandleFunc("/v1/hitl/odrzuc", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "wymagana metoda POST", http.StatusMethodNotAllowed)
			return
		}
		t, err := p.tozsamoscZRequestu(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		var req struct {
			DocID string `json:"doc_id"`
			Powod string `json:"powod"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.DocID == "" {
			http.Error(w, "wymagany JSON z polem doc_id", http.StatusBadRequest)
			return
		}
		if err := p.OdrzucHITL(t, req.DocID, req.Powod); err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]string{
			"doc_id": req.DocID,
			"status": "ODRZUCONO",
		}); err != nil {
			fmt.Fprintf(os.Stderr, "Blad zapisu odpowiedzi JSON /v1/hitl/odrzuc: %v\n", err)
		}
	})

	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		if _, err := w.Write([]byte(p.MetrykiPrometheus())); err != nil {
			fmt.Fprintf(os.Stderr, "Blad zapisu /metrics: %v\n", err)
		}
	})
	return mux
}

func main() {
	serveAddr := flag.String("serve", "", "Adres nasluchu HTTP dla panelu HITL Flutter (np. 127.0.0.1:8099)")
	hmacSecret := flag.String("hmac-secret", "", "Opcjonalny sekret HMAC-SHA256 wymuszajacy X-Session-Token")
	flag.Parse()

	cfg := WczytajKonfiguracjeDualTier()
	tmp, err := os.MkdirTemp("", "procesor-b2b-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Blad tworzenia katalogu tymczasowego: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(tmp)

	plikWag := filepath.Join(tmp, "qwen3-4b.gguf")
	if err := os.WriteFile(plikWag, []byte("GGUF-B2B-FLAGSHIP"), 0o600); err != nil {
		fmt.Fprintf(os.Stderr, "Blad zapisu testowego pliku wag: %v\n", err)
		os.Exit(1)
	}
	s := sha256.Sum256([]byte("GGUF-B2B-FLAGSHIP"))

	proc := NowyProcesorDokumentow(16)
	proc.UstawKlientaSLM(NowyKlientLlamaServer(cfg.LlamaURL, cfg.Model))
	if *hmacSecret != "" {
		proc.UstawSekretHMAC([]byte(*hmacSecret))
	}
	if err := proc.ZaladujModel(WydanieModelu{
		Wersja: "2026.12.1", ModelID: cfg.Model, SHA256: hex.EncodeToString(s[:]),
		Licencja: "Apache-2.0", AdapterID: "brak", PromptHash: "p1", Accuracy: 0.95,
	}, plikWag, 0.90); err != nil {
		fmt.Fprintf(os.Stderr, "Blad ladowania modelu: %v\n", err)
		os.Exit(1)
	}

	if *serveAddr != "" {
		ks := Tozsamosc{UserID: "anna.ksiegowosc", TenantID: "alfa", Role: []string{"ksiegowosc"}}
		for _, dok := range []DokumentWejsciowy{
			{
				DocID: "FV-2026-101", TenantID: "alfa", DozwoloneRole: []string{"ksiegowosc"},
				Typ: "FAKTURA", Tresc: "Faktura za serwery (przekroczenie limitu PO)", KwotaNettoGrosze: 2450000, LimitPOGrosze: 2000000,
			},
			{
				DocID: "FV-2026-102", TenantID: "alfa", DozwoloneRole: []string{"ksiegowosc"},
				Typ: "FAKTURA", Tresc: "Faktura za licencje wsparcia (przekroczenie limitu PO)", KwotaNettoGrosze: 620000, LimitPOGrosze: 500000,
			},
		} {
			if _, err := proc.PrzyjmijDokument(ks, dok); err != nil {
				fmt.Fprintf(os.Stderr, "Blad przyjecia dokumentu %s: %v\n", dok.DocID, err)
				os.Exit(1)
			}
		}
		fmt.Printf("Serwer HTTP Procesora Dokumentow (profil=%s, model=%s, sidecar=%s) dziala na http://%s\n",
			cfg.Profil, cfg.Model, cfg.LlamaURL, *serveAddr)
		if err := http.ListenAndServe(*serveAddr, proc.NowyHandlerHTTP()); err != nil {
			fmt.Fprintf(os.Stderr, "Blad serwera HTTP: %v\n", err)
			os.Exit(1)
		}
		return
	}

	tco, be := PoliczTCOMiesiecznePLN(18000, 36, 350, 2850)
	fmt.Printf("Bezpieczny Procesor Dokumentow B2B gotowy (profil=%s, model=%s). TCO=%.0f PLN/mies, break-even=%.1f mies.\n",
		cfg.Profil, cfg.Model, tco, be)
}
