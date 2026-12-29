# Dziennik weryfikacji: Moduł 10, Lekcja 01 — Architektura Flutter, auto-detekcja RAM i downloader GGUF

- **Data weryfikacji:** 2026-12-28
- **Plik lekcji:** `10-praktyka-dart-flutter/01-architektura-flutter-ffi-i-ux.md`
- **Kod lekcji:** `10-praktyka-dart-flutter/code/prywatny_notatnik_ai/lib/services/{hardware_detector,gguf_downloader}.dart`
- **Środowisko:** Apple M4 Pro (48 GiB RAM, macOS 27.3.1), `Flutter 3.50.0`, `Dart 3.14.0`, `crypto 3.0.8`

## 1. Analiza statyczna, testy i test mutacyjny

- `flutter analyze`: **`No issues found!`** (zweryfikowano wymaganie `package:material_ui/material_ui.dart` w Flutter 3.50.0).
- `flutter test test/services_test.dart`: `3/3 PASS` (auto-detekcja 8/16/48 GB, wznawianie HTTP `Range: bytes=10-` → `206 Partial Content` + weryfikacja SHA-256 w `Isolate`, parser SSE + JSON Schema).
- Test mutacyjny: zmiana `wznowiono = true;` na `wznowiono = false;` w `gguf_downloader.dart` spowodowała porażkę testu — mutacja zabita.
