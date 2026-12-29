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
