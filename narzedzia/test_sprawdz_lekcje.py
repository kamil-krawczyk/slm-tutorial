#!/usr/bin/env python3
"""Testy jednostkowe walidatora sprawdz_lekcje.py."""

from __future__ import annotations

import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from sprawdz_lekcje import sprawdz_plik


POPRAWNA_LEKCJA = """---
id: "01"
title: "Testowa lekcja"
difficulty: "beginner"
section: "01-test"
prerequisites: []
---

# 1. Testowa lekcja

## Informacje o module

Opis. Link do [sekcji](#1-kod).

## 1. Kod

```go
// plik: hello.go
package main

import "fmt"

func main() {
\tfmt.Println("cześć")
}
```

## Ćwiczenia

1. Uruchom program.

<details><summary>Rozwiązania referencyjne</summary>

Gotowe.

</details>

## Ściągawka

| A | B |
|---|---|
| 1 | 2 |

## Podsumowanie

1. Wniosek.
"""

POPRAWNY_KOD = """// plik: hello.go
package main

import "fmt"

func main() {
\tfmt.Println("cześć")
}
"""


class TestSprawdzLekcje(unittest.TestCase):
    def _przygotuj(self, tresc_md: str, tresc_kodu: str | None = POPRAWNY_KOD) -> tuple[Path, Path]:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        korzen = Path(tmp.name)
        lekcja = korzen / "01-test.md"
        lekcja.write_text(tresc_md, encoding="utf-8")
        if tresc_kodu is not None:
            kod_dir = korzen / "code"
            kod_dir.mkdir()
            (kod_dir / "hello.go").write_text(tresc_kodu, encoding="utf-8")
        return korzen, lekcja

    def test_poprawna_lekcja_przechodzi(self) -> None:
        korzen, lekcja = self._przygotuj(POPRAWNA_LEKCJA)
        bledy = sprawdz_plik(lekcja, korzen, {})
        self.assertEqual(bledy, [])

    def test_wykrywa_roznice_w_kodzie(self) -> None:
        korzen, lekcja = self._przygotuj(
            POPRAWNA_LEKCJA, POPRAWNY_KOD.replace("cześć", "hej")
        )
        bledy = sprawdz_plik(lekcja, korzen, {})
        self.assertTrue(any(b.kategoria == "kod" for b in bledy))

    def test_wykrywa_brak_pliku_w_code(self) -> None:
        korzen, lekcja = self._przygotuj(POPRAWNA_LEKCJA, None)
        bledy = sprawdz_plik(lekcja, korzen, {})
        self.assertTrue(any(b.kategoria == "kod" for b in bledy))

    def test_wykrywa_martwy_link(self) -> None:
        zepsuta = POPRAWNA_LEKCJA.replace("(#1-kod)", "(nie-istnieje.md)")
        korzen, lekcja = self._przygotuj(zepsuta)
        bledy = sprawdz_plik(lekcja, korzen, {})
        self.assertTrue(any(b.kategoria == "link" for b in bledy))

    def test_wykrywa_placeholder_w_kodzie(self) -> None:
        kod_z_todo = POPRAWNY_KOD.replace('fmt.Println("cześć")', "// TODO\n\tfmt.Println(\"cześć\")")
        md_z_todo = POPRAWNA_LEKCJA.replace('fmt.Println("cześć")', "// TODO\n\tfmt.Println(\"cześć\")")
        korzen, lekcja = self._przygotuj(md_z_todo, kod_z_todo)
        bledy = sprawdz_plik(lekcja, korzen, {})
        self.assertTrue(any(b.kategoria == "znacznik" for b in bledy))

    def test_wykrywa_brak_sekcji(self) -> None:
        bez_sciagawki = POPRAWNA_LEKCJA.replace("## Ściągawka", "## Inna")
        korzen, lekcja = self._przygotuj(bez_sciagawki)
        bledy = sprawdz_plik(lekcja, korzen, {})
        self.assertTrue(any(b.kategoria == "struktura" for b in bledy))


if __name__ == "__main__":
    unittest.main()
