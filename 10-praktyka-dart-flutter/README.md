# Moduł 10: Praktyka w Dart i Flutter — aplikacje desktopowe i mobilne offline-first

Celem tego modułu jest budowa wieloplatformowej aplikacji desktopowej i mobilnej we **Flutterze** z lokalnym AI: płynnym UI 60/120 FPS (ciężka praca w **`Isolate`**), automatycznym doborem modelu do RAM użytkownika, wznawianym pobieraniem GGUF z weryfikacją **SHA-256** oraz gotowym projektem **„Prywatny Notatnik AI”**.

## Wymagania wstępne i środowisko

- Ukończenie [Modułu 9: Praktyka w Go](../09-praktyka-go/README.md) (lub Modułu 5) oraz zainstalowane **Flutter SDK** (`3.50.0` / `Dart 3.14.0`, zweryfikowane na macOS ARM64).
- Środowisko narzędzi deklaruje [shell.nix](shell.nix) (`llama-cpp 1.1.1`, `jq`, `curl` + dostęp do systemowego `flutter` / `dart`).

Wejście do środowiska modułu (z katalogu `10-praktyka-dart-flutter/`):

```console
nix-shell
```

## Spis lekcji

| Nr | Lekcja | Kod | Dziennik weryfikacji |
|---:|---|---|---|
| 1 | [1. Architektura Flutter + lokalny AI: LAN/localhost, Dart FFI, ONNX/LiteRT i UX (*Invisible AI*)](01-architektura-flutter-ffi-i-ux.md) | `code/prywatny_notatnik_ai/lib/services/` | [weryfikacja/01-architektura-flutter-ffi-i-ux.md](weryfikacja/01-architektura-flutter-ffi-i-ux.md) |
| 2 | [2. Projekt końcowy (Flutter): aplikacja „Prywatny Notatnik AI” offline-first](02-projekt-prywatny-notatnik-flutter.md) | `code/prywatny_notatnik_ai/` | [weryfikacja/02-projekt-prywatny-notatnik-flutter.md](weryfikacja/02-projekt-prywatny-notatnik-flutter.md) |

## Zakres modułu

| Zagadnienie | Lekcja i sekcja |
|---|---|
| Architektura 1: Flutter + lokalny/LAN serwer (`llama-server` / Ollama) i strumieniowanie SSE | [01-architektura-flutter-ffi-i-ux.md — sekcja 1](01-architektura-flutter-ffi-i-ux.md#1-flutter--lokalny-lub-firmowy-serwer-lan-kontra-100-on-device-ffi) |
| Architektura 2: 100% On-Device przez Dart FFI (`fllama` / `llamadart`) oraz ONNX Runtime Mobile / LiteRT | [01-architektura-flutter-ffi-i-ux.md — sekcja 1](01-architektura-flutter-ffi-i-ux.md#1-flutter--lokalny-lub-firmowy-serwer-lan-kontra-100-on-device-ffi) |
| Inżynieria UX (*Invisible AI*): `Isolate`, auto-detekcja RAM, wznawiane pobieranie GGUF + SHA-256, OOM i *thermal throttling* | [01-architektura-flutter-ffi-i-ux.md — sekcje 2–4](01-architektura-flutter-ffi-i-ux.md#2-inżynieria-ux-invisible-ai-isolate-oom-i-thermal-throttling) |
| Projekt końcowy: aplikacja „Prywatny Notatnik AI” (auto-detekcja, tagowanie, streszczanie, wyszukiwanie offline) | [02-projekt-prywatny-notatnik-flutter.md — sekcje 1–3](02-projekt-prywatny-notatnik-flutter.md#1-klient-slm-sse--json-schema-i-wyszukiwanie-w-isolate-slm_clientdart) |
