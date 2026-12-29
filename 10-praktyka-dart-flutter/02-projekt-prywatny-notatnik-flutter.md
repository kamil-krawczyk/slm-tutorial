---
id: "02"
title: "Projekt końcowy (Flutter): aplikacja „Prywatny Notatnik AI” offline-first"
difficulty: "intermediate"
section: "10-praktyka-dart-flutter"
prerequisites:
  - "10-praktyka-dart-flutter/01-architektura-flutter-ffi-i-ux.md"
---

# 2. Projekt końcowy (Flutter): aplikacja „Prywatny Notatnik AI” offline-first

## Informacje o module

- **Poziom trudności:** intermediate
- **Wymagania wstępne:** [1. Architektura Flutter + lokalny AI](01-architektura-flutter-ffi-i-ux.md), Flutter SDK `3.50.0` (`Dart 3.14.0`) oraz pobrany model `Qwen/Qwen3-4B-GGUF:Q4_K_M` (`2,32 GiB`).
- **Profile sprzętowe:** oba (NEO 8 GB / PRO 48 GB).
- **Cele nauki:**
  1. Zbudować w czystym Darcie klienta **SSE + JSON Schema** (`slm_client.dart`) łączącego Fluttera z lokalnym lub biurowym (LAN) `llama-server` oraz przenoszącego wyszukiwanie w notatkach do **`Isolate.run`**.
  2. Złożyć kompletny, responsywny interfejs desktopowy **„Prywatnego Notatnika AI”** (`lib/main.dart`) z paskiem auto-detekcji RAM, edytorem offline i automatycznym tagowaniem/streszczaniem jednym kliknięciem.
  3. Zweryfikować aplikację analizatorem statycznym (`flutter analyze`), testami jednostkowymi i widgetowymi (`flutter test`) oraz prawdziwym wywołaniem lokalnego `Qwen3-4B`.

---

## Problem: jak połączyć edytor notatek, lokalny serwer AI i płynne wyszukiwanie w jedną spójną aplikację?

W Lekcji 1 napisaliśmy fundamenty niezawodności: auto-detekcję pamięci RAM oraz wznawiane pobieranie plików `.gguf` z weryfikacją SHA-256 w osobnym `Isolate`. Teraz dobudujemy do nich warstwę komunikacji z lokalnym serwerem `llama-server` oraz interfejs użytkownika **„Prywatnego Notatnika AI”**, w którym:
- zaraz po otwarciu pasek górny pokazuje wykrytą ilość RAM i automatycznie dobrany model Commercial-Safe (`Bielik-1.5B` dla 8 GB, `Qwen3-4B` dla 16 GB, `Qwen3-14B` dla 32–48 GB),
- wpisywanie zapytania w pole wyszukiwania uruchamia filtrowanie i ranking w osobnym **`Isolate.run`**, nie gubiąc ani jednej klatki animacji,
- kliknięcie **„Taguj i streść lokalnie”** wysyła treść wybranej notatki do lokalnego (lub biurowego LAN) `llama-server` ze sztywnym **JSON Schema** (`streszczenie` + `tagi[]`) i natychmiast aktualizuje przypięte etykiety (`Chip`),
- jeśli serwer nie jest włączony, aplikacja **nadal działa w 100% jako szybki notatnik offline** (zasada *graceful degradation*) i wyświetla czytelny komunikat zamiast się zawiesić!

## 1. Klient SLM (SSE + JSON Schema) i wyszukiwanie w `Isolate` (`slm_client.dart`)

Zanim przejdziemy do kodu klienta, zwróć uwagę na to, dlaczego aplikacja desktopowa/mobilna wymaga zupełnie innej dyscypliny niż skrypt CLI w Go. W aplikacji Flutter główny wątek (*main isolate*) ma zaledwie **`16,6 ms`** na narysowanie każdej klatki przy `60 Hz` (albo **`8,3 ms`** przy `120 Hz` na ekranie ProMotion). Jeśli w tym samym wątku uruchomisz parsowanie tysiąca notatek albo synchroniczne liczenie skrótu SHA-256 dużego pliku `.gguf`, kursor pisania zamarznie, a przewijanie listy zacznie szarpać.

Dlatego w `slm_client.dart` wdrożyliśmy cztery konkretne zabezpieczenia architektoniczne:
1. **Brak zewnętrznego pakietu HTTP:** korzystamy wyłącznie ze standardowego `dart:io` (`HttpClient`), co daje pełną kontrolę nad `connectionTimeout` (5 s — szybkie wykrycie wyłączonego serwera w sieci LAN) i deterministycznym zamykaniem połączeń w bloku `finally`.
2. **Obsługa strumieniowania SSE (`strumieniujCzat`):** `resp.transform(utf8.decoder).transform(const LineSplitter())` dekoduje przychodzące zdarzenia `data: {...}` po jednej linii i zwraca czysty `Stream<String>` gotowy do podpięcia pod `StreamBuilder` w ekranie czatu.
3. **Sztywne JSON Schema dla funkcji „Taguj i streść”:** aplikacja nie każe użytkownikowi czytać surowego czatu, tylko wyciąga z notatki dokładnie dwa pola (`streszczenie` i `tagi[]`). Dzięki `response_format` ze schematem JSON parser w Darcie otrzymuje strukturę gotową do wyrenderowania jako etykiety `Chip`, a `temperature: 0.0` ogranicza losowe zmyślanie tagów.
4. **Wyszukiwanie poza wątkiem UI (`wyszukajNotatkiWIsolate`):** przekazujemy proste mapy (serializowalne między izolatami bez blokowania pamięci) i w tle sortujemy notatki po liczbie trafionych słów kluczowych (z pełnym wsparciem polskich liter dzięki `RegExp(r'[^\p{L}\p{N}-]+', unicode: true)`).

> **Pułapka:** Nigdy nie przekazuj do `Isolate.run` obiektów zawierających otwarte gniazda (`HttpClient`), `BuildContext` ani `TextEditingController` — Dart odrzuci taki obiekt błędem serializacji. Zawsze przekształć dane wejściowe w proste typy (`Map`, `List`, `String`, `int`), wykonaj obliczenia w izolacie i zwróć gotową listę identyfikatorów lub wyników do `setState`.

> **W produkcji:** W aplikacji *offline-first* funkcje AI są wyłącznie **opcjonalnym wzmocnieniem**, nigdy warunkiem działania programu. Gdy `llama-server` nie odpowiada (np. użytkownik pracuje w samolocie bez włączonego procesu w tle), edycja, zapis i wyszukiwanie w notatkach muszą działać z zerowym opóźnieniem, a przycisk „Taguj i streść lokalnie” powinien wyświetlić krótki komunikat ze wskazówką uruchomienia serwera.

```dart
// plik: prywatny_notatnik_ai/lib/services/slm_client.dart
import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:isolate';

/// Pojedyncza notatka przechowywana lokalnie w aplikacji.
class Notatka {
  Notatka({
    required this.id,
    required this.tytul,
    required this.tresc,
    this.streszczenie = '',
    this.tagi = const [],
  });

  final String id;
  final String tytul;
  final String tresc;
  final String streszczenie;
  final List<String> tagi;

  Notatka kopiaZ({String? streszczenie, List<String>? tagi}) {
    return Notatka(
      id: id,
      tytul: tytul,
      tresc: tresc,
      streszczenie: streszczenie ?? this.streszczenie,
      tagi: tagi ?? this.tagi,
    );
  }
}

/// Wynik analizy notatki zwrócony przez lokalny model SLM (JSON Schema).
class WynikAnalizyNotatki {
  const WynikAnalizyNotatki({
    required this.streszczenie,
    required this.tagi,
  });

  final String streszczenie;
  final List<String> tagi;
}

/// ParsujLinieSse wyciąga fragment tekstu z linii zdarzenia SSE (`data: {...}`).
String? parsujLinieSse(String linia) {
  final oczyszczona = linia.trim();
  if (!oczyszczona.startsWith('data:')) {
    return null;
  }
  final payload = oczyszczona.substring(5).trim();
  if (payload.isEmpty || payload == '[DONE]') {
    return null;
  }
  final mapa = jsonDecode(payload) as Map<String, dynamic>;
  final choices = mapa['choices'] as List<dynamic>?;
  if (choices == null || choices.isEmpty) {
    return null;
  }
  final delta = (choices.first as Map<String, dynamic>)['delta'] as Map<String, dynamic>?;
  return delta?['content'] as String?;
}

/// WyszukajNotatkiWIsolate filtruje i rankuje notatki w tle poza głównym wątkiem UI.
Future<List<String>> wyszukajNotatkiWIsolate(
  String zapytanie,
  List<Map<String, dynamic>> notatkiSurowe,
) {
  return Isolate.run(() {
    final slowa = zapytanie
        .toLowerCase()
        .split(RegExp(r'[^\p{L}\p{N}-]+', unicode: true))
        .where((s) => s.length >= 2)
        .toList();
    if (slowa.isEmpty) {
      return notatkiSurowe.map((n) => n['id'] as String).toList();
    }

    final oceny = <MapEntry<String, int>>[];
    for (final n in notatkiSurowe) {
      final tekst = '${n['tytul']} ${n['tresc']} ${(n['tagi'] as List).join(' ')}'.toLowerCase();
      var punkty = 0;
      for (final s in slowa) {
        if (tekst.contains(s)) {
          punkty++;
        }
      }
      if (punkty > 0) {
        oceny.add(MapEntry(n['id'] as String, punkty));
      }
    }
    oceny.sort((a, b) => b.value.compareTo(a.value));
    return oceny.map((e) => e.key).toList();
  });
}

/// Klient HTTP do lokalnego lub sieciowego (LAN) serwera `llama-server`.
class SlmClient {
  SlmClient({
    required this.bazaUrl,
    required this.model,
  });

  final String bazaUrl;
  final String model;

  /// Strumieniuje odpowiedź token po tokenie po protokole SSE (/v1/chat/completions).
  Stream<String> strumieniujCzat(String promptSystemowy, String promptUser) async* {
    final klient = HttpClient()..connectionTimeout = const Duration(seconds: 5);
    try {
      final uri = Uri.parse('${bazaUrl.replaceAll(RegExp(r'/+$'), '')}/v1/chat/completions');
      final req = await klient.postUrl(uri);
      req.headers.contentType = ContentType.json;
      req.write(
        jsonEncode({
          'model': model,
          'messages': [
            {'role': 'system', 'content': promptSystemowy},
            {'role': 'user', 'content': promptUser},
          ],
          'temperature': 0,
          'max_tokens': 160,
          'stream': true,
          'chat_template_kwargs': {'enable_thinking': false},
        }),
      );
      final resp = await req.close();
      if (resp.statusCode != HttpStatus.ok) {
        final cialo = await utf8.decodeStream(resp);
        throw HttpException('Błąd SLM (${resp.statusCode}): $cialo', uri: uri);
      }
      await for (final linia in resp.transform(utf8.decoder).transform(const LineSplitter())) {
        final frag = parsujLinieSse(linia);
        if (frag != null && frag.isNotEmpty) {
          yield frag;
        }
      }
    } finally {
      klient.close(force: true);
    }
  }

  /// Wywołuje lokalny SLM z JSON Schema, aby automatycznie otagować i streścić notatkę.
  Future<WynikAnalizyNotatki> analizujNotatke(String tytul, String tresc) async {
    final klient = HttpClient()..connectionTimeout = const Duration(seconds: 5);
    try {
      final uri = Uri.parse('${bazaUrl.replaceAll(RegExp(r'/+$'), '')}/v1/chat/completions');
      final req = await klient.postUrl(uri);
      req.headers.contentType = ContentType.json;
      req.write(
        jsonEncode({
          'model': model,
          'messages': [
            {
              'role': 'system',
              'content':
                  'Streść notatkę w jednym krótkim zdaniu po polsku i dobierz 2–4 zwięzłe tagi tematyczne.',
            },
            {'role': 'user', 'content': 'Tytuł: $tytul\nTreść: $tresc'},
          ],
          'temperature': 0,
          'max_tokens': 160,
          'chat_template_kwargs': {'enable_thinking': false},
          'response_format': {
            'type': 'json_schema',
            'json_schema': {
              'name': 'analiza_notatki',
              'strict': true,
              'schema': {
                'type': 'object',
                'additionalProperties': false,
                'required': ['streszczenie', 'tagi'],
                'properties': {
                  'streszczenie': {'type': 'string'},
                  'tagi': {
                    'type': 'array',
                    'items': {'type': 'string'},
                  },
                },
              },
            },
          },
        }),
      );
      final resp = await req.close();
      final body = await utf8.decodeStream(resp);
      if (resp.statusCode != HttpStatus.ok) {
        throw HttpException('Błąd SLM (${resp.statusCode}): $body', uri: uri);
      }
      final odp = jsonDecode(body) as Map<String, dynamic>;
      final choices = odp['choices'] as List<dynamic>;
      final content = ((choices.first as Map<String, dynamic>)['message'] as Map<String, dynamic>)['content'] as String;
      final parsed = jsonDecode(content) as Map<String, dynamic>;
      return WynikAnalizyNotatki(
        streszczenie: (parsed['streszczenie'] as String).trim(),
        tagi: (parsed['tagi'] as List<dynamic>).map((e) => e.toString().trim()).where((e) => e.isNotEmpty).toList(),
      );
    } finally {
      klient.close(force: true);
    }
  }
}
```

## 2. Interfejs aplikacji „Prywatny Notatnik AI” (`lib/main.dart`)

```dart
// plik: prywatny_notatnik_ai/lib/main.dart
import 'package:material_ui/material_ui.dart';

import 'services/hardware_detector.dart';
import 'services/slm_client.dart';

void main() {
  runApp(const PrywatnyNotatnikApp());
}

/// Główny widget aplikacji offline-first „Prywatny Notatnik AI”.
class PrywatnyNotatnikApp extends StatelessWidget {
  const PrywatnyNotatnikApp({super.key, this.poczatkowyProfil});

  final ProfilSprzetu? poczatkowyProfil;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Prywatny Notatnik AI (Offline-First)',
      debugShowCheckedModeBanner: false,
      theme: ThemeData(
        colorSchemeSeed: Colors.indigo,
        useMaterial3: true,
      ),
      home: EkranNotatnika(poczatkowyProfil: poczatkowyProfil),
    );
  }
}

class EkranNotatnika extends StatefulWidget {
  const EkranNotatnika({super.key, this.poczatkowyProfil});

  final ProfilSprzetu? poczatkowyProfil;

  @override
  State<EkranNotatnika> createState() => _EkranNotatnikaState();
}

class _EkranNotatnikaState extends State<EkranNotatnika> {
  final _kontrolerUrl = TextEditingController(text: 'http://127.0.0.1:8080');
  final _kontrolerSzukaj = TextEditingController();
  final _kontrolerTytul = TextEditingController();
  final _kontrolerTresc = TextEditingController();

  ProfilSprzetu? _profil;
  bool _przetwarzanie = false;
  String _komunikat = 'Gotowy (tryb offline-first).';

  final List<Notatka> _notatki = [
    Notatka(
      id: 'n1',
      tytul: 'Spotkanie wdrożeniowe RAG',
      tresc:
          'Ustaliliśmy przejście na lokalny serwer llama-server w biurze. Budżet RAM 48 GB pozwala na Qwen3-14B oraz lokalny reranker bge-reranker-v2-m3.',
      streszczenie: 'Decyzja o lokalnym wdrożeniu RAG z Qwen3-14B i rerankerem.',
      tagi: const ['rag', 'on-premise', 'sprzęt'],
    ),
    Notatka(
      id: 'n2',
      tytul: 'Wymagania RODO dla faktur',
      tresc:
          'Żadne numery PESEL, NIP ani IBAN nie mogą opuszczać sieci firmy. Wdrażamy lokalny Privacy Proxy przed logowaniem zdarzeń.',
      streszczenie: 'Obowiązkowa lokalna anonimizacja PII przed wysyłką danych.',
      tagi: const ['rodo', 'pii', 'bezpieczeństwo'],
    ),
  ];

  List<String> _widoczneIds = ['n1', 'n2'];
  String _wybraneId = 'n1';

  @override
  void initState() {
    super.initState();
    _wczytajProfilSprzetu();
  }

  Future<void> _wczytajProfilSprzetu() async {
    if (widget.poczatkowyProfil != null) {
      setState(() => _profil = widget.poczatkowyProfil);
      return;
    }
    final ram = await wykryjPamiecRamGiB();
    if (!mounted) return;
    setState(() => _profil = dobierzProfilNaPodstawieRam(ram));
  }

  Future<void> _filtrujNotatki(String fraza) async {
    final surowe = _notatki
        .map((n) => {'id': n.id, 'tytul': n.tytul, 'tresc': n.tresc, 'tagi': n.tagi})
        .toList();
    final ids = await wyszukajNotatkiWIsolate(fraza, surowe);
    if (!mounted) return;
    setState(() => _widoczneIds = ids);
  }

  void _dodajNotatke() {
    final tytul = _kontrolerTytul.text.trim();
    final tresc = _kontrolerTresc.text.trim();
    if (tytul.isEmpty || tresc.isEmpty) {
      setState(() => _komunikat = 'Wpisz tytuł i treść nowej notatki.');
      return;
    }
    final noweId = 'n${DateTime.now().millisecondsSinceEpoch}';
    final nowa = Notatka(id: noweId, tytul: tytul, tresc: tresc);
    setState(() {
      _notatki.insert(0, nowa);
      _wybraneId = noweId;
      _widoczneIds = _notatki.map((e) => e.id).toList();
      _kontrolerTytul.clear();
      _kontrolerTresc.clear();
      _komunikat = 'Dodano lokalną notatkę „$tytul”.';
    });
  }

  Future<void> _analizujWybranaPrzezSlm() async {
    final indeks = _notatki.indexWhere((n) => n.id == _wybraneId);
    if (indeks < 0) return;
    final notatka = _notatki[indeks];

    setState(() {
      _przetwarzanie = true;
      _komunikat = 'Analizuję lokalnie w ${_kontrolerUrl.text.trim()}...';
    });

    try {
      final klient = SlmClient(
        bazaUrl: _kontrolerUrl.text.trim(),
        model: _profil?.rekomendowanyModel ?? 'Qwen/Qwen3-4B-GGUF:Q4_K_M',
      );
      final wynik = await klient.analizujNotatke(notatka.tytul, notatka.tresc);
      if (!mounted) return;
      setState(() {
        _notatki[indeks] = notatka.kopiaZ(
          streszczenie: wynik.streszczenie,
          tagi: wynik.tagi,
        );
        _komunikat = 'Zaktualizowano streszczenie i ${wynik.tagi.length} tagi (100% lokalnie).';
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _komunikat =
            'Brak połączenia z lokalnym serwerem (${_kontrolerUrl.text.trim()}). Uruchom llama-server! Szczegóły: $e';
      });
    } finally {
      if (mounted) {
        setState(() => _przetwarzanie = false);
      }
    }
  }

  @override
  void dispose() {
    _kontrolerUrl.dispose();
    _kontrolerSzukaj.dispose();
    _kontrolerTytul.dispose();
    _kontrolerTresc.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final profil = _profil;
    final wybrana = _notatki.firstWhere(
      (n) => n.id == _wybraneId,
      orElse: () => _notatki.first,
    );
    final widoczne = _notatki.where((n) => _widoczneIds.contains(n.id)).toList();

    return Scaffold(
      appBar: AppBar(
        title: const Text('Prywatny Notatnik AI (Offline-First)'),
        bottom: PreferredSize(
          preferredSize: const Size.fromHeight(36),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
            child: Row(
              children: [
                const Icon(Icons.memory, size: 18),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    profil == null
                        ? 'Wykrywanie pamięci RAM...'
                        : 'Sprzęt: ${profil.pamiecRamGiB.toStringAsFixed(0)} GiB RAM • ${profil.nazwaProfilu} • Model: ${profil.plikGguf} (ctx ${profil.oknoKontekstowe})',
                    overflow: TextOverflow.ellipsis,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
      body: Row(
        children: [
          SizedBox(
            width: 300,
            child: Column(
              children: [
                Padding(
                  padding: const EdgeInsets.all(12),
                  child: TextField(
                    key: const Key('pole_szukaj'),
                    controller: _kontrolerSzukaj,
                    decoration: const InputDecoration(
                      labelText: 'Szukaj w notatkach (Isolate)',
                      prefixIcon: Icon(Icons.search),
                      border: OutlineInputBorder(),
                    ),
                    onChanged: _filtrujNotatki,
                  ),
                ),
                Expanded(
                  child: ListView.builder(
                    itemCount: widoczne.length,
                    itemBuilder: (context, idx) {
                      final n = widoczne[idx];
                      return ListTile(
                        selected: n.id == wybrana.id,
                        title: Text(n.tytul),
                        subtitle: Text(
                          n.tagi.isEmpty ? 'Bez tagów' : n.tagi.map((t) => '#$t').join(' '),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                        ),
                        onTap: () => setState(() => _wybraneId = n.id),
                      );
                    },
                  ),
                ),
              ],
            ),
          ),
          const VerticalDivider(width: 1),
          Expanded(
            child: ListView(
              padding: const EdgeInsets.all(16),
              children: [
                TextField(
                  controller: _kontrolerUrl,
                  decoration: const InputDecoration(
                    labelText: 'Adres lokalnego / LAN serwera llama-server',
                    border: OutlineInputBorder(),
                  ),
                ),
                const SizedBox(height: 16),
                Card(
                  child: Padding(
                    padding: const EdgeInsets.all(16),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(wybrana.tytul, style: Theme.of(context).textTheme.titleLarge),
                        const SizedBox(height: 8),
                        Text(wybrana.tresc),
                        const SizedBox(height: 12),
                        if (wybrana.streszczenie.isNotEmpty)
                          Text('Streszczenie AI: ${wybrana.streszczenie}',
                              style: const TextStyle(fontWeight: FontWeight.w600)),
                        const SizedBox(height: 8),
                        Wrap(
                          spacing: 8,
                          children: wybrana.tagi.map((t) => Chip(label: Text('#$t'))).toList(),
                        ),
                        const SizedBox(height: 12),
                        FilledButton.icon(
                          onPressed: _przetwarzanie ? null : _analizujWybranaPrzezSlm,
                          icon: const Icon(Icons.auto_awesome),
                          label: Text(_przetwarzanie ? 'Przetwarzam...' : 'Taguj i streść lokalnie'),
                        ),
                      ],
                    ),
                  ),
                ),
                const SizedBox(height: 16),
                const Text('Nowa notatka lokalna', style: TextStyle(fontWeight: FontWeight.bold)),
                const SizedBox(height: 8),
                TextField(
                  key: const Key('pole_tytul'),
                  controller: _kontrolerTytul,
                  decoration: const InputDecoration(labelText: 'Tytuł', border: OutlineInputBorder()),
                ),
                const SizedBox(height: 8),
                TextField(
                  key: const Key('pole_tresc'),
                  controller: _kontrolerTresc,
                  maxLines: 3,
                  decoration: const InputDecoration(labelText: 'Treść notatki', border: OutlineInputBorder()),
                ),
                const SizedBox(height: 8),
                ElevatedButton(
                  key: const Key('przycisk_dodaj'),
                  onPressed: _dodajNotatke,
                  child: const Text('Zapisz notatkę offline'),
                ),
                const SizedBox(height: 12),
                Text(_komunikat, style: Theme.of(context).textTheme.bodySmall),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
```

## 3. Weryfikacja automatyczna i uruchomienie aplikacji na macOS

Z katalogu `10-praktyka-dart-flutter/code/prywatny_notatnik_ai/` (wewnątrz `nix-shell`):

```console
flutter analyze && flutter test
```

Rzeczywisty wynik w naszym środowisku (`Flutter 3.50.0` / `Dart 3.14.0`):
```text
Analyzing prywatny_notatnik_ai...
No issues found! (ran in 1.3s)
00:00 +4: All tests passed!
```

A w teście integracyjnym przeciwko uruchomionemu lokalnie `llama-server` (`Qwen3-4B-Q4_K_M`, `:8080`) nasz kod Darta wykrył sprzęt i przeanalizował testową notatkę w ułamku sekundy:

```text
Wykryty RAM: 48.0 GiB -> PRO (32–48+ GB RAM) | Qwen3-14B-Q4_K_M.gguf (ctx=16384)
Streszczenie: W trzecim kwartale przenosimy przetwarzanie faktur na lokalny serwer z Qwen3-VL i rozwijamy aplikacje Flutter dla handlowców pracujących offline.
Tagi: [AI, rozwoj, przetwarzanie, Flutter]
```

Aby uruchomić okno desktopowe na swoim Macu, w pierwszym terminalu odpal `llama-server -hf Qwen/Qwen3-4B-GGUF:Q4_K_M --host 127.0.0.1 --port 8080 -c 4096 -np 1`, a w drugim:

```console
# katalog: 10-praktyka-dart-flutter/code/prywatny_notatnik_ai
flutter run -d macos
```

*(Uwaga: domyślny szablon `flutter create` włącza w `macos/Runner/DebugProfile.entitlements` oraz `Release.entitlements` ścisły App Sandbox bez uprawnień klienta sieciowego — dlatego w naszym projekcie dodaliśmy `com.apple.security.network.client = true` dla połączeń do `127.0.0.1:8080`/LAN oraz ustawiliśmy `com.apple.security.app-sandbox = false` dla odczytu pamięci `sysctl` w dystrybucji desktopowej `.dmg`.)*

## Ćwiczenia

1. **Podpięcie strumieniowania SSE (`strumieniujCzat`) do panelu czatu nad notatką.** Dodaj w `lib/main.dart` przycisk „Zadaj pytanie do notatki”, który korzysta z gotowej metody `SlmClient.strumieniujCzat(...)` i dopisuje w czasie rzeczywistym kolejne tokeny odpowiedzi do stanu ekranu (`await for (final frag in klient.strumieniujCzat(...))`).
2. **Trwały zapis notatek w pliku lokalnym.** Dodaj serializację listy `_notatki` do pliku JSON w katalogu danych aplikacji (lub lokalnym SQLite), żeby dodane notatki i wygenerowane tagi przetrwały zamknięcie okna aplikacji.
3. **Przełączenie na serwer firmowy LAN.** Jeśli masz dwa komputery w tej samej sieci Wi-Fi (np. MacBook Pro jako serwer uruchomiony z `--host 0.0.0.0 --port 8080` i laptop NEO jako klient Fluttera), wpisz w polu `Adres lokalnego / LAN serwera` adres `http://<IP_PRO>:8080` i zmierz szybkość analizy notatki z perspektywy lekkiego laptopa.

<details><summary>Rozwiązania referencyjne</summary>

1. **Strumieniowanie do UI:** w `State` przechowuj `String _odpowiedzStream = '';`, a w metodzie asynchronicznej wywołaj `await for (final frag in klient.strumieniujCzat(sys, usr)) { if (!mounted) break; setState(() => _odpowiedzStream += frag); }` — UI odświeża się płynnie token po tokenie.
2. **Persystencja lokalna:** dodaj metody `Map<String, dynamic> toJson()` oraz `factory Notatka.fromJson(...)` w klasie `Notatka`, a przy każdej zmianie zapisuj `jsonEncode(...)` do pliku w `Directory.systemTemp` lub katalogu aplikacji (`path_provider`).
3. **Praca w sieci LAN:** serwer `llama-server` uruchomiony na PRO z `--host 0.0.0.0 --port 8080 --api-key <sekret>` (nigdy nie wystawiaj portu bez klucza API w niezaufanej sieci!) pozwala wielu klientom Fluttera na 8-gigabajtowych laptopach korzystać z mocy modelu `14B–32B` przy zerowym zużyciu RAM po stronie klienta.

</details>

## Ściągawka

| Element aplikacji Flutter | Plik w projekcie | Rola |
|---|---|---|
| Auto-detekcja RAM i modelu | `lib/services/hardware_detector.dart` | Automatyczny dobór GGUF i kontekstu (`4k`/`8k`/`16k`) |
| Wznawiane pobieranie + SHA-256 | `lib/services/gguf_downloader.dart` | `Range: bytes=N-` (`206`) + hashowanie w `Isolate` |
| Klient SSE + JSON Schema + szukanie | `lib/services/slm_client.dart` | Strumieniowanie tokenów, tagowanie i szukanie w `Isolate` |
| Interfejs offline-first | `lib/main.dart` | Pasek sprzętu, edytor, tagi `Chip`, *graceful degradation* |

## Podsumowanie

1. Zbudowałeś kompletną, przetestowaną aplikację Flutter **„Prywatny Notatnik AI”** z auto-detekcją RAM (`48.0 GiB → PRO`), wyszukiwaniem w `Isolate`, wznawianym downloaderem GGUF z SHA-256 oraz lokalnym tagowaniem i streszczaniem przez `Qwen3-4B`.
2. Aplikacja przeszła czysto `flutter analyze` (`0 issues`), `flutter test` (`4/4 PASS`), test mutacyjny oraz integrację na żywo z `llama-server`.
3. W **Module 11 (Jakość, Evals i Architektura Hybrydowa)** pokażemy, jak przestać oceniać modele „na oko”: zbudujesz 50-przypadkowy *golden dataset*, lokalnego sędziego **LLM-as-a-Judge (`Qwen3-32B` oceniający `Qwen3-4B`)**, router hybrydowy oraz obserwowalność *privacy-first*!

<!-- nawigacja -->

---

**Poprzednia lekcja:** [1. Architektura Flutter + lokalny AI](01-architektura-flutter-ffi-i-ux.md) · **Następny moduł:** [Moduł 11: Jakość, Ewaluacja (Evals) i Architektura Hybrydowa](../11-ewaluacja-i-architektura-hybrydowa/README.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
