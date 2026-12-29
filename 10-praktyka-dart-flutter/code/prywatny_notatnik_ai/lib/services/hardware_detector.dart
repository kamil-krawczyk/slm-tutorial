// plik: prywatny_notatnik_ai/lib/services/hardware_detector.dart
import 'dart:io';

/// Rekomendacja modelu Commercial-Safe (Apache 2.0) dopasowana do pamięci RAM urządzenia.
class ProfilSprzetu {
  const ProfilSprzetu({
    required this.nazwaProfilu,
    required this.pamiecRamGiB,
    required this.rekomendowanyModel,
    required this.plikGguf,
    required this.oknoKontekstowe,
    required this.uzasadnienie,
  });

  final String nazwaProfilu;
  final double pamiecRamGiB;
  final String rekomendowanyModel;
  final String plikGguf;
  final int oknoKontekstowe;
  final String uzasadnienie;
}

/// DobierzProfilNaPodstawieRam mapuje całkowitą pamięć RAM (GiB) na bezpieczny model GGUF.
ProfilSprzetu dobierzProfilNaPodstawieRam(double ramGiB) {
  if (ramGiB < 12.0) {
    return ProfilSprzetu(
      nazwaProfilu: 'NEO (<= 8 GB RAM)',
      pamiecRamGiB: ramGiB,
      rekomendowanyModel: 'speakleash/Bielik-1.5B-v3.0-Instruct-GGUF',
      plikGguf: 'Bielik-1.5B-v3.0-Instruct.Q8_0.gguf',
      oknoKontekstowe: 4096,
      uzasadnienie:
          'Mały budżet pamięci (~1,6 GiB wag + ciasne okno 4k) chroni przed swappingiem i OOM.',
    );
  }
  if (ramGiB < 28.0) {
    return ProfilSprzetu(
      nazwaProfilu: 'STANDARD (16–24 GB RAM)',
      pamiecRamGiB: ramGiB,
      rekomendowanyModel: 'Qwen/Qwen3-4B-GGUF',
      plikGguf: 'Qwen3-4B-Q4_K_M.gguf',
      oknoKontekstowe: 8192,
      uzasadnienie:
          'Optymalny balans szybkości i jakości JSON (2,32 GiB wag + okno 8k).',
    );
  }
  return ProfilSprzetu(
    nazwaProfilu: 'PRO (32–48+ GB RAM)',
    pamiecRamGiB: ramGiB,
    rekomendowanyModel: 'Qwen/Qwen3-14B-GGUF',
    plikGguf: 'Qwen3-14B-Q4_K_M.gguf',
    oknoKontekstowe: 16384,
    uzasadnienie:
        'Duża pamięć zunifikowana pozwala uruchomić model 14B (8,38 GiB) z szerokim kontekstem 16k.',
  );
}

/// WykryjPamiecRamGiB odczytuje całkowitą pamięć RAM na macOS i Linux bez zewnętrznych pluginów.
Future<double> wykryjPamiecRamGiB() async {
  try {
    if (Platform.isMacOS) {
      final wynik = await Process.run('sysctl', ['-n', 'hw.memsize']);
      if (wynik.exitCode == 0) {
        final bajty = int.tryParse(wynik.stdout.toString().trim());
        if (bajty != null && bajty > 0) {
          return bajty / (1024 * 1024 * 1024);
        }
      }
    } else if (Platform.isLinux) {
      final plik = File('/proc/meminfo');
      if (await plik.exists()) {
        final linie = await plik.readAsLines();
        for (final l in linie) {
          if (l.startsWith('MemTotal:')) {
            final czesci = l.split(RegExp(r'\s+'));
            if (czesci.length >= 2) {
              final kib = int.tryParse(czesci[1]);
              if (kib != null && kib > 0) {
                return kib / (1024 * 1024);
              }
            }
          }
        }
      }
    }
  } on ProcessException {
    // W środowiskach z ograniczonym sandboxem zwracamy bezpieczny profil bazowy 8 GB.
    return 8.0;
  } on FileSystemException {
    return 8.0;
  }
  return 8.0;
}
