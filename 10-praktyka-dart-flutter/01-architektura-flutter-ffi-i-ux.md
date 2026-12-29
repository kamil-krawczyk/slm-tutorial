---
id: "01"
title: "Architektura Flutter + lokalny AI: LAN/localhost, Dart FFI, ONNX/LiteRT i UX (Invisible AI)"
difficulty: "intermediate"
section: "10-praktyka-dart-flutter"
prerequisites:
  - "09-praktyka-go/02-projekt-asystent-onpremise-go.md"
---

# 1. Architektura Flutter + lokalny AI: LAN/localhost, Dart FFI, ONNX/LiteRT i UX (*Invisible AI*)

## Informacje o module

- **Poziom trudności:** intermediate
- **Wymagania wstępne:** [Moduł 9: Praktyka w Go](../09-praktyka-go/README.md), podstawy języka Dart/Flutter oraz zainstalowane Flutter SDK (`3.50.0` / `Dart 3.14.0`).
- **Profile sprzętowe:** oba (NEO 8 GB / mobile jako klient lub on-device, PRO 48 GB jako serwer LAN).
- **Cele nauki:**
  1. Świadomie wybrać między **Architekturą 1 (Flutter + serwer `localhost`/LAN)** a **Architekturą 2 (100% On-Device przez Dart FFI lub ONNX/LiteRT)**.
  2. Zrozumieć zasady **Invisible AI** i niezawodności na urządzeniu klienta: praca poza wątkiem UI (**`Isolate`**), ochrona przed OOM oraz zarządzanie *thermal throttlingiem* na smartfonach.
  3. Zaimplementować w czystym Darcie dwa krytyczne moduły produkcyjne: **auto-detekcję pamięci RAM** (`hardware_detector.dart`) oraz **wznawiane pobieranie plików `.gguf` (`HTTP Range`) z weryfikacją SHA-256 w `Isolate`** (`gguf_downloader.dart`).

---

## Problem: świetny model lokalny nie sprzeda się, jeśli aplikacja zamraża ekran albo gubi 2 GB pobierania przy 94%

Użytkownik aplikacji konsumenckiej lub desktopowej nie obchodzi, czy pod maską stoi `Q4_K_M`, `GQA` ani `Metal`. Użytkownika obchodzą dokładnie trzy rzeczy:
1. Czy aplikacja uruchamia się szybko i działa płynnie (60/120 FPS bez zacinania przewijania podczas pracy AI).
2. Czy nie zawiesi mu 8-gigabajtowego laptopa ani nie zamknie się nagle z powodu braku pamięci (OOM) na telefonie.
3. Czy przy pierwszym uruchomieniu (*first-run onboarding*) pobranie 1,5–2,5 GiB modelu przebiegnie bezboleśnie — a po zamknięciu pokrywy laptopa przy 85% pobierania **wznowi się od 85%**, a nie od zera!

W tej lekcji rozłożymy architekturę Flutter + SLM oraz napiszemy dwa fundamenty każdego produktu offline-first: detektor sprzętu i wznawiany downloader GGUF z weryfikacją SHA-256.

## 1. Flutter + lokalny lub firmowy serwer LAN kontra 100% On-Device (FFI)

We Flutterze masz dwie główne architektury wdrażania modeli językowych — warto wiedzieć, kiedy każda z nich wygrywa:

### Architektura 1: Flutter + lokalny serwer (`localhost` lub sieć firmowa LAN)
Aplikacja Flutter jest lekkim, błyskawicznym interfejsem, który łączy się przez HTTP/SSE (`/v1/chat/completions`) z lokalnym `llama-server` / Ollamą na `127.0.0.1:8080` (np. uruchomionym jako *sidecar* na desktopie) **albo z mocnym komputerem w sieci biurowej LAN** (np. serwer na MacBooku Pro / Mac Studio 48 GB z `Qwen3-14B` obsługuje 10 lekkich laptopów NEO 8 GB i tabletów w biurze!).
- **Kiedy wybrać:** aplikacje desktopowe macOS/Windows/Linux, firmowe aplikacje LAN (B2B), projekty łączące Flutter UI z backendem Go (dokładnie tak zrobimy w **Module 13 — Lokalny Lektor TTS**!).
- **Zaleta:** minimalny rozmiar binarki Fluttera, natychmiastowa aktualizacja silnika inferencji, łatwe debugowanie.

### Architektura 2: 100% On-Device AI (bez żadnego zewnętrznego serwera)
Na smartfonach (iOS / Android) nie uruchomisz osobnego procesu `llama-server` w tle z powodu ograniczeń systemu operacyjnego. Tutaj silnik inferencji osadza się **bezpośrednio w procesie aplikacji**:
- **Dart FFI (`fllama` / `llamadart`):** wywołuje skompilowaną bibliotekę natywną `llama.cpp` bezpośrednio przez `dart:ffi` z akceleracją **Metal** (iOS/macOS), **Vulkan / OpenCL** (Android/Windows) oraz zoptymalizowanym CPU ARM Neon. Jeden i ten sam plik `.gguf` (np. `Bielik-1.5B-Q8_0` albo `Qwen3-1.7B`/`4B`) działa w 100% w trybie samolotowym!
- **ONNX Runtime Mobile / LiteRT (TFLite):** najlepszy wybór na telefony dla modeli małych i stałowymiarowych (embeddingi, klasyfikatory, wykrywanie mowy VAD, STT/TTS) oraz dla wyciśnięcia energooszczędnych akceleratorów **NPU** (Apple Neural Engine / Qualcomm Hexagon), co oszczędza baterię kilkukrotnie lepiej niż GPU.

## 2. Inżynieria UX (*Invisible AI*): `Isolate`, OOM i *thermal throttling*

Najlepsze produkty z lokalnym AI nie każą użytkownikowi wybierać kwantyzacji z listy rozwijanej — stosują zasadę ***Invisible AI*** (inteligencja wbudowana w istniejące akcje: „Streść notatkę”, „Otaguj”, „Znajdź”), wspieraną czterema twardymi zabezpieczeniami:

1. **Wszystko ciężkie poza głównym wątkiem UI (`Isolate.run`).** Dart jest jednowątkowy w obrębie głównego izolatu renderującego klatki UI. Liczenie sumy **SHA-256** dla 2-gigabajtowego pliku `.gguf`, indeksowanie i przeszukiwanie tysięcy notatek albo synchroniczne wywołania FFI `llama.cpp` **muszą** odbywać się w osobnym **`Isolate`**, w przeciwnym razie kursor i animacje staną w miejscu na kilka sekund!
2. **Auto-detekcja pamięci RAM i automatyczny dobór modelu.** Zamiast rzucać użytkownika w błąd OOM (*Out-Of-Memory*), aplikacja przy pierwszym starcie odczytuje dostępną pamięć RAM i dobiera bezpieczny rozmiar modelu oraz okna kontekstowego:
   - **`<= 8–10 GB` RAM (NEO / telefon):** mały model `1.5B` (`Bielik-1.5B`, ~1,6 GiB) i ciasne okno `4 096`,
   - **`16–24 GB` RAM (STANDARD):** `Qwen3-4B-Q4_K_M` (`2,32 GiB`) i okno `8 192`,
   - **`32–48+ GB` RAM (PRO):** `Qwen3-14B-Q4_K_M` (`8,38 GiB`) i okno `16 384`.
3. **Wznawiane pobieranie (`HTTP Range`) + weryfikacja SHA-256 + atomowy `rename`.** Nigdy nie pobieraj 2 GiB wprost na docelową ścieżkę `.gguf`! Zawsze zapisuj do pliku tymczasowego `.gguf.part`, przy wznowieniu wysyłaj nagłówek `Range: bytes=<rozmiar_part>-` (oczekując statusu `206 Partial Content`), po zakończeniu licz **SHA-256 w `Isolate`**, a dopiero po 100% zgodności wykonaj atomowe `rename` na `.gguf`. Jeśli suma się nie zgadza (uszkodzone pobieranie lub atak MITM) — usuń `.part` i zgłoś czytelny błąd!
4. **Ochrona przed OOM i *thermal throttlingiem* na mobile:** na iOS/Android system zabija aplikację przekraczającą limit pamięci bez ostrzeżenia, a po 2–3 minutach ciągłego generowania GPU telefon zwalnia o 40–60% z powodu temperatury. Dlatego w aplikacjach mobilnych: (a) wyładowuj model z RAM po przejściu aplikacji w tło (`AppLifecycleState.paused`), (b) ograniczaj długość jednorazowych generowań (`max_tokens`), (c) na iOS monitoruj stan termiczny (`ProcessInfo.thermalState`) i w razie przegrzania skracaj kontekst lub przełączaj na mniejszy model.

## 3. Auto-detekcja sprzętu w Darcie (`hardware_detector.dart`)

```dart
// plik: prywatny_notatnik_ai/lib/services/hardware_detector.dart
import 'dart:io';

/// Rekomendacja modelu Commercial-Safe (Apache 2.0) dopasowana do pamięci RAM urządzenia.
class ProfilSprzetu {
  const ProfilSprzetu({
    required this.nazwaProfilu,
    required this.pamiecRamGiB,
    required this.rekomendowanyModel,
    required this.plikGguf,
    required this.oknoKontekstowe,
    required this.uzasadnienie,
  });

  final String nazwaProfilu;
  final double pamiecRamGiB;
  final String rekomendowanyModel;
  final String plikGguf;
  final int oknoKontekstowe;
  final String uzasadnienie;
}

/// DobierzProfilNaPodstawieRam mapuje całkowitą pamięć RAM (GiB) na bezpieczny model GGUF.
ProfilSprzetu dobierzProfilNaPodstawieRam(double ramGiB) {
  if (ramGiB < 12.0) {
    return ProfilSprzetu(
      nazwaProfilu: 'NEO (<= 8 GB RAM)',
      pamiecRamGiB: ramGiB,
      rekomendowanyModel: 'speakleash/Bielik-1.5B-v3.0-Instruct-GGUF',
      plikGguf: 'Bielik-1.5B-v3.0-Instruct.Q8_0.gguf',
      oknoKontekstowe: 4096,
      uzasadnienie:
          'Mały budżet pamięci (~1,6 GiB wag + ciasne okno 4k) chroni przed swappingiem i OOM.',
    );
  }
  if (ramGiB < 28.0) {
    return ProfilSprzetu(
      nazwaProfilu: 'STANDARD (16–24 GB RAM)',
      pamiecRamGiB: ramGiB,
      rekomendowanyModel: 'Qwen/Qwen3-4B-GGUF',
      plikGguf: 'Qwen3-4B-Q4_K_M.gguf',
      oknoKontekstowe: 8192,
      uzasadnienie:
          'Optymalny balans szybkości i jakości JSON (2,32 GiB wag + okno 8k).',
    );
  }
  return ProfilSprzetu(
    nazwaProfilu: 'PRO (32–48+ GB RAM)',
    pamiecRamGiB: ramGiB,
    rekomendowanyModel: 'Qwen/Qwen3-14B-GGUF',
    plikGguf: 'Qwen3-14B-Q4_K_M.gguf',
    oknoKontekstowe: 16384,
    uzasadnienie:
        'Duża pamięć zunifikowana pozwala uruchomić model 14B (8,38 GiB) z szerokim kontekstem 16k.',
  );
}

/// WykryjPamiecRamGiB odczytuje całkowitą pamięć RAM na macOS i Linux bez zewnętrznych pluginów.
Future<double> wykryjPamiecRamGiB() async {
  try {
    if (Platform.isMacOS) {
      final wynik = await Process.run('sysctl', ['-n', 'hw.memsize']);
      if (wynik.exitCode == 0) {
        final bajty = int.tryParse(wynik.stdout.toString().trim());
        if (bajty != null && bajty > 0) {
          return bajty / (1024 * 1024 * 1024);
        }
      }
    } else if (Platform.isLinux) {
      final plik = File('/proc/meminfo');
      if (await plik.exists()) {
        final linie = await plik.readAsLines();
        for (final l in linie) {
          if (l.startsWith('MemTotal:')) {
            final czesci = l.split(RegExp(r'\s+'));
            if (czesci.length >= 2) {
              final kib = int.tryParse(czesci[1]);
              if (kib != null && kib > 0) {
                return kib / (1024 * 1024);
              }
            }
          }
        }
      }
    }
  } on ProcessException {
    // W środowiskach z ograniczonym sandboxem zwracamy bezpieczny profil bazowy 8 GB.
    return 8.0;
  } on FileSystemException {
    return 8.0;
  }
  return 8.0;
}
```

## 4. Wznawiane pobieranie GGUF z weryfikacją SHA-256 w `Isolate` (`gguf_downloader.dart`)

```dart
// plik: prywatny_notatnik_ai/lib/services/gguf_downloader.dart
import 'dart:async';
import 'dart:io';
import 'dart:isolate';

import 'package:crypto/crypto.dart';

/// Stan postępu pobierania pliku GGUF raportowany do interfejsu Fluttera.
class PostepPobierania {
  const PostepPobierania({
    required this.pobraneBajty,
    required this.calkowiteBajty,
    required this.wznowiono,
  });

  final int pobraneBajty;
  final int calkowiteBajty;
  final bool wznowiono;

  double get ulamek =>
      calkowiteBajty > 0 ? (pobraneBajty / calkowiteBajty).clamp(0.0, 1.0) : 0.0;
}

/// PoliczSha256Pliku liczy sumę SHA-256 w osobnym Isolate, nie blokując animacji 60/120 FPS.
Future<String> policzSha256Pliku(String sciezkaPliku) {
  return Isolate.run(() async {
    final strumien = File(sciezkaPliku).openRead();
    final digest = await sha256.bind(strumien).first;
    return digest.toString();
  });
}

/// PobierzGgufZeWznowieniem pobiera plik z obsługą nagłówka HTTP Range (resume)
/// do pliku tymczasowego `.part`, a po weryfikacji SHA-256 przenosi go atomowo na docelową ścieżkę.
Future<File> pobierzGgufZeWznowieniem({
  required Uri url,
  required String sciezkaDocelowa,
  required String oczekiwaneSha256,
  void Function(PostepPobierania)? naPostep,
}) async {
  final plikCzesciowy = File('$sciezkaDocelowa.part');
  await plikCzesciowy.parent.create(recursive: true);

  var istniejaceBajty = 0;
  if (await plikCzesciowy.exists()) {
    istniejaceBajty = await plikCzesciowy.length();
  }

  final klient = HttpClient();
  try {
    final req = await klient.getUrl(url);
    if (istniejaceBajty > 0) {
      req.headers.set(HttpHeaders.rangeHeader, 'bytes=$istniejaceBajty-');
    }
    final resp = await req.close();

    var wznowiono = false;
    var trybZapisu = FileMode.write;
    var offsetStart = 0;
    var calkowityRozmiar = resp.contentLength;

    if (resp.statusCode == HttpStatus.partialContent && istniejaceBajty > 0) {
      wznowiono = true;
      trybZapisu = FileMode.append;
      offsetStart = istniejaceBajty;
      if (resp.contentLength >= 0) {
        calkowityRozmiar = istniejaceBajty + resp.contentLength;
      }
    } else if (resp.statusCode == HttpStatus.ok) {
      offsetStart = 0;
    } else {
      throw HttpException(
        'Serwer zwrócił nieoczekiwany status HTTP ${resp.statusCode}',
        uri: url,
      );
    }

    var pobrane = offsetStart;
    final zapis = plikCzesciowy.openWrite(mode: trybZapisu);
    try {
      await for (final porcja in resp) {
        zapis.add(porcja);
        pobrane += porcja.length;
        naPostep?.call(
          PostepPobierania(
            pobraneBajty: pobrane,
            calkowiteBajty: calkowityRozmiar,
            wznowiono: wznowiono,
          ),
        );
      }
      await zapis.flush();
    } finally {
      await zapis.close();
    }
  } finally {
    klient.close(force: true);
  }

  final obliczone = await policzSha256Pliku(plikCzesciowy.path);
  if (obliczone.toLowerCase() != oczekiwaneSha256.toLowerCase()) {
    await plikCzesciowy.delete();
    throw FormatException(
      'Niezgodna suma SHA-256! Oczekiwano $oczekiwaneSha256, otrzymano $obliczone',
    );
  }

  final docelowy = File(sciezkaDocelowa);
  if (await docelowy.exists()) {
    await docelowy.delete();
  }
  return plikCzesciowy.rename(sciezkaDocelowa);
}
```

> **Uwaga dla `Flutter 3.50.0` (2026):** w tej wersji SDK pakiet `package:flutter/material.dart` został oznaczony jako *deprecated* na rzecz dedykowanego pakietu **`package:material_ui/material_ui.dart`** (`material_ui: ^1.1.0` w `pubspec.yaml`), a testy korzystające z prawdziwego `HttpServer` warto trzymać oddzielnie od `testWidgets` (ponieważ `TestWidgetsFlutterBinding` domyślnie blokuje połączenia HTTP statusem `400`).

## Ćwiczenia

1. **Test odrzucenia uszkodzonego pliku SHA-256.** W `test/services_test.dart` dopisz przypadek testowy, w którym podajesz błędne `oczekiwaneSha256: '0000...'`, i sprawdź przez `expect(..., throwsFormatException)`, że downloader rzuca `FormatException` **oraz** usuwa uszkodzony plik `.part` z dysku.
2. **Obsługa statusu `416 Range Not Satisfiable`.** Co się stanie w `pobierzGgufZeWznowieniem`, jeśli plik `.part` ma już dokładnie 100% bajtów (bo aplikację zamknięto w ułamku sekundy tuż przed `rename`), a serwer na nagłówek `Range: bytes=N-` odpowie kodem `416`? Jak poprawnie obsłużyć ten przypadek brzegowy?
3. **Dobór architektury dla 2 produktów Flutter.** Zdecyduj (*LAN/localhost* czy *On-Device FFI / ONNX*) dla: *(a)* mobilnego dyktafonu z notatkami dla lekarzy działającego w trybie samolotowym na iOS i Androidzie, *(b)* desktopowego panelu dla 15-osobowego biura rachunkowego z jednym serwerem Mac Studio 48 GB w szafie.

<details><summary>Rozwiązania referencyjne</summary>

1. **Test błędnego SHA-256:** wywołanie `await expectLater(pobierzGgufZeWznowieniem(..., oczekiwaneSha256: '0' * 64), throwsFormatException);` oraz `expect(await File('$docelowy.part').exists(), isFalse);` gwarantuje, że uszkodzone wagi nigdy nie trafią do silnika `llama.cpp`.
2. **Przypadek `416` (100% już na dysku):** gdy `resp.statusCode == HttpStatus.requestedRangeNotSatisfiable` i `istniejaceBajty > 0`, zamiast rzucać wyjątek od razu przeskakuj do etapu weryfikacji `policzSha256Pliku(plikCzesciowy.path)` — jeśli suma się zgadza, wykonuj atomowe `rename`; jeśli nie, usuń `.part` i zacznij czysto od bajtu `0`.
3. **Dobór architektury:** *(a)* **100% On-Device** (`whisper.cpp` / `fllama` przez Dart FFI w osobnym `Isolate`, wyładowywane po `AppLifecycleState.paused`), *(b)* **Flutter + serwer LAN** (`llama-server` na Mac Studio z `Qwen3-14B` + worker pool w Go z Modułu 9).

</details>

## Ściągawka

| Zasada Flutter + SLM | Implementacja w Darcie |
|---|---|
| Nie zamrażaj UI 60/120 FPS | `Isolate.run(...)` dla SHA-256, wyszukiwania i FFI |
| Auto-detekcja RAM | `sysctl -n hw.memsize` (macOS) / `/proc/meminfo` (Linux) → profil NEO/PRO |
| Bezpieczne pobieranie 2 GiB+ | Plik `.part` + `Range: bytes=N-` (`206`) + SHA-256 + atomowy `rename` |
| Ochrona przed OOM na mobile | Zwalnianie modelu przy `AppLifecycleState.paused`, limit kontekstu `4k` |

## Podsumowanie

1. Wybór architektury we Flutterze zależy od platformy i sieci: na desktopie i w biurze wygrywa **lokalny/LAN `llama-server`**, a na telefonach w trybie samolotowym **Dart FFI (`fllama` / `llamadart`)** oraz **ONNX Runtime Mobile / LiteRT**.
2. Dwa zweryfikowane testami moduły — `hardware_detector.dart` (auto-detekcja RAM) i `gguf_downloader.dart` (wznawianie HTTP `Range` + SHA-256 w `Isolate`) — chronią użytkownika przed OOM i utratą pobierania.
3. W **Lekcji 2** połączymy je z klientem strumieniującym SSE (`slm_client.dart`) i pełnym interfejsem **„Prywatnego Notatnika AI”**.

<!-- nawigacja -->

---

**Poprzednia lekcja:** [Moduł 9, Lekcja 2: Projekt końcowy Go](../09-praktyka-go/02-projekt-asystent-onpremise-go.md) · **Następna lekcja:** [2. Projekt końcowy (Flutter): aplikacja „Prywatny Notatnik AI”](02-projekt-prywatny-notatnik-flutter.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
