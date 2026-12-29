// plik: panel_hitl_flutter/lib/main.dart
import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';

/// Model pojedynczego zadania HITL zwracanego przez GET /v1/hitl serwera Go.
class ZadanieHITL {
  final String id;
  final String docId;
  final String tenantId;
  final String powod;
  final bool zatwierdzone;
  final bool odrzucone;
  final String decyzjaPrzez;
  final String powodDecyzji;

  const ZadanieHITL({
    required this.id,
    required this.docId,
    required this.tenantId,
    required this.powod,
    required this.zatwierdzone,
    this.odrzucone = false,
    required this.decyzjaPrzez,
    this.powodDecyzji = '',
  });

  factory ZadanieHITL.fromJson(Map<String, dynamic> json) {
    return ZadanieHITL(
      id: (json['id'] ?? '') as String,
      docId: (json['doc_id'] ?? '') as String,
      tenantId: (json['tenant_id'] ?? '') as String,
      powod: (json['powod'] ?? '') as String,
      zatwierdzone: (json['zatwierdzone'] ?? false) as bool,
      odrzucone: (json['odrzucone'] ?? false) as bool,
      decyzjaPrzez: (json['decyzja_przez'] ?? '') as String,
      powodDecyzji: (json['powod_decyzji'] ?? '') as String,
    );
  }
}

/// Kontrakt komunikacji z lokalnym serwerem Go (latwy do mockowania w widget testach).
abstract class KlientHITL {
  Future<List<ZadanieHITL>> pobierzZadania();
  Future<String> zatwierdzZadanie(String docId);
  Future<void> odrzucZadanie(String docId, String powod);
}

/// Klient HTTP wykorzystujacy wylacznie wbudowany dart:io HttpClient (zero zewnetrznych zaleznosci).
class HttpKlientHITL implements KlientHITL {
  final String baseUrl;
  final String userId;
  final String tenantId;
  final String roles;

  HttpKlientHITL({
    this.baseUrl = 'http://127.0.0.1:8099',
    this.userId = 'anna.ksiegowosc',
    this.tenantId = 'alfa',
    this.roles = 'ksiegowosc',
  });

  @override
  Future<List<ZadanieHITL>> pobierzZadania() async {
    final klient = HttpClient();
    try {
      final req = await klient.getUrl(Uri.parse('$baseUrl/v1/hitl'));
      req.headers.set('X-User-ID', userId);
      req.headers.set('X-Tenant-ID', tenantId);
      req.headers.set('X-Roles', roles);
      final resp = await req.close();
      final body = await resp.transform(utf8.decoder).join();
      if (resp.statusCode != HttpStatus.ok) {
        throw HttpException('Błąd serwera (${resp.statusCode}): $body');
      }
      final lista = jsonDecode(body) as List<dynamic>;
      return lista
          .map((e) => ZadanieHITL.fromJson(e as Map<String, dynamic>))
          .toList();
    } finally {
      klient.close();
    }
  }

  @override
  Future<String> zatwierdzZadanie(String docId) async {
    final klient = HttpClient();
    try {
      final req = await klient.postUrl(Uri.parse('$baseUrl/v1/hitl/zatwierdz'));
      req.headers.contentType = ContentType.json;
      req.headers.set('X-User-ID', userId);
      req.headers.set('X-Tenant-ID', tenantId);
      req.headers.set('X-Roles', roles);
      req.write(jsonEncode({'doc_id': docId}));
      final resp = await req.close();
      final body = await resp.transform(utf8.decoder).join();
      if (resp.statusCode != HttpStatus.ok) {
        throw HttpException('Odmowa zatwierdzenia (${resp.statusCode}): $body');
      }
      final mapa = jsonDecode(body) as Map<String, dynamic>;
      return (mapa['status_erp'] ?? 'OK') as String;
    } finally {
      klient.close();
    }
  }

  @override
  Future<void> odrzucZadanie(String docId, String powod) async {
    final klient = HttpClient();
    try {
      final req = await klient.postUrl(Uri.parse('$baseUrl/v1/hitl/odrzuc'));
      req.headers.contentType = ContentType.json;
      req.headers.set('X-User-ID', userId);
      req.headers.set('X-Tenant-ID', tenantId);
      req.headers.set('X-Roles', roles);
      req.write(jsonEncode({'doc_id': docId, 'powod': powod}));
      final resp = await req.close();
      final body = await resp.transform(utf8.decoder).join();
      if (resp.statusCode != HttpStatus.ok) {
        throw HttpException('Odmowa odrzucenia (${resp.statusCode}): $body');
      }
    } finally {
      klient.close();
    }
  }
}

void main() {
  runApp(PanelHITLApp(klient: HttpKlientHITL()));
}

class PanelHITLApp extends StatelessWidget {
  final KlientHITL klient;

  const PanelHITLApp({super.key, required this.klient});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Panel Zatwierdzeń HITL (On-Premise)',
      theme: ThemeData(colorSchemeSeed: Colors.indigo, useMaterial3: true),
      home: EkranZatwierdzenHITL(klient: klient),
    );
  }
}

class EkranZatwierdzenHITL extends StatefulWidget {
  final KlientHITL klient;

  const EkranZatwierdzenHITL({super.key, required this.klient});

  @override
  State<EkranZatwierdzenHITL> createState() => _EkranZatwierdzenHITLState();
}

class _EkranZatwierdzenHITLState extends State<EkranZatwierdzenHITL> {
  List<ZadanieHITL> _zadania = const [];
  bool _ladowanie = true;
  String? _komunikat;
  String? _blad;

  @override
  void initState() {
    super.initState();
    _odswiez();
  }

  Future<void> _odswiez() async {
    setState(() {
      _ladowanie = true;
      _blad = null;
    });
    try {
      final pobrane = await widget.klient.pobierzZadania();
      if (!mounted) return;
      setState(() {
        _zadania = pobrane;
        _ladowanie = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _blad = 'Nie udało się połączyć z lokalnym backendem Go: $e';
        _ladowanie = false;
      });
    }
  }

  Future<void> _zatwierdz(String docId) async {
    setState(() {
      _blad = null;
      _komunikat = null;
    });
    try {
      final statusErp = await widget.klient.zatwierdzZadanie(docId);
      if (!mounted) return;
      setState(() {
        _komunikat = 'Zatwierdzono $docId (ERP: $statusErp).';
      });
      await _odswiez();
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _blad = 'Błąd zatwierdzania $docId: $e';
      });
    }
  }

  Future<void> _odrzuc(String docId) async {
    setState(() {
      _blad = null;
      _komunikat = null;
    });
    try {
      await widget.klient.odrzucZadanie(docId, 'odrzucono ręcznie w panelu HITL');
      if (!mounted) return;
      setState(() {
        _komunikat = 'Odrzucono $docId (eksport do ERP zablokowany).';
      });
      await _odswiez();
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _blad = 'Błąd odrzucania $docId: $e';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: const Text('Panel Zatwierdzeń HITL (On-Premise)'),
        actions: [
          IconButton(
            tooltip: 'Odśwież kolejkę',
            onPressed: _odswiez,
            icon: const Icon(Icons.refresh),
          ),
        ],
      ),
      body: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (_komunikat != null)
              Card(
                color: Colors.green.shade50,
                child: Padding(
                  padding: const EdgeInsets.all(12),
                  child: Text(_komunikat!),
                ),
              ),
            if (_blad != null)
              Card(
                color: Colors.red.shade50,
                child: Padding(
                  padding: const EdgeInsets.all(12),
                  child: Text(_blad!),
                ),
              ),
            const SizedBox(height: 8),
            Expanded(
              child: _ladowanie
                  ? const Center(child: CircularProgressIndicator())
                  : _zadania.isEmpty
                      ? const Center(child: Text('Brak zadań oczekujących w kolejce HITL.'))
                      : ListView.separated(
                          itemCount: _zadania.length,
                          separatorBuilder: (_, __) => const SizedBox(height: 8),
                          itemBuilder: (context, index) {
                            final z = _zadania[index];
                            return Card(
                              child: ListTile(
                                title: Text('${z.docId} (najemca: ${z.tenantId})'),
                                subtitle: Text(
                                  z.odrzucone && z.powodDecyzji.isNotEmpty
                                      ? '${z.powod}\nPowód odrzucenia: ${z.powodDecyzji}'
                                      : z.powod,
                                ),
                                trailing: z.zatwierdzone
                                    ? Chip(label: Text('Zatwierdzone (${z.decyzjaPrzez})'))
                                    : z.odrzucone
                                        ? Chip(
                                            backgroundColor: Colors.red.shade50,
                                            label: Text('Odrzucone (${z.decyzjaPrzez})'),
                                          )
                                        : Row(
                                            mainAxisSize: MainAxisSize.min,
                                            children: [
                                              OutlinedButton(
                                                onPressed: () => _odrzuc(z.docId),
                                                child: const Text('Odrzuć'),
                                              ),
                                              const SizedBox(width: 8),
                                              FilledButton(
                                                onPressed: () => _zatwierdz(z.docId),
                                                child: const Text('Zatwierdź i wyślij do ERP'),
                                              ),
                                            ],
                                          ),
                              ),
                            );
                          },
                        ),
            ),
          ],
        ),
      ),
    );
  }
}
