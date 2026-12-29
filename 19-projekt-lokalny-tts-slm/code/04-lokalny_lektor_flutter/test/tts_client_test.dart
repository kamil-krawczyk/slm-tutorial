// plik: 04-lokalny_lektor_flutter/test/tts_client_test.dart
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:lokalny_lektor_slm/services/tts_client.dart';

void main() {
  test('TtsClient wysyła routing PL/EN, strumieniuje NDJSON i eksportuje WAV', () async {
    final minimalnyWav = List<int>.filled(44, 0);
    minimalnyWav.setRange(0, 4, 'RIFF'.codeUnits);
    minimalnyWav.setRange(8, 12, 'WAVE'.codeUnits);

    final odebraneZadania = <Map<String, dynamic>>[];
    final serwer = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    addTearDown(() => serwer.close(force: true));

    serwer.listen((req) async {
      final body = await utf8.decoder.bind(req).join();
      odebraneZadania.add(jsonDecode(body) as Map<String, dynamic>);

      if (req.uri.path == '/v1/audio/stream') {
        req.response.headers.contentType = ContentType('application', 'x-ndjson');
        req.response.writeln(jsonEncode({
          'indeks': 0,
          'liczba': 2,
          'zdanie': 'Pierwsze zdanie.',
          'model_uzyty': 'mlx-community/chatterbox-4bit',
          'wav_base64': base64Encode(minimalnyWav),
          'z_cache': false,
          'czas_ms': 120,
        }));
        req.response.writeln(jsonEncode({
          'indeks': 1,
          'liczba': 2,
          'zdanie': 'Drugie zdanie.',
          'model_uzyty': 'mlx-community/chatterbox-4bit',
          'wav_base64': base64Encode(minimalnyWav),
          'z_cache': true,
          'czas_ms': 1,
        }));
        await req.response.close();
      } else if (req.uri.path == '/v1/audio/speech') {
        req.response.headers.contentType = ContentType('audio', 'wav');
        req.response.add(minimalnyWav);
        await req.response.close();
      } else {
        req.response.statusCode = HttpStatus.notFound;
        await req.response.close();
      }
    });

    final klient = TtsClient('http://127.0.0.1:${serwer.port}');
    final pakiety = await klient
        .strumieniujMowe(
          tekst: 'Pierwsze zdanie. Drugie zdanie.',
          glos: 'zenski',
          styl: 'Warm',
          szybkosc: 1.0,
          jezyk: 'pl',
        )
        .toList();

    expect(pakiety.length, 2);
    expect(pakiety[0].zdanie, 'Pierwsze zdanie.');
    expect(pakiety[0].modelUzyty, 'mlx-community/chatterbox-4bit');
    expect(pakiety[0].wavBytes.length, 44);
    expect(pakiety[1].zCache, isTrue);
    expect(odebraneZadania.first['lang_code'], 'pl');
    expect(odebraneZadania.first['voice'], 'zenski');
    expect(odebraneZadania.first['normalize_pl'], isTrue);

    final tmpDir = await Directory.systemTemp.createTemp('lektor_test_');
    addTearDown(() => tmpDir.delete(recursive: true));
    final plik = await klient.eksportujWav(
      tekst: 'Test eksportu.',
      glos: 'Ryan',
      styl: 'Warm',
      szybkosc: 1.0,
      jezyk: 'english',
      sciezkaDocelowa: '${tmpDir.path}/wyjscie.wav',
    );
    expect(await plik.exists(), isTrue);
    expect(await plik.length(), 44);
    expect(odebraneZadania.last['lang_code'], 'english');
    expect(odebraneZadania.last['normalize_pl'], isFalse);
  });
}
