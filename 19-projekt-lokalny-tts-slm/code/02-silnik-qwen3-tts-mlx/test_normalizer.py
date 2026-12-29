# plik: 02-silnik-qwen3-tts-mlx/test_normalizer.py
"""Testy jednostkowe normalizatora polskiego tekstu pod TTS."""

import unittest

from normalizer import liczba_slownie, normalizuj_tekst_pl


class TestNormalizerPL(unittest.TestCase):
    def test_liczby_graniczne(self) -> None:
        self.assertEqual(liczba_slownie(0), "zero")
        self.assertEqual(liczba_slownie(14), "czternaście")
        self.assertEqual(liczba_slownie(2026), "dwa tysiące dwadzieścia sześć")
        self.assertEqual(liczba_slownie(1500), "tysiąc pięćset")
        self.assertEqual(liczba_slownie(-14), "minus czternaście")

    def test_daty_w_dopelniaczu_i_skroty(self) -> None:
        wej = "Dnia 15.03.2026 faktura wzrosła o 23%, tj. 1200 PLN (np. 8 GB RAM)."
        wyj = normalizuj_tekst_pl(wej)
        self.assertIn("piętnastego marca dwa tysiące dwudziestego szóstego", wyj)
        self.assertIn("dwadzieścia trzy procent", wyj)
        self.assertIn("to jest", wyj)
        self.assertIn("tysiąc dwieście złotych", wyj)
        self.assertIn("na przykład osiem gigabajtów RAM", wyj)

    def test_miejscownik_po_w_oraz_pauzy_w_skrotach(self) -> None:
        wyj = normalizuj_tekst_pl(
            "Działa w 100% offline i mieści się w 8 GB pamięci. Licencje Apache 2.0 i MIT, koszt do 0 PLN, zero API."
        )
        self.assertIn("w stu procentach offline", wyj)
        self.assertIn("w ośmiu gigabajtach pamięci", wyj)
        self.assertIn("Apacz dwa zero i, Em, Aj, Ti", wyj)
        self.assertIn("do zera złotych", wyj)
        self.assertIn("Ej, Pi, Aj", wyj)

    def test_bledny_miesiac_nie_psuje_tekstu(self) -> None:
        self.assertIn("99.13.2026", normalizuj_tekst_pl("Kod 99.13.2026"))
        self.assertEqual(normalizuj_tekst_pl("Stanowisko numer 5."), "Stanowisko numer pięć.")


if __name__ == "__main__":
    unittest.main()
