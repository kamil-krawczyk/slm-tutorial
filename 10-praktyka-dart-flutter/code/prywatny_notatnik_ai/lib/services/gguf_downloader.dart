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
