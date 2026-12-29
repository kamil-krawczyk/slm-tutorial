// plik: prywatny_notatnik_ai/lib/main.dart
import 'package:material_ui/material_ui.dart';

import 'services/hardware_detector.dart';
import 'services/slm_client.dart';

void main() {
  runApp(const PrywatnyNotatnikApp());
}

/// Główny widget aplikacji offline-first „Prywatny Notatnik AI”.
class PrywatnyNotatnikApp extends StatelessWidget {
  const PrywatnyNotatnikApp({super.key, this.poczatkowyProfil});

  final ProfilSprzetu? poczatkowyProfil;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Prywatny Notatnik AI (Offline-First)',
      debugShowCheckedModeBanner: false,
      theme: ThemeData(
        colorSchemeSeed: Colors.indigo,
        useMaterial3: true,
      ),
      home: EkranNotatnika(poczatkowyProfil: poczatkowyProfil),
    );
  }
}

class EkranNotatnika extends StatefulWidget {
  const EkranNotatnika({super.key, this.poczatkowyProfil});

  final ProfilSprzetu? poczatkowyProfil;

  @override
  State<EkranNotatnika> createState() => _EkranNotatnikaState();
}

class _EkranNotatnikaState extends State<EkranNotatnika> {
  final _kontrolerUrl = TextEditingController(text: 'http://127.0.0.1:8080');
  final _kontrolerSzukaj = TextEditingController();
  final _kontrolerTytul = TextEditingController();
  final _kontrolerTresc = TextEditingController();

  ProfilSprzetu? _profil;
  bool _przetwarzanie = false;
  String _komunikat = 'Gotowy (tryb offline-first).';

  final List<Notatka> _notatki = [
    Notatka(
      id: 'n1',
      tytul: 'Spotkanie wdrożeniowe RAG',
      tresc:
          'Ustaliliśmy przejście na lokalny serwer llama-server w biurze. Budżet RAM 48 GB pozwala na Qwen3-14B oraz lokalny reranker bge-reranker-v2-m3.',
      streszczenie: 'Decyzja o lokalnym wdrożeniu RAG z Qwen3-14B i rerankerem.',
      tagi: const ['rag', 'on-premise', 'sprzęt'],
    ),
    Notatka(
      id: 'n2',
      tytul: 'Wymagania RODO dla faktur',
      tresc:
          'Żadne numery PESEL, NIP ani IBAN nie mogą opuszczać sieci firmy. Wdrażamy lokalny Privacy Proxy przed logowaniem zdarzeń.',
      streszczenie: 'Obowiązkowa lokalna anonimizacja PII przed wysyłką danych.',
      tagi: const ['rodo', 'pii', 'bezpieczeństwo'],
    ),
  ];

  List<String> _widoczneIds = ['n1', 'n2'];
  String _wybraneId = 'n1';

  @override
  void initState() {
    super.initState();
    _wczytajProfilSprzetu();
  }

  Future<void> _wczytajProfilSprzetu() async {
    if (widget.poczatkowyProfil != null) {
      setState(() => _profil = widget.poczatkowyProfil);
      return;
    }
    final ram = await wykryjPamiecRamGiB();
    if (!mounted) return;
    setState(() => _profil = dobierzProfilNaPodstawieRam(ram));
  }

  Future<void> _filtrujNotatki(String fraza) async {
    final surowe = _notatki
        .map((n) => {'id': n.id, 'tytul': n.tytul, 'tresc': n.tresc, 'tagi': n.tagi})
        .toList();
    final ids = await wyszukajNotatkiWIsolate(fraza, surowe);
    if (!mounted) return;
    setState(() => _widoczneIds = ids);
  }

  void _dodajNotatke() {
    final tytul = _kontrolerTytul.text.trim();
    final tresc = _kontrolerTresc.text.trim();
    if (tytul.isEmpty || tresc.isEmpty) {
      setState(() => _komunikat = 'Wpisz tytuł i treść nowej notatki.');
      return;
    }
    final noweId = 'n${DateTime.now().millisecondsSinceEpoch}';
    final nowa = Notatka(id: noweId, tytul: tytul, tresc: tresc);
    setState(() {
      _notatki.insert(0, nowa);
      _wybraneId = noweId;
      _widoczneIds = _notatki.map((e) => e.id).toList();
      _kontrolerTytul.clear();
      _kontrolerTresc.clear();
      _komunikat = 'Dodano lokalną notatkę „$tytul”.';
    });
  }

  Future<void> _analizujWybranaPrzezSlm() async {
    final indeks = _notatki.indexWhere((n) => n.id == _wybraneId);
    if (indeks < 0) return;
    final notatka = _notatki[indeks];

    setState(() {
      _przetwarzanie = true;
      _komunikat = 'Analizuję lokalnie w ${_kontrolerUrl.text.trim()}...';
    });

    try {
      final klient = SlmClient(
        bazaUrl: _kontrolerUrl.text.trim(),
        model: _profil?.rekomendowanyModel ?? 'Qwen/Qwen3-4B-GGUF:Q4_K_M',
      );
      final wynik = await klient.analizujNotatke(notatka.tytul, notatka.tresc);
      if (!mounted) return;
      setState(() {
        _notatki[indeks] = notatka.kopiaZ(
          streszczenie: wynik.streszczenie,
          tagi: wynik.tagi,
        );
        _komunikat = 'Zaktualizowano streszczenie i ${wynik.tagi.length} tagi (100% lokalnie).';
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _komunikat =
            'Brak połączenia z lokalnym serwerem (${_kontrolerUrl.text.trim()}). Uruchom llama-server! Szczegóły: $e';
      });
    } finally {
      if (mounted) {
        setState(() => _przetwarzanie = false);
      }
    }
  }

  @override
  void dispose() {
    _kontrolerUrl.dispose();
    _kontrolerSzukaj.dispose();
    _kontrolerTytul.dispose();
    _kontrolerTresc.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final profil = _profil;
    final wybrana = _notatki.firstWhere(
      (n) => n.id == _wybraneId,
      orElse: () => _notatki.first,
    );
    final widoczne = _notatki.where((n) => _widoczneIds.contains(n.id)).toList();

    return Scaffold(
      appBar: AppBar(
        title: const Text('Prywatny Notatnik AI (Offline-First)'),
        bottom: PreferredSize(
          preferredSize: const Size.fromHeight(36),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
            child: Row(
              children: [
                const Icon(Icons.memory, size: 18),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    profil == null
                        ? 'Wykrywanie pamięci RAM...'
                        : 'Sprzęt: ${profil.pamiecRamGiB.toStringAsFixed(0)} GiB RAM • ${profil.nazwaProfilu} • Model: ${profil.plikGguf} (ctx ${profil.oknoKontekstowe})',
                    overflow: TextOverflow.ellipsis,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
      body: Row(
        children: [
          SizedBox(
            width: 300,
            child: Column(
              children: [
                Padding(
                  padding: const EdgeInsets.all(12),
                  child: TextField(
                    key: const Key('pole_szukaj'),
                    controller: _kontrolerSzukaj,
                    decoration: const InputDecoration(
                      labelText: 'Szukaj w notatkach (Isolate)',
                      prefixIcon: Icon(Icons.search),
                      border: OutlineInputBorder(),
                    ),
                    onChanged: _filtrujNotatki,
                  ),
                ),
                Expanded(
                  child: ListView.builder(
                    itemCount: widoczne.length,
                    itemBuilder: (context, idx) {
                      final n = widoczne[idx];
                      return ListTile(
                        selected: n.id == wybrana.id,
                        title: Text(n.tytul),
                        subtitle: Text(
                          n.tagi.isEmpty ? 'Bez tagów' : n.tagi.map((t) => '#$t').join(' '),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                        ),
                        onTap: () => setState(() => _wybraneId = n.id),
                      );
                    },
                  ),
                ),
              ],
            ),
          ),
          const VerticalDivider(width: 1),
          Expanded(
            child: ListView(
              padding: const EdgeInsets.all(16),
              children: [
                TextField(
                  controller: _kontrolerUrl,
                  decoration: const InputDecoration(
                    labelText: 'Adres lokalnego / LAN serwera llama-server',
                    border: OutlineInputBorder(),
                  ),
                ),
                const SizedBox(height: 16),
                Card(
                  child: Padding(
                    padding: const EdgeInsets.all(16),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(wybrana.tytul, style: Theme.of(context).textTheme.titleLarge),
                        const SizedBox(height: 8),
                        Text(wybrana.tresc),
                        const SizedBox(height: 12),
                        if (wybrana.streszczenie.isNotEmpty)
                          Text('Streszczenie AI: ${wybrana.streszczenie}',
                              style: const TextStyle(fontWeight: FontWeight.w600)),
                        const SizedBox(height: 8),
                        Wrap(
                          spacing: 8,
                          children: wybrana.tagi.map((t) => Chip(label: Text('#$t'))).toList(),
                        ),
                        const SizedBox(height: 12),
                        FilledButton.icon(
                          onPressed: _przetwarzanie ? null : _analizujWybranaPrzezSlm,
                          icon: const Icon(Icons.auto_awesome),
                          label: Text(_przetwarzanie ? 'Przetwarzam...' : 'Taguj i streść lokalnie'),
                        ),
                      ],
                    ),
                  ),
                ),
                const SizedBox(height: 16),
                const Text('Nowa notatka lokalna', style: TextStyle(fontWeight: FontWeight.bold)),
                const SizedBox(height: 8),
                TextField(
                  key: const Key('pole_tytul'),
                  controller: _kontrolerTytul,
                  decoration: const InputDecoration(labelText: 'Tytuł', border: OutlineInputBorder()),
                ),
                const SizedBox(height: 8),
                TextField(
                  key: const Key('pole_tresc'),
                  controller: _kontrolerTresc,
                  maxLines: 3,
                  decoration: const InputDecoration(labelText: 'Treść notatki', border: OutlineInputBorder()),
                ),
                const SizedBox(height: 8),
                ElevatedButton(
                  key: const Key('przycisk_dodaj'),
                  onPressed: _dodajNotatke,
                  child: const Text('Zapisz notatkę offline'),
                ),
                const SizedBox(height: 12),
                Text(_komunikat, style: Theme.of(context).textTheme.bodySmall),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
