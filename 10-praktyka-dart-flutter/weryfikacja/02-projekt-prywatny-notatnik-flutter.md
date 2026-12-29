# Dziennik weryfikacji: Moduł 10, Lekcja 02 — Projekt końcowy (Flutter: Prywatny Notatnik AI)

- **Data weryfikacji:** 2026-12-28
- **Plik lekcji:** `10-praktyka-dart-flutter/02-projekt-prywatny-notatnik-flutter.md`
- **Kod lekcji:** `10-praktyka-dart-flutter/code/prywatny_notatnik_ai/`
- **Środowisko:** Apple M4 Pro (48 GiB RAM, macOS 27.3.1), `Flutter 3.50.0`, `Dart 3.14.0`, `llama-cpp 1.1.1`, model `Qwen/Qwen3-4B-GGUF:Q4_K_M`

## 1. Analiza statyczna i testy Flutter

- `flutter analyze`: `No issues found! (1.3s)`.
- `flutter test`: **`4/4 All tests passed!`** (`services_test.dart`: auto-detekcja RAM, wznawianie HTTP `Range` + SHA-256 w `Isolate`, parser SSE + JSON Schema; `widget_test.dart`: renderowanie paska sprzętu, dodawanie notatki offline).

## 2. Test integracyjny na żywo przeciw `llama-server` (`Qwen3-4B-Q4_K_M`)

- `wykryjPamiecRamGiB()` → `48.0 GiB` → `PRO (32–48+ GB RAM) | Qwen3-14B-Q4_K_M.gguf (ctx=16384)`.
- `SlmClient.analizujNotatke(...)` → poprawne polskie streszczenie i 4 tagi `[AI, rozwoj, przetwarzanie, Flutter]`.

## 3. Weryfikacja wizualna GUI (potwierdzona przez użytkownika)

- **2026-12-29 (`flutter run -d macos` + `Qwen3-4B` na `:8080`):** użytkownik potwierdził poprawne działanie okna aplikacji (auto-detekcja RAM PRO, dodanie i analiza notatki z tagami i streszczeniem, wyszukiwanie).
- Przy okazji uzupełniono w `macos/Runner/{DebugProfile,Release}.entitlements` `com.apple.security.network.client = true` oraz `com.apple.security.app-sandbox = false` (dla `sysctl` i `localhost`).
