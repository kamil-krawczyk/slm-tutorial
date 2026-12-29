// plik: prywatny_notatnik_ai/test/widget_test.dart
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import 'package:prywatny_notatnik_ai/main.dart';
import 'package:prywatny_notatnik_ai/services/hardware_detector.dart';

void main() {
  testWidgets('Widget PrywatnyNotatnikApp dodaje notatke i wyswietla profil RAM', (tester) async {
    tester.view.physicalSize = const Size(1280, 900);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      PrywatnyNotatnikApp(
        poczatkowyProfil: dobierzProfilNaPodstawieRam(48.0),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.textContaining('PRO (32–48+ GB RAM)'), findsOneWidget);
    expect(find.text('Spotkanie wdrożeniowe RAG'), findsWidgets);

    await tester.enterText(find.byKey(const Key('pole_tytul')), 'Nowa notatka Flutter');
    await tester.enterText(find.byKey(const Key('pole_tresc')), 'Test działania aplikacji offline.');
    await tester.tap(find.byKey(const Key('przycisk_dodaj')));
    await tester.pumpAndSettle();

    expect(find.text('Nowa notatka Flutter'), findsWidgets);
  });
}
