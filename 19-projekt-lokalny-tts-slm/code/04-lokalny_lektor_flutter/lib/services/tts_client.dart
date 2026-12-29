// plik: 04-lokalny_lektor_flutter/lib/services/tts_client.dart
import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

class PakietZdania {
  const PakietZdania({
    required this.indeks,
    required this.liczba,
    required this.zdanie,
    required this.modelUzyty,
    required this.wavBytes,
    required this.zCache,
    required this.czasMs,
  });

  final int indeks;
  final int liczba;
  final String zdanie;
  final String modelUzyty;
  final Uint8List wavBytes;
  final bool zCache;
  final int czasMs;

  factory PakietZdania.fromJson(Map<String, dynamic> j) {
    return PakietZdania(
      indeks: (j['indeks'] as num).toInt(),
      liczba: (j['liczba'] as num).toInt(),
      zdanie: j['zdanie'] as String,
      modelUzyty: (j['model_uzyty'] as String?) ?? 'auto',
      wavBytes: base64Decode(j['wav_base64'] as String),
      zCache: (j['z_cache'] as bool?) ?? false,
      czasMs: (j['czas_ms'] as num?)?.toInt() ?? 0,
    );
  }
}

class TtsClient {
  TtsClient(this.baseUrl);

  final String baseUrl;
  HttpClient? _aktywnyKlient;

  /// Przerywa bieżące połączenie HTTP (barge-in -> zamyka r.Context() w serwerze Go).
  void anuluj() {
    _aktywnyKlient?.close(force: true);
    _aktywnyKlient = null;
  }

  /// Strumieniuje zdanie po zdaniu z endpointu POST /v1/audio/stream (NDJSON).
  /// Dla jezyk == 'pl' serwer Go automatycznie kieruje na Chatterbox Multilingual (PL) i normalizuje tekst.
  Stream<PakietZdania> strumieniujMowe({
    required String tekst,
    required String glos,
    required String styl,
    required double szybkosc,
    String jezyk = 'pl',
    String refAudio = '',
  }) async* {
    anuluj();
    final klient = HttpClient();
    _aktywnyKlient = klient;
    try {
      final uri = Uri.parse('${baseUrl.replaceAll(RegExp(r'/+$'), '')}/v1/audio/stream');
      final req = await klient.postUrl(uri);
      req.headers.contentType = ContentType.json;
      req.write(jsonEncode({
        'input': tekst,
        'voice': glos,
        'instructions': jezyk == 'pl' ? '' : styl,
        'lang_code': jezyk,
        'ref_audio': jezyk == 'pl' ? refAudio.trim() : '',
        'normalize_pl': jezyk == 'pl',
        'speed': szybkosc,
      }));
      final resp = await req.close();
      if (resp.statusCode != HttpStatus.ok) {
        final blad = await resp.transform(utf8.decoder).join();
        throw HttpException('Serwer TTS zwrócił HTTP ${resp.statusCode}: $blad');
      }
      await for (final linia in resp.transform(utf8.decoder).transform(const LineSplitter())) {
        final oczyszczona = linia.trim();
        if (oczyszczona.isEmpty) continue;
        final mapa = jsonDecode(oczyszczona) as Map<String, dynamic>;
        yield PakietZdania.fromJson(mapa);
      }
    } finally {
      if (identical(_aktywnyKlient, klient)) {
        _aktywnyKlient = null;
      }
      klient.close();
    }
  }

  /// Pobiera kompletny sklejony plik WAV przez POST /v1/audio/speech i zapisuje go na dysku.
  Future<File> eksportujWav({
    required String tekst,
    required String glos,
    required String styl,
    required double szybkosc,
    required String sciezkaDocelowa,
    String jezyk = 'pl',
    String refAudio = '',
  }) async {
    final klient = HttpClient();
    try {
      final uri = Uri.parse('${baseUrl.replaceAll(RegExp(r'/+$'), '')}/v1/audio/speech');
      final req = await klient.postUrl(uri);
      req.headers.contentType = ContentType.json;
      req.write(jsonEncode({
        'input': tekst,
        'voice': glos,
        'instructions': jezyk == 'pl' ? '' : styl,
        'lang_code': jezyk,
        'ref_audio': jezyk == 'pl' ? refAudio.trim() : '',
        'normalize_pl': jezyk == 'pl',
        'speed': szybkosc,
      }));
      final resp = await req.close();
      if (resp.statusCode != HttpStatus.ok) {
        final blad = await resp.transform(utf8.decoder).join();
        throw HttpException('Eksport WAV nieudany (HTTP ${resp.statusCode}): $blad');
      }
      final bufor = BytesBuilder(copy: false);
      await for (final kawalek in resp) {
        bufor.add(kawalek);
      }
      final plik = File(sciezkaDocelowa);
      await plik.parent.create(recursive: true);
      return await plik.writeAsBytes(bufor.toBytes(), flush: true);
    } finally {
      klient.close();
    }
  }
}
