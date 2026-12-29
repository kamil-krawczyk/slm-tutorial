// plik: prywatny_notatnik_ai/test/services_test.dart
import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:prywatny_notatnik_ai/services/gguf_downloader.dart';
import 'package:prywatny_notatnik_ai/services/hardware_detector.dart';
import 'package:prywatny_notatnik_ai/services/slm_client.dart';

void main() {
  test('Auto-detekcja profilu sprzetu dobiera model pod 8 GB, 16 GB i 48 GB RAM', () {
    final neo = dobierzProfilNaPodstawieRam(8.0);
    expect(neo.plikGguf, contains('Bielik-1.5B'));
    expect(neo.oknoKontekstowe, 4096);

    final mid = dobierzProfilNaPodstawieRam(16.0);
    expect(mid.plikGguf, contains('Qwen3-4B'));

    final pro = dobierzProfilNaPodstawieRam(48.0);
    expect(pro.plikGguf, contains('Qwen3-14B'));
    expect(pro.oknoKontekstowe, 16384);
  });

  test('Wznawiane pobieranie GGUF (HTTP Range) + weryfikacja SHA-256 w Isolate', () async {
    final danePelne = utf8.encode('GGUF-SYMULOWANY-PLIK-WAG-MODELU-SLM-2026-TESTOWY');
    final oczekiwanyHash = sha256.convert(danePelne).toString();
    final tmpDir = await Directory.systemTemp.createTemp('slm_dl_test_');
    addTearDown(() => tmpDir.delete(recursive: true));

    final serwer = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    addTearDown(() => serwer.close(force: true));
    serwer.listen((req) {
      final range = req.headers.value(HttpHeaders.rangeHeader);
      if (range != null && range.startsWith('bytes=')) {
        final start = int.parse(range.substring(6).split('-').first);
        final reszta = danePelne.sublist(start);
        req.response.statusCode = HttpStatus.partialContent;
        req.response.headers.contentLength = reszta.length;
        req.response.add(reszta);
      } else {
        req.response.statusCode = HttpStatus.ok;
        req.response.headers.contentLength = danePelne.length;
        req.response.add(danePelne);
      }
      req.response.close();
    });

    final docelowy = '${tmpDir.path}/model.gguf';
    await File('$docelowy.part').writeAsBytes(danePelne.sublist(0, 10));

    var czyWznowiono = false;
    final plik = await pobierzGgufZeWznowieniem(
      url: Uri.parse('http://127.0.0.1:${serwer.port}/model.gguf'),
      sciezkaDocelowa: docelowy,
      oczekiwaneSha256: oczekiwanyHash,
      naPostep: (p) {
        if (p.wznowiono) czyWznowiono = true;
      },
    );

    expect(czyWznowiono, isTrue);
    expect(await plik.readAsBytes(), equals(danePelne));
  });

  test('Parser SSE i klient analizy notatki dzialaja poprawnie', () async {
    expect(
      parsujLinieSse('data: {"choices":[{"delta":{"content":"Cześć"}}]}'),
      equals('Cześć'),
    );
    expect(parsujLinieSse('data: [DONE]'), isNull);

    final serwer = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    addTearDown(() => serwer.close(force: true));
    serwer.listen((req) async {
      await req.drain<void>();
      req.response.headers.contentType = ContentType.json;
      req.response.write(jsonEncode({
        'choices': [
          {
            'message': {
              'content': jsonEncode({
                'streszczenie': 'Krótkie streszczenie offline.',
                'tagi': ['flutter', 'slm'],
              }),
            },
          },
        ],
      }));
      await req.response.close();
    });

    final klient = SlmClient(bazaUrl: 'http://127.0.0.1:${serwer.port}', model: 'test');
    final wynik = await klient.analizujNotatke('Test', 'Treść notatki');
    expect(wynik.streszczenie, 'Krótkie streszczenie offline.');
    expect(wynik.tagi, containsAll(['flutter', 'slm']));
  });
}
