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
