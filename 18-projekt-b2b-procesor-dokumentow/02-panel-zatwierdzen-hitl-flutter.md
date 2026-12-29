---
id: slm-19-02
title: Panel zatwierdzeń HITL we Flutterze podpięty do backendu Go
difficulty: Zaawansowany
section: Faza B2B — Projekt flagowy
prerequisites:
  - 01-bezpieczny-procesor-dokumentow-on-premise.md
  - ../10-praktyka-dart-flutter/01-architektura-flutter-ffi-i-ux.md
---

# 2. Panel zatwierdzeń HITL we Flutterze podpięty do backendu Go

## Informacje o module

- **Poziom trudności:** Zaawansowany.
- **Wymagania wstępne:** [Lekcja 1: Bezpieczny Procesor Dokumentów On-Premise](01-bezpieczny-procesor-dokumentow-on-premise.md) oraz [Moduł 10: Praktyka w Dart i Flutter](../10-praktyka-dart-flutter/README.md). Nie potrzebujesz żadnych zewnętrznych paczek z `pub.dev` — panel korzysta wyłącznie z wbudowanego `dart:io` (`HttpClient`) i Material 3, dzięki czemu działa również w środowiskach *air-gapped*.
- **Cele nauki:** Po tej lekcji potrafisz:
  1. Wystawić w backendzie Go bezpieczne endpointy `GET /v1/hitl`, `POST /v1/hitl/zatwierdz` oraz `POST /v1/hitl/odrzuc` z izolacją najemców (`403 Forbidden` dla obcego `tenant_id`).
  2. Zbudować lekki panel zatwierdzeń **HITL** we Flutterze (`code/panel_hitl_flutter/`), który wyświetla eskalowane faktury, pozwala je zatwierdzić (z idempotentnym eksportem do ERP) lub trwale odrzucić (z blokadą eksportu i wpisem audytowym).
  3. Przetestować interfejs widget testami (`flutter test`) bez uruchamiania żywego serwera, dzięki abstrakcji `KlientHITL`.

---

W [Lekcji 1](01-bezpieczny-procesor-dokumentow-on-premise.md) zbudowaliśmy cały silnik procesora dokumentów w Go. W codziennej pracy działu księgowości lub compliance pracownik nie będzie jednak wpisywał poleceń `curl` w terminalu — potrzebuje prostego, czytelnego panelu okienkowego, w którym widzi listę zatrzymanych spraw, powód eskalacji (np. *„kwota 2 450 000 gr przekracza limit PO 2 000 000 gr”*) oraz przyciski decyzji: **„Odrzuć”** i **„Zatwierdź i wyślij do ERP”**.

## 1. Kontrakt HTTP między Flutterem a backendem Go

Backend Go (`code/procesor-dokumentow/main.go`) uruchomiony z flagą `-serve 127.0.0.1:8099` wystawia cztery endpointy:
- `GET /v1/hitl` — zwraca posortowaną listę JSON zadań HITL **wyłącznie dla najemcy** z nagłówków sesji (`X-User-ID`, `X-Tenant-ID`, `X-Roles`; przy włączonej fladze `-hmac-secret` wymagany jest kryptograficznie podpisany `X-Session-Token` z [Lekcji 1](01-bezpieczny-procesor-dokumentow-on-premise.md) i [Modułu 13](../13-bezpieczenstwo-wiedzy-firmowej/01-acl-rbac-prefiltering-i-middleware.md)).
- `POST /v1/hitl/zatwierdz` — przyjmuje `{"doc_id": "FV-2026-101"}`, weryfikuje najemcę (`403 Forbidden`, jeśli inny najemca próbuje zatwierdzić cudzą fakturę), zapisuje ślad w logu audytowym SHA-256 i wywołuje idempotentny `EksportujDoERP`.
- `POST /v1/hitl/odrzuc` — przyjmuje `{"doc_id": "FV-2026-102", "powod": "..."}`, weryfikuje najemcę (`403 Forbidden` dla obcego), trwale blokuje eksport tej faktury do ERP (oraz jej późniejsze zatwierdzenie) i dopisuje zdarzenie `ODRZUCENIE_HITL` do łańcucha audytowego SHA-256.
- `GET /metrics` — zwraca metryki Prometheus bez żadnych danych osobowych.

## 2. Dlaczego zero zewnętrznych zależności w `pubspec.yaml` ma znaczenie w B2B

W typowym projekcie mobilnym dodanie dziesięciu paczek z `pub.dev` (`dio`, `riverpod`, `freezed`, `json_serializable`) przyspiesza start, ale w środowisku korporacyjnym *air-gapped* każda zewnętrzna paczka musi przejść przegląd licencyjny, skan podatności i trafić do lokalnego lustra artefaktów (Moduł 14). Nasz panel HITL ma w `pubspec.yaml` wyłącznie `flutter` ze standardowego SDK i korzysta z wbudowanego `dart:io` (`HttpClient`) oraz `dart:convert`.

Takie podejście daje trzy praktyczne korzyści:
1. **Powtarzalne budowanie offline:** aplikację zbudujesz na odciętym od sieci serwerze budującym bez pobierania zewnętrznych bibliotek HTTP.
2. **Jawny kontrakt błędów sieciowych:** w metodach `pobierzZadania`, `zatwierdz` i `odrzuc` każda odpowiedź spoza `HTTP 200` (w tym `401 Unauthorized` lub `403 Forbidden`) jest zamieniana na czytelny komunikat wyświetlany na pasku stanu w oknie, zamiast cichego wyciszenia wyjątku.
3. **Błyskawiczne testy widgetów:** interfejs `KlientHITL` oddziela warstwę UI od gniazd TCP. W `test/widget_test.dart` wstrzykujemy lekki `_MockKlientHITL`, który w ułamku sekundy weryfikuje trzy krytyczne scenariusze: zatwierdzenie faktury i zmianę statusu na ekranie, trwałe odrzucenie faktury oraz wyświetlenie czytelnego ostrzeżenia przy braku połączenia z serwerem Go.

> **Pułapka:** Przyciski zatwierdzania i odrzucania w panelu księgowym muszą być blokowane natychmiast po pierwszym kliknięciu (albo po zmianie stanu na `zatwierdzone` / `odrzucone`). Mimo że backend Go gwarantuje idempotencję eksportu do ERP, podwójne kliknięcie bez blokady w UI wywołałoby zbędny błąd `403`/`400` i zdezorientowało użytkownika.

> **W produkcji:** W sieci firmowej nigdy nie łącz panelu desktopowego z backendem Go po czystym HTTP przez otwarty LAN. Uruchamiaj panel albo na tej samej maszynie przez `127.0.0.1`, albo za firmowym reverse proxy (Nginx / Caddy / Envoy) terminującym TLS z wzajemnym uwierzytelnianiem certyfikatów (mTLS) i wstrzykującym podpisany nagłówek `X-Session-Token`.

## 3. Kompletny kod panelu Fluttera i testy widgetów

Aby panel był w pełni testowalny automatycznie, oddzieliliśmy warstwę sieciową interfejsem `KlientHITL`. W produkcji używamy `HttpKlientHITL` (czysty `dart:io`), a w `test/widget_test.dart` podstawiamy `_MockKlientHITL` sprawdzający zarówno ścieżkę zatwierdzenia, jak i bezpieczną obsługę błędu braku połączenia z serwerem Go.

<details>
<summary>Pełny kod: <code>panel_hitl_flutter/pubspec.yaml</code>, <code>lib/main.dart</code> i <code>test/widget_test.dart</code></summary>

```yaml
# plik: panel_hitl_flutter/pubspec.yaml
name: panel_hitl_flutter
description: "Opcjonalny panel zatwierdzeń HITL (Human-in-the-Loop) dla Bezpiecznego Procesora Dokumentów On-Premise."
publish_to: 'none'
version: 1.0.0+1

environment:
  sdk: ^3.14.0

dependencies:
  flutter:
    sdk: flutter

dev_dependencies:
  flutter_test:
    sdk: flutter

flutter:
  uses-material-design: true
```

```dart
// plik: panel_hitl_flutter/lib/main.dart
import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';

/// Model pojedynczego zadania HITL zwracanego przez GET /v1/hitl serwera Go.
class ZadanieHITL {
  final String id;
  final String docId;
  final String tenantId;
  final String powod;
  final bool zatwierdzone;
  final bool odrzucone;
  final String decyzjaPrzez;
  final String powodDecyzji;

  const ZadanieHITL({
    required this.id,
    required this.docId,
    required this.tenantId,
    required this.powod,
    required this.zatwierdzone,
    this.odrzucone = false,
    required this.decyzjaPrzez,
    this.powodDecyzji = '',
  });

  factory ZadanieHITL.fromJson(Map<String, dynamic> json) {
    return ZadanieHITL(
      id: (json['id'] ?? '') as String,
      docId: (json['doc_id'] ?? '') as String,
      tenantId: (json['tenant_id'] ?? '') as String,
      powod: (json['powod'] ?? '') as String,
      zatwierdzone: (json['zatwierdzone'] ?? false) as bool,
      odrzucone: (json['odrzucone'] ?? false) as bool,
      decyzjaPrzez: (json['decyzja_przez'] ?? '') as String,
      powodDecyzji: (json['powod_decyzji'] ?? '') as String,
    );
  }
}

/// Kontrakt komunikacji z lokalnym serwerem Go (latwy do mockowania w widget testach).
abstract class KlientHITL {
  Future<List<ZadanieHITL>> pobierzZadania();
  Future<String> zatwierdzZadanie(String docId);
  Future<void> odrzucZadanie(String docId, String powod);
}

/// Klient HTTP wykorzystujacy wylacznie wbudowany dart:io HttpClient (zero zewnetrznych zaleznosci).
class HttpKlientHITL implements KlientHITL {
  final String baseUrl;
  final String userId;
  final String tenantId;
  final String roles;

  HttpKlientHITL({
    this.baseUrl = 'http://127.0.0.1:8099',
    this.userId = 'anna.ksiegowosc',
    this.tenantId = 'alfa',
    this.roles = 'ksiegowosc',
  });

  @override
  Future<List<ZadanieHITL>> pobierzZadania() async {
    final klient = HttpClient();
    try {
      final req = await klient.getUrl(Uri.parse('$baseUrl/v1/hitl'));
      req.headers.set('X-User-ID', userId);
      req.headers.set('X-Tenant-ID', tenantId);
      req.headers.set('X-Roles', roles);
      final resp = await req.close();
      final body = await resp.transform(utf8.decoder).join();
      if (resp.statusCode != HttpStatus.ok) {
        throw HttpException('Błąd serwera (${resp.statusCode}): $body');
      }
      final lista = jsonDecode(body) as List<dynamic>;
      return lista
          .map((e) => ZadanieHITL.fromJson(e as Map<String, dynamic>))
          .toList();
    } finally {
      klient.close();
    }
  }

  @override
  Future<String> zatwierdzZadanie(String docId) async {
    final klient = HttpClient();
    try {
      final req = await klient.postUrl(Uri.parse('$baseUrl/v1/hitl/zatwierdz'));
      req.headers.contentType = ContentType.json;
      req.headers.set('X-User-ID', userId);
      req.headers.set('X-Tenant-ID', tenantId);
      req.headers.set('X-Roles', roles);
      req.write(jsonEncode({'doc_id': docId}));
      final resp = await req.close();
      final body = await resp.transform(utf8.decoder).join();
      if (resp.statusCode != HttpStatus.ok) {
        throw HttpException('Odmowa zatwierdzenia (${resp.statusCode}): $body');
      }
      final mapa = jsonDecode(body) as Map<String, dynamic>;
      return (mapa['status_erp'] ?? 'OK') as String;
    } finally {
      klient.close();
    }
  }

  @override
  Future<void> odrzucZadanie(String docId, String powod) async {
    final klient = HttpClient();
    try {
      final req = await klient.postUrl(Uri.parse('$baseUrl/v1/hitl/odrzuc'));
      req.headers.contentType = ContentType.json;
      req.headers.set('X-User-ID', userId);
      req.headers.set('X-Tenant-ID', tenantId);
      req.headers.set('X-Roles', roles);
      req.write(jsonEncode({'doc_id': docId, 'powod': powod}));
      final resp = await req.close();
      final body = await resp.transform(utf8.decoder).join();
      if (resp.statusCode != HttpStatus.ok) {
        throw HttpException('Odmowa odrzucenia (${resp.statusCode}): $body');
      }
    } finally {
      klient.close();
    }
  }
}

void main() {
  runApp(PanelHITLApp(klient: HttpKlientHITL()));
}

class PanelHITLApp extends StatelessWidget {
  final KlientHITL klient;

  const PanelHITLApp({super.key, required this.klient});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Panel Zatwierdzeń HITL (On-Premise)',
      theme: ThemeData(colorSchemeSeed: Colors.indigo, useMaterial3: true),
      home: EkranZatwierdzenHITL(klient: klient),
    );
  }
}

class EkranZatwierdzenHITL extends StatefulWidget {
  final KlientHITL klient;

  const EkranZatwierdzenHITL({super.key, required this.klient});

  @override
  State<EkranZatwierdzenHITL> createState() => _EkranZatwierdzenHITLState();
}

class _EkranZatwierdzenHITLState extends State<EkranZatwierdzenHITL> {
  List<ZadanieHITL> _zadania = const [];
  bool _ladowanie = true;
  String? _komunikat;
  String? _blad;

  @override
  void initState() {
    super.initState();
    _odswiez();
  }

  Future<void> _odswiez() async {
    setState(() {
      _ladowanie = true;
      _blad = null;
    });
    try {
      final pobrane = await widget.klient.pobierzZadania();
      if (!mounted) return;
      setState(() {
        _zadania = pobrane;
        _ladowanie = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _blad = 'Nie udało się połączyć z lokalnym backendem Go: $e';
        _ladowanie = false;
      });
    }
  }

  Future<void> _zatwierdz(String docId) async {
    setState(() {
      _blad = null;
      _komunikat = null;
    });
    try {
      final statusErp = await widget.klient.zatwierdzZadanie(docId);
      if (!mounted) return;
      setState(() {
        _komunikat = 'Zatwierdzono $docId (ERP: $statusErp).';
      });
      await _odswiez();
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _blad = 'Błąd zatwierdzania $docId: $e';
      });
    }
  }

  Future<void> _odrzuc(String docId) async {
    setState(() {
      _blad = null;
      _komunikat = null;
    });
    try {
      await widget.klient.odrzucZadanie(docId, 'odrzucono ręcznie w panelu HITL');
      if (!mounted) return;
      setState(() {
        _komunikat = 'Odrzucono $docId (eksport do ERP zablokowany).';
      });
      await _odswiez();
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _blad = 'Błąd odrzucania $docId: $e';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: const Text('Panel Zatwierdzeń HITL (On-Premise)'),
        actions: [
          IconButton(
            tooltip: 'Odśwież kolejkę',
            onPressed: _odswiez,
            icon: const Icon(Icons.refresh),
          ),
        ],
      ),
      body: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (_komunikat != null)
              Card(
                color: Colors.green.shade50,
                child: Padding(
                  padding: const EdgeInsets.all(12),
                  child: Text(_komunikat!),
                ),
              ),
            if (_blad != null)
              Card(
                color: Colors.red.shade50,
                child: Padding(
                  padding: const EdgeInsets.all(12),
                  child: Text(_blad!),
                ),
              ),
            const SizedBox(height: 8),
            Expanded(
              child: _ladowanie
                  ? const Center(child: CircularProgressIndicator())
                  : _zadania.isEmpty
                      ? const Center(child: Text('Brak zadań oczekujących w kolejce HITL.'))
                      : ListView.separated(
                          itemCount: _zadania.length,
                          separatorBuilder: (_, __) => const SizedBox(height: 8),
                          itemBuilder: (context, index) {
                            final z = _zadania[index];
                            return Card(
                              child: ListTile(
                                title: Text('${z.docId} (najemca: ${z.tenantId})'),
                                subtitle: Text(
                                  z.odrzucone && z.powodDecyzji.isNotEmpty
                                      ? '${z.powod}\nPowód odrzucenia: ${z.powodDecyzji}'
                                      : z.powod,
                                ),
                                trailing: z.zatwierdzone
                                    ? Chip(label: Text('Zatwierdzone (${z.decyzjaPrzez})'))
                                    : z.odrzucone
                                        ? Chip(
                                            backgroundColor: Colors.red.shade50,
                                            label: Text('Odrzucone (${z.decyzjaPrzez})'),
                                          )
                                        : Row(
                                            mainAxisSize: MainAxisSize.min,
                                            children: [
                                              OutlinedButton(
                                                onPressed: () => _odrzuc(z.docId),
                                                child: const Text('Odrzuć'),
                                              ),
                                              const SizedBox(width: 8),
                                              FilledButton(
                                                onPressed: () => _zatwierdz(z.docId),
                                                child: const Text('Zatwierdź i wyślij do ERP'),
                                              ),
                                            ],
                                          ),
                              ),
                            );
                          },
                        ),
            ),
          ],
        ),
      ),
    );
  }
}
```

```dart
// plik: panel_hitl_flutter/test/widget_test.dart
import 'package:flutter_test/flutter_test.dart';
import 'package:panel_hitl_flutter/main.dart';

class _MockKlientHITL implements KlientHITL {
  final List<ZadanieHITL> _lista;
  final bool rzucBlad;

  _MockKlientHITL(this._lista, {this.rzucBlad = false});

  @override
  Future<List<ZadanieHITL>> pobierzZadania() async {
    if (rzucBlad) {
      throw Exception('Connection refused');
    }
    return List<ZadanieHITL>.from(_lista);
  }

  @override
  Future<String> zatwierdzZadanie(String docId) async {
    final idx = _lista.indexWhere((z) => z.docId == docId);
    if (idx != -1) {
      final stary = _lista[idx];
      _lista[idx] = ZadanieHITL(
        id: stary.id,
        docId: stary.docId,
        tenantId: stary.tenantId,
        powod: stary.powod,
        zatwierdzone: true,
        decyzjaPrzez: 'anna.ksiegowosc',
      );
    }
    return 'WYEKSPORTOWANO';
  }

  @override
  Future<void> odrzucZadanie(String docId, String powod) async {
    final idx = _lista.indexWhere((z) => z.docId == docId);
    if (idx != -1) {
      final stary = _lista[idx];
      _lista[idx] = ZadanieHITL(
        id: stary.id,
        docId: stary.docId,
        tenantId: stary.tenantId,
        powod: stary.powod,
        zatwierdzone: false,
        odrzucone: true,
        decyzjaPrzez: 'anna.ksiegowosc',
        powodDecyzji: powod,
      );
    }
  }
}

void main() {
  testWidgets('wyswietla kolejke HITL i zatwierdza fakture po kliknieciu', (tester) async {
    final mock = _MockKlientHITL([
      const ZadanieHITL(
        id: 'HITL-FV-2026-101',
        docId: 'FV-2026-101',
        tenantId: 'alfa',
        powod: 'kwota 2450000 gr przekracza limit PO 2000000 gr',
        zatwierdzone: false,
        decyzjaPrzez: '',
      ),
    ]);

    await tester.pumpWidget(PanelHITLApp(klient: mock));
    await tester.pumpAndSettle();

    expect(find.text('FV-2026-101 (najemca: alfa)'), findsOneWidget);
    expect(find.text('Zatwierdź i wyślij do ERP'), findsOneWidget);

    await tester.tap(find.text('Zatwierdź i wyślij do ERP'));
    await tester.pumpAndSettle();

    expect(find.text('Zatwierdzono FV-2026-101 (ERP: WYEKSPORTOWANO).'), findsOneWidget);
    expect(find.text('Zatwierdzone (anna.ksiegowosc)'), findsOneWidget);
  });

  testWidgets('wyswietla czytelny komunikat przy braku polaczenia z serwerem Go', (tester) async {
    final mock = _MockKlientHITL(const [], rzucBlad: true);

    await tester.pumpWidget(PanelHITLApp(klient: mock));
    await tester.pumpAndSettle();

    expect(find.textContaining('Nie udało się połączyć z lokalnym backendem Go'), findsOneWidget);
  });

  testWidgets('odrzuca fakture po kliknieciu przycisku Odrzuc', (tester) async {
    final mock = _MockKlientHITL([
      const ZadanieHITL(
        id: 'HITL-FV-2026-102',
        docId: 'FV-2026-102',
        tenantId: 'alfa',
        powod: 'kwota 620000 gr przekracza limit PO 500000 gr',
        zatwierdzone: false,
        decyzjaPrzez: '',
      ),
    ]);

    await tester.pumpWidget(PanelHITLApp(klient: mock));
    await tester.pumpAndSettle();

    expect(find.text('Odrzuć'), findsOneWidget);

    await tester.tap(find.text('Odrzuć'));
    await tester.pumpAndSettle();

    expect(find.text('Odrzucono FV-2026-102 (eksport do ERP zablokowany).'), findsOneWidget);
    expect(find.text('Odrzucone (anna.ksiegowosc)'), findsOneWidget);
  });
}
```

</details>

### Uruchomienie na żywo (2 terminale) — co zobaczysz i dlaczego

- **Terminal 1** (katalog `18-projekt-b2b-procesor-dokumentow/code/procesor-dokumentow/` w `nix-shell`):
  ```console
  go run . -serve 127.0.0.1:8099
  ```
  Serwer przed uruchomieniem nasłuchu ładuje dwie przykładowe faktury najemcy `alfa` (`FV-2026-101` i `FV-2026-102`), których kwoty celowo przekraczają limit zamówienia PO, dzięki czemu obie od razu trafiają do kolejki HITL.
- **Terminal 2** (katalog `18-projekt-b2b-procesor-dokumentow/code/panel_hitl_flutter/`):
  ```console
  flutter test && flutter run -d macos
  ```

Po otwarciu okna macOS zobaczysz:
1. **Dwie zatrzymane faktury najemcy `alfa`** wraz z dokładnym powodem eskalacji z walidatora w groszach (`kwota 2450000 gr przekracza limit PO 2000000 gr`). Najemca `beta` na tym samym serwerze otrzymałby pustą listę `[]`, a przy próbie zatwierdzenia cudzej faktury — `403 Forbidden`.
2. **Po kliknięciu „Zatwierdź i wyślij do ERP”:** panel wysyła `POST /v1/hitl/zatwierdz`, backend dopisuje decyzję do łańcucha audytowego SHA-256 i wykonuje idempotentny eksport do ERP. Na górze pojawia się zielony pasek `Zatwierdzono FV-2026-101 (ERP: WYEKSPORTOWANO).`, a przyciski zamieniają się w etykietę `Zatwierdzone (anna.ksiegowosc)`.
3. **Po kliknięciu „Odrzuć”:** panel wysyła `POST /v1/hitl/odrzuc`, backend trwale blokuje eksport tej faktury do ERP i zapisuje zdarzenie `ODRZUCENIE_HITL` w łańcuchu SHA-256. Przyciski zamieniają się w czerwonawą etykietę `Odrzucone (anna.ksiegowosc)`, a na górze pojawia się komunikat `Odrzucono FV-2026-102 (eksport do ERP zablokowany).`.
4. **Po zatrzymaniu serwera Go (`Ctrl+C`) i kliknięciu ikony odświeżania:** aplikacja przechwytuje wyjątek sieciowy i wyświetla czerwony pasek błędu zamiast zamykać okno lub zawieszać interfejs.

> **Pułapka (macOS App Sandbox):** Domyślny szablon `flutter create --platforms=macos` włącza w `macos/Runner/DebugProfile.entitlements` wyłącznie `com.apple.security.network.server`, bez uprawnienia klienta sieciowego. Aby okno macOS mogło połączyć się nawet z lokalnym `127.0.0.1:8099`, w obu plikach `macos/Runner/DebugProfile.entitlements` oraz `Release.entitlements` musi znaleźć się wpis `<key>com.apple.security.network.client</key><true/>` (jest już dodany w `code/panel_hitl_flutter/`).

## Ćwiczenia

1. **Test izolacji najemcy w HTTP:** W `code/procesor-dokumentow/main_test.go` zobacz `Test44_HTTPIzolacjaNajemcyNaEndpoincieHITL`. Sprawdź za pomocą `curl`, co zwróci uruchomiony serwer `-serve 127.0.0.1:8099`, gdy wyślesz `GET /v1/hitl` z nagłówkiem `X-Tenant-ID: beta`.
2. **Rozbudowa panelu o filtr:** Dodaj w `EkranZatwierdzenHITL` przełącznik „Pokaż tylko oczekujące” i dopisz widget test sprawdzający, że po kliknięciu „Zatwierdź i wyślij do ERP” zatwierdzona pozycja znika z widoku oczekujących.

<details>
<summary>Rozwiązania referencyjne</summary>

1. Serwer zwraca pustą tablicę `[]` (kod `200 OK`), ponieważ obie przykładowe faktury należą do najemcy `alfa`. Próba wysłania `POST /v1/hitl/zatwierdz` dla `FV-2026-101` jako najemca `beta` zwraca `403 Forbidden`.
2. Filtrujesz `_zadania.where((z) => !_tylkoOczekujace || !z.zatwierdzone).toList()` przed przekazaniem do `ListView.separated` i w `widget_test.dart` weryfikujesz `expect(find.text('FV-2026-101 (najemca: alfa)'), findsNothing)` po włączeniu przełącznika.

</details>

## Ściągawka

| Endpoint / komponent | Rola | Bezpieczeństwo |
|---|---|---|
| `GET /v1/hitl` | Lista zadań HITL dla najemcy | Filtr `z.TenantID == t.TenantID` |
| `POST /v1/hitl/zatwierdz` | Zatwierdzenie + eksport ERP | `403 Forbidden` dla obcego najemcy + log SHA-256 |
| `POST /v1/hitl/odrzuc` | Trwałe odrzucenie + blokada ERP | `403 Forbidden` dla obcego najemcy + wpis `ODRZUCENIE_HITL` |
| `HttpKlientHITL` (`dart:io`) | Komunikacja Flutter → Go | Zero zewnętrznych paczek, gotowe pod air-gap |
| `test/widget_test.dart` | Testy UI bez serwera | `_MockKlientHITL` (zatwierdzenie + błąd sieci) |

## Podsumowanie

1. Wystawienie prostego kontraktu JSON (`/v1/hitl`, `/v1/hitl/zatwierdz`) pozwala dopiąć natywny panel desktopowy we Flutterze bez łamania izolacji najemców ani logu audytowego.
2. Korzystanie z wbudowanego `dart:io` `HttpClient` i abstrakcji `KlientHITL` daje pełną testowalność (`flutter test`) i brak zbędnych zależności w środowiskach *air-gapped*.

---

**Poprzednia lekcja:** [1. Bezpieczny Procesor Dokumentów On-Premise — implementacja i 54 testy akceptacyjne](01-bezpieczny-procesor-dokumentow-on-premise.md) · **Następny moduł:** [Moduł 19: Projekt praktyczny — Lokalny TTS oparty na SLM i Aplikacja Lektorska](../19-projekt-lokalny-tts-slm/README.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
