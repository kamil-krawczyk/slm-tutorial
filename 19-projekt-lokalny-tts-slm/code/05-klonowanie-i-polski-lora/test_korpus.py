# plik: 05-klonowanie-i-polski-lora/test_korpus.py
"""Testy jednostkowe walidacji i podziału polskiego korpusu pod LoRA TTS."""

import tempfile
import unittest
import wave
from pathlib import Path

from przygotuj_korpus_pl import zbuduj_korpus_jsonl


def _utworz_wav(sciezka: Path, sekundy: float, sr: int = 24000, ch: int = 1) -> None:
    liczba_klatek = int(sekundy * sr)
    with wave.open(str(sciezka), "wb") as wf:
        wf.setnchannels(ch)
        wf.setsampwidth(2)
        wf.setframerate(sr)
        wf.writeframes(b"\x00\x00" * liczba_klatek * ch)


class TestKorpusPL(unittest.TestCase):
    def test_waliduje_i_dzieli_korpus(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            ok1 = root / "ok1.wav"
            ok2 = root / "ok2.wav"
            zly_sr = root / "zly_sr.wav"
            za_krotki = root / "krotki.wav"

            _utworz_wav(ok1, 3.0, sr=24000, ch=1)
            _utworz_wav(ok2, 4.5, sr=24000, ch=1)
            _utworz_wav(zly_sr, 3.0, sr=16000, ch=1)
            _utworz_wav(za_krotki, 0.4, sr=24000, ch=1)

            poprawne, odrzucone = zbuduj_korpus_jsonl(
                [
                    (ok1, "Dnia 15.03.2026 uruchamiamy model 8 GB."),
                    (ok2, "Lokalny lektor działa w 100% offline."),
                    (zly_sr, "Ten plik ma złe próbkowanie 16 kHz."),
                    (za_krotki, "Za krótkie nagranie."),
                ],
                root / "out",
            )
            self.assertEqual(len(poprawne), 2)
            self.assertEqual(len(odrzucone), 2)
            self.assertIn("osiem gigabajtów", poprawne[0].text)
            self.assertTrue((root / "out" / "train.jsonl").exists())
            self.assertTrue((root / "out" / "valid.jsonl").exists())


if __name__ == "__main__":
    unittest.main()
