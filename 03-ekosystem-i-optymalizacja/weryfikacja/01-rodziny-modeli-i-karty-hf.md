# Dziennik weryfikacji: Moduł 03, Lekcja 01 — Rodziny modeli open-weight, licencje Commercial-Safe i karty Hugging Face

- **Data weryfikacji:** 2026-12-28
- **Plik lekcji:** `03-ekosystem-i-optymalizacja/01-rodziny-modeli-i-karty-hf.md`
- **Kod lekcji:** `03-ekosystem-i-optymalizacja/code/01-audyt-hf/`
- **Środowisko:** Apple M4 Pro (48 GiB RAM, macOS 27.3.1, `darwin/arm64`), `nix-shell` (`go 1.27.4`, `nixpkgs 27.05pre-git`)

## 1. Testy jednostkowe i uruchomienie na żywo (API Hugging Face)

Polecenie (w `03-ekosystem-i-optymalizacja/code/01-audyt-hf`):

```console
go test -v ./... && go run .
```

Wynik (kod wyjścia `0`):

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

## 2. Weryfikacja licencji pozostałych rodzin w API Hugging Face

Sprawdzone przez `https://huggingface.co/api/models/<repo>` (2026-12-28):
- `Qwen/Qwen3.5-4B`, `Qwen/Qwen3.5-9B`: `apache-2.0`
- `microsoft/phi-4`: `mit`
- `mistralai/Ministral-3-3B-Instruct-2512`, `mistralai/Ministral-3-8B-Instruct-2512`: `apache-2.0`
- `ibm-granite/granite-4.0-micro`, `ibm-granite/granite-4.2-3b`, `ibm-granite/granite-4.2-8b`, `ibm-granite/granite-4.0-h-tiny`: `apache-2.0`
- `allenai/OLMo-2-1124-7B-Instruct`: `apache-2.0`
- `speakleash/Bielik-4.5B-v3.0-Instruct-GGUF`, `speakleash/Bielik-11B-v3.2-Instruct-GGUF`: `apache-2.0`

## 3. Weryfikacja trybu myślenia (`enable_thinking`) na `Qwen3-4B-Q4_K_M`

- `enable_thinking: false` (zadanie `K2` Go slice): 462 tokeny, błędna odpowiedź `22`.
- `enable_thinking: true`, `max_tokens: 512`: `1 436` znaków w `reasoning_content`, odpowiedź ucięta przed wygenerowaniem pola `content` (potwierdzenie ryzyka zbyt niskiego budżetu tokenów).

## 4. Test mutacyjny

W kopii tymczasowej zmieniono `if DozwoloneLicencje[lic] {` na `if true {`:
- `TestOcenRepozytorium` zakończył się błędem (`FAIL: licencja llama3.2 nie powinna być oznaczona jako Commercial-Safe`) — mutacja wykryta i zabita.

## 5. Weryfikacja spójności

- Zostanie potwierdzona globalnie przez `python3 narzedzia/sprawdz_lekcje.py` na końcu Modułu 3.
