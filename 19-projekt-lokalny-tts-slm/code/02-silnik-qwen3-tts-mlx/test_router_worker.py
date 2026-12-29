# plik: 02-silnik-qwen3-tts-mlx/test_router_worker.py
"""Testy jednostkowe dynamicznego routera modeli PL <-> EN, wyboru głosu PL i zarządzania RAM."""

import unittest

from tts_worker import RouterModeliMLX, normalizuj_kod_jezyka, wybierz_ref_audio_pl


class TestRouterModeliMLX(unittest.TestCase):
    def test_normalizacja_kodow_jezyka_i_wybor_glosu_pl(self) -> None:
        self.assertEqual(normalizuj_kod_jezyka("pl"), "pl")
        self.assertEqual(normalizuj_kod_jezyka("Polski"), "pl")
        self.assertEqual(normalizuj_kod_jezyka("en"), "english")
        self.assertEqual(normalizuj_kod_jezyka("english"), "english")

        self.assertEqual(wybierz_ref_audio_pl("meski", None, "/r/m.wav", "/r/z.wav"), "/r/m.wav")
        self.assertEqual(wybierz_ref_audio_pl("zenski", None, "/r/m.wav", "/r/z.wav"), "/r/z.wav")
        self.assertEqual(wybierz_ref_audio_pl("zenski", "/moj/glos.wav", "/r/m.wav", "/r/z.wav"), "/moj/glos.wav")

    def test_tryb_lazy_zwalnia_poprzedni_model_dla_neo(self) -> None:
        wyczyszczenia = 0

        def czysc() -> None:
            nonlocal wyczyszczenia
            wyczyszczenia += 1

        router = RouterModeliMLX(
            model_en="qwen3-en",
            model_pl="chatterbox-v3-pl",
            ram_mode="lazy",
            loader=lambda mid: f"stub:{mid}",
            czysciciel_pamieci=czysc,
        )
        kod1, mid1, _ = router.pobierz_model("pl")
        self.assertEqual((kod1, mid1), ("pl", "chatterbox-v3-pl"))
        self.assertEqual(router.stan()["loaded_models"], ["chatterbox-v3-pl"])
        self.assertEqual(wyczyszczenia, 0)

        # Przełączenie PL -> EN w trybie lazy (NEO 8 GB) musi zwolnić model PL przed ładowaniem EN
        kod2, mid2, _ = router.pobierz_model("english")
        self.assertEqual((kod2, mid2), ("english", "qwen3-en"))
        self.assertEqual(router.stan()["loaded_models"], ["qwen3-en"])
        self.assertEqual(wyczyszczenia, 1)

    def test_tryb_preload_trzyma_oba_modele_dla_pro(self) -> None:
        router = RouterModeliMLX(
            model_en="qwen3-en",
            model_pl="chatterbox-v3-pl",
            ram_mode="preload",
            loader=lambda mid: f"stub:{mid}",
            czysciciel_pamieci=lambda: None,
        )
        router.zaladuj_wstepnie()
        self.assertEqual(sorted(router.stan()["loaded_models"]), ["chatterbox-v3-pl", "qwen3-en"])


if __name__ == "__main__":
    unittest.main()
