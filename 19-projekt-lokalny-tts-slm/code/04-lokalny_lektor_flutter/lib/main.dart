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
