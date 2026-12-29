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
