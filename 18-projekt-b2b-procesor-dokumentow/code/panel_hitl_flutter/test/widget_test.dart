// plik: panel_hitl_flutter/test/widget_test.dart
import 'package:flutter_test/flutter_test.dart';
import 'package:panel_hitl_flutter/main.dart';

class _MockKlientHITL implements KlientHITL {
  final List<ZadanieHITL> _lista;
  final bool rzucBlad;

  _MockKlientHITL(this._lista, {this.rzucBlad = false});

  @override
  Future<List<ZadanieHITL>> pobierzZadania() async {
    if (rzucBlad) {
      throw Exception('Connection refused');
    }
    return List<ZadanieHITL>.from(_lista);
  }

  @override
  Future<String> zatwierdzZadanie(String docId) async {
    final idx = _lista.indexWhere((z) => z.docId == docId);
    if (idx != -1) {
      final stary = _lista[idx];
      _lista[idx] = ZadanieHITL(
        id: stary.id,
        docId: stary.docId,
        tenantId: stary.tenantId,
        powod: stary.powod,
        zatwierdzone: true,
        decyzjaPrzez: 'anna.ksiegowosc',
      );
    }
    return 'WYEKSPORTOWANO';
  }

  @override
  Future<void> odrzucZadanie(String docId, String powod) async {
    final idx = _lista.indexWhere((z) => z.docId == docId);
    if (idx != -1) {
      final stary = _lista[idx];
      _lista[idx] = ZadanieHITL(
        id: stary.id,
        docId: stary.docId,
        tenantId: stary.tenantId,
        powod: stary.powod,
        zatwierdzone: false,
        odrzucone: true,
        decyzjaPrzez: 'anna.ksiegowosc',
        powodDecyzji: powod,
      );
    }
  }
}

void main() {
  testWidgets('wyswietla kolejke HITL i zatwierdza fakture po kliknieciu', (tester) async {
    final mock = _MockKlientHITL([
      const ZadanieHITL(
        id: 'HITL-FV-2026-101',
        docId: 'FV-2026-101',
        tenantId: 'alfa',
        powod: 'kwota 2450000 gr przekracza limit PO 2000000 gr',
        zatwierdzone: false,
        decyzjaPrzez: '',
      ),
    ]);

    await tester.pumpWidget(PanelHITLApp(klient: mock));
    await tester.pumpAndSettle();

    expect(find.text('FV-2026-101 (najemca: alfa)'), findsOneWidget);
    expect(find.text('Zatwierdź i wyślij do ERP'), findsOneWidget);

    await tester.tap(find.text('Zatwierdź i wyślij do ERP'));
    await tester.pumpAndSettle();

    expect(find.text('Zatwierdzono FV-2026-101 (ERP: WYEKSPORTOWANO).'), findsOneWidget);
    expect(find.text('Zatwierdzone (anna.ksiegowosc)'), findsOneWidget);
  });

  testWidgets('wyswietla czytelny komunikat przy braku polaczenia z serwerem Go', (tester) async {
    final mock = _MockKlientHITL(const [], rzucBlad: true);

    await tester.pumpWidget(PanelHITLApp(klient: mock));
    await tester.pumpAndSettle();

    expect(find.textContaining('Nie udało się połączyć z lokalnym backendem Go'), findsOneWidget);
  });

  testWidgets('odrzuca fakture po kliknieciu przycisku Odrzuc', (tester) async {
    final mock = _MockKlientHITL([
      const ZadanieHITL(
        id: 'HITL-FV-2026-102',
        docId: 'FV-2026-102',
        tenantId: 'alfa',
        powod: 'kwota 620000 gr przekracza limit PO 500000 gr',
        zatwierdzone: false,
        decyzjaPrzez: '',
      ),
    ]);

    await tester.pumpWidget(PanelHITLApp(klient: mock));
    await tester.pumpAndSettle();

    expect(find.text('Odrzuć'), findsOneWidget);

    await tester.tap(find.text('Odrzuć'));
    await tester.pumpAndSettle();

    expect(find.text('Odrzucono FV-2026-102 (eksport do ERP zablokowany).'), findsOneWidget);
    expect(find.text('Odrzucone (anna.ksiegowosc)'), findsOneWidget);
  });
}
