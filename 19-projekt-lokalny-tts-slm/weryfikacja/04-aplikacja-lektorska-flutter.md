# Log weryfikacji — Moduł 19, Lekcja 4 (`04-aplikacja-lektorska-flutter.md`)

- **Data weryfikacji:** 2026-12-28
- **Środowisko:** Apple M4 Pro (48 GiB), macOS 27.3.1, `Flutter 3.50.0`, `Dart 3.14.0`, `material_ui ^1.1.0`
- **Kod:** `19-projekt-lokalny-tts-slm/code/04-lokalny_lektor_flutter/`

## 1. Analiza statyczna, testy automatyczne i test mutacyjny

- `flutter analyze`: **`No issues found!`** (0.7s).
- `flutter test`: **`2/2 All tests passed!`**:
  - `test/tts_client_test.dart`: pełny test sieciowy HTTP przeciwko prawdziwemu `HttpServer` (streaming NDJSON `/v1/audio/stream`, dekodowanie `wav_base64`, flaga `z_cache`, eksport WAV przez `/v1/audio/speech` i weryfikacja rozmiaru pliku na dysku).
  - `test/widget_test.dart`: renderowanie okna `EkranLektora` (`1280×900`) z przyciskami `Czytaj`, `Pauza`, `Stop`, `Eksportuj WAV` oraz wstrzykniętą atrapą `OdtwarzaczAudio`.
- **Test mutacyjny:** zamiana klucza JSON `'z_cache'` na `'z_cache_BROKEN'` w `lib/services/tts_client.dart` została natychmiast wykryta przez `flutter test test/tts_client_test.dart` (`MUTATION KILLED OK`), po czym mutację cofnięto i potwierdzono PASS.

## 2. Weryfikacja GUI i odsłuchu na żywo (potwierdzona przez użytkownika)

- **2026-12-29 (`flutter run -d macos` + serwer Go `:8090` + `tts_worker.py` `:8091`):** użytkownik potwierdził pełne działanie aplikacji — czytanie na żywo z podświetlaniem aktywnego zdania, trafienia `CACHE`, przyciski **Pauza / Wznów / Stop** oraz **Eksportuj WAV**.
- Uzupełniono `macos/Runner/{DebugProfile,Release}.entitlements` o `com.apple.security.network.client = true` oraz `com.apple.security.app-sandbox = false` (dla połączeń do `127.0.0.1:8090` i systemowego `afplay`).
