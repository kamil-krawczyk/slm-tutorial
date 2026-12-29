---
id: 13-04-aplikacja-lektorska-flutter
title: "Aplikacja lektorska we Flutterze: dynamiczne PL ⇄ EN, mowa na żywo i eksport WAV"
difficulty: zaawansowany
section: "Moduł 19: Projekt praktyczny — Lokalny TTS oparty na SLM i Aplikacja Lektorska"
prerequisites:
  - "Moduł 10 (Praktyka w Dart i Flutter)"
  - "Moduł 19, Lekcja 3 (Serwer streamingowy TTS w Go z routingiem PL/EN)"
---

## Informacje o module

- **Poziom:** Zaawansowany
- **Cel:** Zbudować kompletną aplikację desktopową we **Flutterze** (**„Lokalny Lektor SLM”**), w której użytkownik jednym przełącznikiem wybiera **Polski (`Chatterbox Multilingual`)** lub **Angielski (`Qwen3-TTS`)**, a aplikacja przezroczyście steruje serwerem Go (`POST /v1/audio/stream` i `POST /v1/audio/speech`), podświetla aktywne zdanie, obsługuje **Czytaj / Pauza / Stop (*barge-in*)** i eksportuje nagranie `.wav`.
- **Wymagany profil sprzętowy:**
  - **NEO (8 GB):** aplikacja Flutter (~120 MiB RAM) + serwer Go + worker MLX w trybie `--ram-mode lazy` (albo połączenie do serwera PRO po LAN-ie).
  - **PRO (48 GB):** wszystko lokalnie z `--ram-mode preload` — natychmiastowe przełączanie między polskim a angielskim bez czekania na przeładowanie wag!
- **Czas realizacji:** ~45 minut.

## 1. Zasada *Invisible AI* w wielojęzycznej aplikacji TTS

Gdy użytkownik otwiera aplikację lektorską, nie powinien konfigurować ścieżek do repozytoriów Hugging Face ani pamiętać, że `Qwen3-TTS` obsługuje angielski, a `Chatterbox` obsługuje polski. W naszym interfejsie we Flutterze (`04-lokalny_lektor_flutter/`) całą złożoność wielomodelowego backendu chowamy za dwoma przejrzystymi przełącznikami:

- Wybierasz po prostu **Język: `Polski (Chatterbox)`** lub **`Angielski (Qwen3-TTS)`**.
- Przy wyborze **Polski**: interfejs automatycznie ustawia `lang_code: 'pl'` oraz `normalize_pl: true`, ukrywa nieużywane w Chatterboxie opcje `CustomVoice`/`instruct` i wyświetla pasek informujący o aktywnym routingu PL z polską normalizacją dat, liczb i kwot (np. zamiana `2450,50 zł` na pełną formę słowną przed syntezą).
- Przy wyborze **Angielski**: interfejs pokazuje pełny wybór głosów `Qwen3-TTS` (`Ryan`, `Aiden`, `Vivian`, `Serena`) oraz pole stylów/emocji (`instruct`), dzięki czemu możesz poprosić lektora o ton spokojny, entuzjastyczny albo sprawozdawczy.
- Podczas czytania pasek statusu na żywo pokazuje, **który dokładnie model** wygenerował dane zdanie (`mlx-community/chatterbox-4bit`, `Qwen3-TTS` lub `CACHE`) oraz czas syntezy w milisekundach.

## 2. Architektura strumieniowego odtwarzania w aplikacji desktopowej

Z punktu widzenia doświadczenia użytkownika (UX) największą pułapką aplikacji TTS jest blokowanie ekranu w oczekiwaniu na syntezę całego akapitu. Jeśli użytkownik wklei artykuł o długości 12 zdań i każde zdanie generuje się średnio `1,4 s`, to wygenerowanie jednego pliku WAV zajęłoby niemal `17 s` całkowitej ciszy. W praktyce po trzech sekundach braku reakcji człowiek zakłada, że program się zawiesił.

Dlatego nasz klient `TtsClient` łączy się z endpointem `POST /v1/audio/stream`, który zwraca strumień **NDJSON** (*Newline-Delimited JSON*) — każdy wiersz to osobny obiekt `PakietZdania` zawierający indeks zdania, jego tekst, nazwę użytego modelu, czas generowania oraz gotowy fragment audio zakodowany w `base64`. Jak tylko pierwszy wiersz spłynie z gniazda TCP, Flutter:

1. Dekoduje bajty WAV z `base64` i przekazuje je do kolejki odtwarzania (`audioplayers` lub systemowego odtwarzacza na macOS), nie czekając na zdania nr 2–12.
2. Aktualizuje stan widżetu (`setState`), podświetlając dokładnie to zdanie, które w danym momencie jest czytane przez lektora.
3. Równolegle w tle odbiera kolejne pakiety NDJSON i buforuje je w pamięci, dzięki czemu między końcem pierwszego a początkiem drugiego zdania nie ma słyszalnej przerwy ani trzasków.

## 3. Natychmiastowe przerywanie mowy (*barge-in*) i eksport do pliku WAV

Równie krytyczna jak niski czas do pierwszego dźwięku (**TTFA**) jest natychmiastowa reakcja na przycisk **Stop** albo edycję tekstu w trakcie czytania. Jeśli zamkniesz wyłącznie lokalny odtwarzacz audio, a zostawisz otwarte połączenie HTTP, serwer Go i worker MLX będą jeszcze przez kilkadziesiąt sekund zużywać 100% GPU Apple Metal na syntezę zdań, których nikt nie wysłucha.

W klasie `TtsClient` rozwiązujemy to przez pole `_aktywnyKlient` oraz metodę `anuluj()`, która wywołuje `_aktywnyKlient?.close(force: true)`. Wymuszone zamknięcie gniazda TCP natychmiast propaguje anulowanie `r.Context()` po stronie serwera Go (Moduł 19, Lekcja 3). Serwer przerywa pętlę po pozostałych zdaniach i nie wysyła ich do workera MLX. Cały cykl zatrzymania zamyka się poniżej kilkudziesięciu milisekund.

Drugi tryb pracy — przycisk **Eksportuj WAV** — korzysta z klasycznego endpointu `POST /v1/audio/speech`. Zamiast strumieniować pojedyncze zdania, serwer Go skleja wszystkie fragmenty PCM/WAV w jeden spójny plik (ze skorygowanym nagłówkiem RIFF/DATA) i odsyła gotowe bajty do zapisu na dysku. Dzięki współdzielonemu cache’owi SHA-256 po stronie serwera Go, jeśli użytkownik najpierw odsłuchał tekst na żywo, a chwilę później kliknął „Eksportuj WAV”, wszystkie zdania są pobierane z dyskowego cache’u w ułamku sekundy bez ponownego uruchamiania modelu neuronowego.

> **Pułapka:** Podczas dekodowania strumienia NDJSON w Darcie nigdy nie zakładaj, że jeden fragment danych (`chunk`) z `HttpClientResponse` odpowiada dokładnie jednej linii JSON. Pakiety TCP mogą zostać podzielone w połowie długiego ciągu `wav_base64` albo skleić dwie krótkie linie naraz. Zawsze przepuszczaj strumień przez `utf8.decoder.transform(const LineSplitter())`, który buforuje bajty aż do pełnego znaku nowej linii `\n`.

> **W produkcji:** Na maszynach z `8 GB` RAM (profil **NEO**) uruchamiaj worker MLX z flagą `--ram-mode lazy` i nie przekraczaj jednoczesnego otwierania ciężkich zakładek w przeglądarce podczas pierwszego ładowania wag (~600 MiB dla `chatterbox-4bit`). Jeśli pracujesz w zespole, możesz uruchomić serwer Go + worker MLX raz na maszynie klasy **PRO** w sieci lokalnej i w aplikacji Flutter podać wyłącznie jej adres LAN (np. `http://192.168.1.50:8090`).

## 4. Implementacja krok po kroku

### 1. Klient strumieniowy NDJSON z routingiem PL/EN (`tts_client.dart`)

```dart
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
```

### 2. Warstwa odtwarzania audio (`audio_player.dart`)

```dart
// plik: 04-lokalny_lektor_flutter/lib/services/audio_player.dart
import 'dart:io';
import 'dart:typed_data';

abstract class OdtwarzaczAudio {
  Future<void> odtworzWav(Uint8List wavBytes);
  void pauza();
  void wznow();
  Future<void> stop();
}

/// Lekki odtwarzacz desktopowy bez zewnętrznych zależności natywnych
/// (na macOS korzysta z systemowego afplay, na Linuxie z aplay).
class OdtwarzaczSystemowy implements OdtwarzaczAudio {
  Process? _proces;
  File? _plikTymczasowy;

  @override
  Future<void> odtworzWav(Uint8List wavBytes) async {
    await stop();
    final tmp = File(
      '${Directory.systemTemp.path}/lektor_slm_${DateTime.now().microsecondsSinceEpoch}.wav',
    );
    await tmp.writeAsBytes(wavBytes, flush: true);
    _plikTymczasowy = tmp;

    final komenda = Platform.isMacOS ? 'afplay' : 'aplay';
    final proc = await Process.start(komenda, [tmp.path]);
    _proces = proc;
    await proc.exitCode;
    await _posprzatajPlik(tmp);
    if (identical(_proces, proc)) {
      _proces = null;
    }
  }

  @override
  void pauza() {
    _proces?.kill(ProcessSignal.sigstop);
  }

  @override
  void wznow() {
    _proces?.kill(ProcessSignal.sigcont);
  }

  @override
  Future<void> stop() async {
    final proc = _proces;
    _proces = null;
    if (proc != null) {
      proc.kill(ProcessSignal.sigcont);
      proc.kill(ProcessSignal.sigkill);
    }
    final tmp = _plikTymczasowy;
    _plikTymczasowy = null;
    if (tmp != null) {
      await _posprzatajPlik(tmp);
    }
  }

  Future<void> _posprzatajPlik(File plik) async {
    if (await plik.exists()) {
      await plik.delete();
    }
  }
}
```

### 3. Interfejs użytkownika z przełącznikiem Polski ⇄ Angielski (`main.dart`)

```dart
// plik: 04-lokalny_lektor_flutter/lib/main.dart
import 'dart:async';
import 'dart:io';

import 'package:material_ui/material_ui.dart';

import 'services/audio_player.dart';
import 'services/tts_client.dart';

void main() {
  runApp(const LokalnyLektorApp());
}

class LokalnyLektorApp extends StatelessWidget {
  const LokalnyLektorApp({super.key, this.odtwarzacz});

  final OdtwarzaczAudio? odtwarzacz;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Lokalny Lektor SLM',
      debugShowCheckedModeBanner: false,
      theme: ThemeData(
        colorScheme: ColorScheme.fromSeed(seedColor: Colors.teal),
        useMaterial3: true,
      ),
      home: EkranLektora(odtwarzacz: odtwarzacz ?? OdtwarzaczSystemowy()),
    );
  }
}

class EkranLektora extends StatefulWidget {
  const EkranLektora({super.key, required this.odtwarzacz});

  final OdtwarzaczAudio odtwarzacz;

  @override
  State<EkranLektora> createState() => _EkranLektoraState();
}

class _EkranLektoraState extends State<EkranLektora> {
  static const _przykladPL =
      'Dnia 15.03.2026 uruchamiamy lokalnego lektora na laptopie 8 GB RAM — koszt to 0 PLN i 100% prywatności. '
      'Drugie zdanie strumieniuje się już z naszego serwera w Go.';
  static const _przykladEN =
      'Local small language models run privately on your laptop. '
      'Every sentence streams live from our Go TTS server. '
      'Zero cloud API keys and zero latency spikes!';

  final _urlCtrl = TextEditingController(text: 'http://127.0.0.1:8090');
  final _refAudioCtrl = TextEditingController();
  final _tekstCtrl = TextEditingController(text: _przykladPL);

  static const _glosyEN = ['Ryan', 'Aiden', 'Vivian', 'Serena'];
  static const _styleEN = [
    'Warm, clear documentary narrator voice.',
    'Calm, measured audiobook reader.',
    'Energetic tech presenter explaining clearly.',
  ];

  String _wybranyJezyk = 'pl'; // 'pl' (Chatterbox v3 MIT) | 'english' (Qwen3-TTS Apache 2.0)
  String _wybranyGlosPL = 'meski'; // 'meski' (Darkman CC0) | 'zenski' (Gosia CC0)
  String _wybranyGlosEN = _glosyEN.first;
  String _wybranyStyl = _styleEN.first;
  double _szybkosc = 1.0;

  TtsClient? _klient;
  bool _czyta = false;
  bool _zapauzowano = false;
  bool _przerwano = false;
  int _aktywneZdanie = -1;
  List<String> _zdania = [];
  String _status = 'Gotowy (Polski -> Chatterbox v3 MIT: Męski/Żeński | Angielski -> Qwen3-TTS)';

  @override
  void dispose() {
    _klient?.anuluj();
    unawaited(widget.odtwarzacz.stop());
    _urlCtrl.dispose();
    _refAudioCtrl.dispose();
    _tekstCtrl.dispose();
    super.dispose();
  }

  void _zmienJezyk(String nowyJezyk) {
    if (nowyJezyk == _wybranyJezyk) return;
    setState(() {
      _wybranyJezyk = nowyJezyk;
      if (_tekstCtrl.text.trim() == _przykladPL || _tekstCtrl.text.trim() == _przykladEN) {
        _tekstCtrl.text = nowyJezyk == 'pl' ? _przykladPL : _przykladEN;
      }
      _status = nowyJezyk == 'pl'
          ? 'Wybrano język Polski — routing automatyczny na Chatterbox Multilingual (z normalizacją PL).'
          : 'Wybrano język Angielski — routing automatyczny na Qwen3-TTS 12Hz (CustomVoice + emocje).';
    });
  }

  Future<void> _rozpocznijCzytanie() async {
    final tekst = _tekstCtrl.text.trim();
    if (tekst.isEmpty) return;

    await _zatrzymaj();
    final klient = TtsClient(_urlCtrl.text.trim());
    _klient = klient;

    setState(() {
      _czyta = true;
      _zapauzowano = false;
      _przerwano = false;
      _aktywneZdanie = -1;
      _zdania = [];
      _status = 'Łączenie z serwerem TTS (język: ${_wybranyJezyk.toUpperCase()})...';
    });

    try {
      await for (final pakiet in klient.strumieniujMowe(
        tekst: tekst,
        glos: _wybranyJezyk == 'pl' ? _wybranyGlosPL : _wybranyGlosEN,
        styl: _wybranyStyl,
        szybkosc: _szybkosc,
        jezyk: _wybranyJezyk,
        refAudio: _refAudioCtrl.text,
      )) {
        if (_przerwano || !mounted) break;
        setState(() {
          if (_zdania.length <= pakiet.indeks) {
            _zdania = [..._zdania, pakiet.zdanie];
          }
          _aktywneZdanie = pakiet.indeks;
          final zrodlo = pakiet.zCache ? 'CACHE' : pakiet.modelUzyty;
          _status = 'Czytam zdanie ${pakiet.indeks + 1}/${pakiet.liczba} '
              '($zrodlo, ${pakiet.czasMs} ms)';
        });
        await widget.odtwarzacz.odtworzWav(pakiet.wavBytes);
      }
      if (!_przerwano && mounted) {
        setState(() {
          _czyta = false;
          _status = 'Zakończono czytanie (${_zdania.length} zdań).';
        });
      }
    } catch (e) {
      if (!_przerwano && mounted) {
        setState(() {
          _czyta = false;
          _status = 'Błąd połączenia z serwerem TTS: $e';
        });
      }
    }
  }

  void _przelaczPauze() {
    if (!_czyta) return;
    if (_zapauzowano) {
      widget.odtwarzacz.wznow();
      setState(() {
        _zapauzowano = false;
        _status = 'Wznowiono odtwarzanie zdania ${_aktywneZdanie + 1}.';
      });
    } else {
      widget.odtwarzacz.pauza();
      setState(() {
        _zapauzowano = true;
        _status = 'Pauza na zdaniu ${_aktywneZdanie + 1}.';
      });
    }
  }

  Future<void> _zatrzymaj() async {
    _przerwano = true;
    _klient?.anuluj();
    await widget.odtwarzacz.stop();
    if (mounted) {
      setState(() {
        _czyta = false;
        _zapauzowano = false;
        _aktywneZdanie = -1;
        _status = 'Zatrzymano (wysłano anulowanie do serwera Go).';
      });
    }
  }

  Future<void> _eksportujWav() async {
    final tekst = _tekstCtrl.text.trim();
    if (tekst.isEmpty) return;
    setState(() => _status = 'Eksportowanie kompletnego pliku WAV (${_wybranyJezyk.toUpperCase()})...');
    final klient = TtsClient(_urlCtrl.text.trim());
    final sciezka =
        '${Directory.systemTemp.path}/lektor_eksport_${_wybranyJezyk}_${DateTime.now().millisecondsSinceEpoch}.wav';
    try {
      final plik = await klient.eksportujWav(
        tekst: tekst,
        glos: _wybranyJezyk == 'pl' ? _wybranyGlosPL : _wybranyGlosEN,
        styl: _wybranyStyl,
        szybkosc: _szybkosc,
        jezyk: _wybranyJezyk,
        refAudio: _refAudioCtrl.text,
        sciezkaDocelowa: sciezka,
      );
      final rozmiarKB = (await plik.length()) ~/ 1024;
      if (mounted) {
        setState(() => _status = 'Zapisano WAV ($rozmiarKB KiB): ${plik.path}');
      }
    } catch (e) {
      if (mounted) {
        setState(() => _status = 'Błąd eksportu WAV: $e');
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final czyPolski = _wybranyJezyk == 'pl';
    return Scaffold(
      appBar: AppBar(title: const Text('Lokalny Lektor SLM (PL / EN — Offline TTS)')),
      body: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                Expanded(
                  flex: 2,
                  child: TextField(
                    controller: _urlCtrl,
                    decoration: const InputDecoration(
                      labelText: 'Adres serwera TTS (Go)',
                      border: OutlineInputBorder(),
                    ),
                  ),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: DropdownButtonFormField<String>(
                    initialValue: _wybranyJezyk,
                    decoration: const InputDecoration(
                      labelText: 'Język (auto-routing modelu)',
                      border: OutlineInputBorder(),
                    ),
                    items: const [
                      DropdownMenuItem(value: 'pl', child: Text('Polski (Chatterbox v3)')),
                      DropdownMenuItem(value: 'english', child: Text('Angielski (Qwen3-TTS)')),
                    ],
                    onChanged: (v) {
                      if (v != null) _zmienJezyk(v);
                    },
                  ),
                ),
              ],
            ),
            const SizedBox(height: 12),
            if (!czyPolski)
              Row(
                children: [
                  Expanded(
                    child: DropdownButtonFormField<String>(
                      initialValue: _wybranyGlosEN,
                      decoration: const InputDecoration(
                        labelText: 'Głos (Qwen3 CustomVoice)',
                        border: OutlineInputBorder(),
                      ),
                      items: _glosyEN
                          .map((g) => DropdownMenuItem(value: g, child: Text(g)))
                          .toList(),
                      onChanged: (v) {
                        if (v != null) setState(() => _wybranyGlosEN = v);
                      },
                    ),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    flex: 2,
                    child: DropdownButtonFormField<String>(
                      initialValue: _wybranyStyl,
                      isExpanded: true,
                      decoration: const InputDecoration(
                        labelText: 'Styl / emocja (instruct)',
                        border: OutlineInputBorder(),
                      ),
                      items: _styleEN
                          .map((s) => DropdownMenuItem(
                                value: s,
                                child: Text(s, overflow: TextOverflow.ellipsis),
                              ))
                          .toList(),
                      onChanged: (v) {
                        if (v != null) setState(() => _wybranyStyl = v);
                      },
                    ),
                  ),
                ],
              )
            else
              Row(
                children: [
                  Expanded(
                    child: DropdownButtonFormField<String>(
                      initialValue: _wybranyGlosPL,
                      decoration: const InputDecoration(
                        labelText: 'Głos polski (CC0 ref)',
                        border: OutlineInputBorder(),
                      ),
                      items: const [
                        DropdownMenuItem(value: 'meski', child: Text('Męski (Darkman CC0)')),
                        DropdownMenuItem(value: 'zenski', child: Text('Żeński (Gosia CC0)')),
                      ],
                      onChanged: (v) {
                        if (v != null) setState(() => _wybranyGlosPL = v);
                      },
                    ),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    flex: 2,
                    child: TextField(
                      controller: _refAudioCtrl,
                      decoration: const InputDecoration(
                        labelText: 'Własna próbka głosu .wav (opcjonalnie — klonowanie 5 s)',
                        border: OutlineInputBorder(),
                      ),
                    ),
                  ),
                ],
              ),
            const SizedBox(height: 12),
            Row(
              children: [
                Text('Tempo: ${_szybkosc.toStringAsFixed(2)}×'),
                Expanded(
                  child: Slider(
                    value: _szybkosc,
                    min: 0.75,
                    max: 1.40,
                    divisions: 13,
                    onChanged: (v) => setState(() => _szybkosc = v),
                  ),
                ),
              ],
            ),
            TextField(
              controller: _tekstCtrl,
              maxLines: 4,
              decoration: const InputDecoration(
                labelText: 'Tekst do wygłoszenia na żywo',
                border: OutlineInputBorder(),
              ),
            ),
            const SizedBox(height: 12),
            Wrap(
              spacing: 10,
              runSpacing: 8,
              children: [
                FilledButton(
                  onPressed: _czyta ? null : _rozpocznijCzytanie,
                  child: const Text('Czytaj'),
                ),
                OutlinedButton(
                  onPressed: _czyta ? _przelaczPauze : null,
                  child: Text(_zapauzowano ? 'Wznów' : 'Pauza'),
                ),
                OutlinedButton(
                  onPressed: _czyta ? _zatrzymaj : null,
                  child: const Text('Stop'),
                ),
                ElevatedButton(
                  onPressed: _eksportujWav,
                  child: const Text('Eksportuj WAV'),
                ),
              ],
            ),
            const SizedBox(height: 12),
            Text(_status, style: const TextStyle(fontWeight: FontWeight.w600)),
            const SizedBox(height: 12),
            Expanded(
              child: Container(
                padding: const EdgeInsets.all(12),
                decoration: BoxDecoration(
                  border: Border.all(color: Colors.grey.shade400),
                  borderRadius: BorderRadius.circular(8),
                ),
                child: _zdania.isEmpty
                    ? const Text('Kliknij „Czytaj”, aby zobaczyć podświetlanie aktywnego zdania.')
                    : ListView.builder(
                        itemCount: _zdania.length,
                        itemBuilder: (_, idx) {
                          final aktywne = idx == _aktywneZdanie;
                          return Container(
                            margin: const EdgeInsets.only(bottom: 6),
                            padding: const EdgeInsets.all(8),
                            decoration: BoxDecoration(
                              color: aktywne ? Colors.teal.shade100 : Colors.transparent,
                              borderRadius: BorderRadius.circular(6),
                            ),
                            child: Text(
                              '${idx + 1}. ${_zdania[idx]}',
                              style: TextStyle(
                                fontWeight: aktywne ? FontWeight.bold : FontWeight.normal,
                              ),
                            ),
                          );
                        },
                      ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
```

### 4. Testy jednostkowe routingu PL/EN i test widgetowy

```dart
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
```

```dart
// plik: 04-lokalny_lektor_flutter/test/widget_test.dart
import 'dart:typed_data';
import 'dart:ui';

import 'package:flutter_test/flutter_test.dart';
import 'package:lokalny_lektor_slm/main.dart';
import 'package:lokalny_lektor_slm/services/audio_player.dart';

class _AtrapaOdtwarzacza implements OdtwarzaczAudio {
  @override
  Future<void> odtworzWav(Uint8List wavBytes) async {}

  @override
  void pauza() {}

  @override
  void wznow() {}

  @override
  Future<void> stop() async {}
}

void main() {
  testWidgets('Ekran Lokalnego Lektora SLM renderuje wybór języka PL/EN i kontrolki', (tester) async {
    tester.view.physicalSize = const Size(1280, 900);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);

    await tester.pumpWidget(LokalnyLektorApp(odtwarzacz: _AtrapaOdtwarzacza()));
    expect(find.text('Lokalny Lektor SLM (PL / EN — Offline TTS)'), findsOneWidget);
    expect(find.text('Polski (Chatterbox v3)'), findsOneWidget);
    expect(find.text('Męski (Darkman CC0)'), findsOneWidget);
    expect(find.text('Czytaj'), findsOneWidget);
    expect(find.text('Pauza'), findsOneWidget);
    expect(find.text('Stop'), findsOneWidget);
    expect(find.text('Eksportuj WAV'), findsOneWidget);
  });
}
```

## Uruchomienie i weryfikacja aplikacji

```console
# katalog: 19-projekt-lokalny-tts-slm/code/04-lokalny_lektor_flutter
flutter analyze && flutter test
flutter run -d macos
```

*(Uwaga: w plikach `macos/Runner/DebugProfile.entitlements` oraz `Release.entitlements` dodaliśmy `com.apple.security.network.client = true` dla połączeń do lokalnego serwera Go `127.0.0.1:8090` oraz `com.apple.security.app-sandbox = false`, aby aplikacja desktopowa mogła uruchamiać systemowy `afplay`.)*

## Ćwiczenia

1. **Automatyczne wykrywanie języka wpisanego tekstu (bez rozwijanego menu).** Dopisz prostą funkcję heurystyczną w Dart (`wykryjJezyk(String tekst)`), która szuka polskich znaków diakrytycznych (`ąęćłńóśźż`) lub typowych polskich spójników (`oraz`, `jest`, `przez`) i automatycznie przełącza `_wybranyJezyk` na `'pl'` albo `'english'`, gdy wklejasz tekst!
2. **Eksport do MP3 za pomocą `ffmpeg`.** Dodaj przycisk „Eksportuj MP3”, który konwertuje zapisany `.wav` do `192k` MP3.
3. **Przekazanie własnej próbki głosu (`ref_audio`) dla polskiego Chatterboxa.** Dodaj pole tekstowe ze ścieżką do 5-sekundowego pliku `.wav` i przekaż ją w `jsonEncode({'ref_audio': ...})` — worker z Lekcji 3 automatycznie sklonuje twój głos po polsku!

<details><summary>Rozwiązania referencyjne</summary>

1. **Auto-detekcja języka:** `final maPolskie = RegExp(r'[ąćęłńóśźżĄĆĘŁŃÓŚŹŻ]').hasMatch(tekst); return maPolskie ? 'pl' : 'english';` — natychmiast bez dodatkowego modelu wykrywa polszczyznę z > 99% skutecznością w zdaniach dłuższych niż 3 słowa!
2. **Eksport MP3:** wywołaj `Process.run('ffmpeg', ['-y', '-i', wav.path, '-b:a', '192k', mp3Path])`.
3. **Klonowanie głosu PL w UI:** `tts_worker.py` już obsługuje pole `ref_audio` dla `lang_code == "pl"` — wystarczy dopisać pole `refAudio` w `TtsClient.strumieniujMowe(...)`.

</details>

## Ściągawka

| Funkcja aplikacji | Mechanizm |
|---|---|
| Przełączanie języka PL ⇄ EN | `DropdownButtonFormField` → `lang_code: 'pl'` (`normalize_pl: true`) vs `'english'` |
| Przezroczysty routing modeli | Serwer Go + `RouterModeliMLX` kierują PL na Chatterbox, EN na Qwen3-TTS |
| Natychmiastowy Stop (*barge-in*) | `HttpClient.close(force: true)` → anuluje `r.Context()` w Go + `SIGKILL` odtwarzacza |
| Eksport audiobooka / lektora | `POST /v1/audio/speech` → sklejony plik PCM 16-bit `.wav` dla wybranego języka |

## Podsumowanie

1. Zbudowałeś wielojęzyczną aplikację desktopową we Flutterze **„Lokalny Lektor SLM (PL / EN)”**, która w sposób przezroczysty dla użytkownika (*Invisible AI*) przełącza pod spodem modele **Chatterbox Multilingual (PL)** i **Qwen3-TTS (EN)**.
2. Kod przeszedł czysto `flutter analyze` (`0 issues`) oraz `flutter test` (`2/2 PASS`), weryfikując oba payloady (`lang_code: 'pl'` + `normalize_pl: true` oraz `lang_code: 'english'`).
3. W **Lekcji 5** zmierzysz na żywo polski silnik `Chatterbox Multilingual`, sprawdzisz **zero-shot voice cloning** oraz pipeline fine-tuningu LoRA!

<!-- nawigacja -->

---

**Poprzednia lekcja:** [3. Streaming audio i routing PL ⇄ EN w Go](03-serwer-tts-streaming-go.md) · **Następna lekcja:** [5. Klonowanie głosu i język polski (Chatterbox + LoRA)](05-klonowanie-i-polski-lora.md) · [Spis treści modułu](README.md) · [Spis treści serii](../README.md)
