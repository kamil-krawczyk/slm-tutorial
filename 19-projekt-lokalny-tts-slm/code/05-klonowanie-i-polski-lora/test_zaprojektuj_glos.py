# plik: 05-klonowanie-i-polski-lora/test_zaprojektuj_glos.py
"""Testy jednostkowe słownika wymowy SIP oraz łańcucha masteringu z zaprojektuj_glos_pl.py."""

import unittest

from zaprojektuj_glos_pl import normalizuj_komunikat_sip, zbuduj_filtr_mastering_sip


class TestZaprojektujGlosSIP(unittest.TestCase):
    def test_normalizuje_nazwy_stacji_i_skroty_przewoznikow(self) -> None:
        wej = "Następna stacja: Rondo ONZ. Przesiadka na M2, SKM i PKP, kierunek pl. Wilsona oraz al. Jerozolimskie."
        wyj = normalizuj_komunikat_sip(wej)
        self.assertIn("O En Zet", wyj)
        self.assertIn("Em dwa", wyj)
        self.assertIn("Es Ka Em", wyj)
        self.assertIn("Pe Ka Pe", wyj)
        self.assertIn("plac Łilsona", wyj)
        self.assertIn("Aleje Jerozolimskie", wyj)

    def test_obsuguje_wlasny_slownik_operatora(self) -> None:
        wyj = normalizuj_komunikat_sip(
            "Następny przystanek: WKD Śródmieście, peron 2, tor 4.",
            slownik_wlasny={r"\bWKD\b": "Wu Ka De"},
        )
        self.assertIn("Wu Ka De Śródmieście", wyj)
        self.assertIn("peron drugi, tor czwarty.", wyj)

    def test_lancuch_masteringu_sip_zawiera_kluczowe_filtry(self) -> None:
        filtr = zbuduj_filtr_mastering_sip()
        self.assertIn("highpass=f=85", filtr)
        self.assertIn("equalizer=f=3200", filtr)
        self.assertIn("acompressor=", filtr)
        self.assertIn("loudnorm=I=-14", filtr)


if __name__ == "__main__":
    unittest.main()
