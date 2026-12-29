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
