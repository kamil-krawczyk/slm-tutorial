# Dziennik weryfikacji: Moduł 04, Lekcja 01 — Prompt engineering dla SLM i Thinking Budget

- **Data weryfikacji:** 2026-12-28
- **Plik lekcji:** `04-inzynieria-wyjscia-i-bezpieczenstwo/01-prompting-i-thinking-budget.md`
- **Kod lekcji:** `04-inzynieria-wyjscia-i-bezpieczenstwo/code/01-prompting-i-thinking/`
- **Środowisko:** Apple M4 Pro (48 GiB RAM, macOS 27.3.1), `nix-shell` (`go 1.27.4`, `llama-cpp 1.1.1`), model `Qwen/Qwen3-4B-GGUF:Q4_K_M`

## 1. Testy jednostkowe i test mutacyjny

- `go test -v ./...`: `PASS` (`0.382s` — `TestWyciagnijEtykiete`, `TestWyslijChat`).
- Test mutacyjny: zmiana `if strings.Contains(g, klasa) {` na `if false {` spowodowała porażkę `TestWyciagnijEtykiete` — mutacja zabita.

## 2. Eksperymenty na żywo (`Qwen3-4B-Q4_K_M`, `llama-server`)

- **Eksperyment 1 (6 polskich zgłoszeń):**
  - `Zero-shot (thinking=false)`: trafność `3/6`, czysty format `0/6`, `tok_wyj=384`, czas `5.384s`.
  - `Few-shot (thinking=false)`: trafność `5/6`, czysty format `5/6`, `tok_wyj=26`, czas `890ms` (**6× szybciej niż zero-shot, 36,5× szybciej niż thinking=true**).
  - `Few-shot (thinking=true, 512)`: trafność `4/6`, czysty format `4/6`, `tok_wyj=2486`, czas `32.47s`.
- **Eksperyment 2 (zadanie wieloetapowe `1800`):**
  - Bez `--reasoning-budget`: przy `max_tokens=192` oraz `max_tokens=1024` w `thinking=true` model zużył cały limit w `<think>` (`finish=length`, puste `content`).
  - Z `llama-server --reasoning-budget 256` (`max_tokens=512`, `temperature=0.6`): serwer zamknął blok myślenia przy `think_len=1003` znaków i przeniósł dalszą odpowiedź do `content` (zawierającego wyliczenie `180 * 10 = 1800`).
