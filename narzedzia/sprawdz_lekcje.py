#!/usr/bin/env python3
"""Walidator lekcji serii slm-tutorial.

Sprawdza dla wskazanych plików Markdown (lub całego repozytorium):
1. Zgodność co do bajtu każdego bloku kodu z nagłówkiem `plik: <ścieżka>`
   wobec odpowiadającego mu pliku w katalogu `code/`.
2. Brak niedozwolonych znaczników w blokach kodu oznaczonych jako pliki
   (`...` w osobnej linii, `tu reszta kodu`, `TODO`, `FIXME`, `TU_WPISZ`).
3. Brak martwych linków lokalnych (w tym weryfikacja istnienia plików i kotwic).
4. Wymagane elementy struktury lekcji (frontmatter YAML oraz sekcje
   `Informacje o module`, `Ćwiczenia`, `Ściągawka`, `Podsumowanie`) dla
   plików lekcji `NN-*.md`.
5. Brak niepodstawionych znaczników redakcyjnych (`TODO`, `TBD`, `WIP`) w prozie.
"""

from __future__ import annotations

import argparse
import difflib
import re
import sys
import unicodedata
from dataclasses import dataclass
from pathlib import Path
from typing import Iterable

FENCE_OPEN_RE = re.compile(r"^([ \t]*)(`{3,}|~{3,})([^\n]*)$")
PLIK_HEADER_RE = re.compile(r"^(?://|#|--|/\*)\s*plik:\s*([^\s*]+?)(?:\s*\*/)?\s*$")
LINK_RE = re.compile(r"!?\[[^\]]*\]\(([^)]+)\)")
HEADING_RE = re.compile(r"^(#{1,6})\s+(.+?)\s*$")
LESSON_FILE_RE = re.compile(r"^\d{2}-.*\.md$")

REQUIRED_FRONTMATTER_KEYS = ("id", "title", "difficulty", "section", "prerequisites")
REQUIRED_SECTIONS = (
    "Informacje o module",
    "Ćwiczenia",
    "Ściągawka",
    "Podsumowanie",
)

CODE_PLACEHOLDER_PATTERNS = (
    re.compile(r"^\s*\.\.\.\s*$"),
    re.compile(r"tu reszta kodu", re.IGNORECASE),
    re.compile(r"\bTU_WPISZ\b"),
    re.compile(r"\bTODO\b"),
    re.compile(r"\bFIXME\b"),
)

PROSE_PLACEHOLDER_PATTERNS = (
    re.compile(r"<\s*(?:TODO|TBD|WIP)[^>]*>", re.IGNORECASE),
    re.compile(r"\[\s*(?:TODO|TBD|WIP)\s*\]", re.IGNORECASE),
)

IGNORED_DIRS = {".git", ".venv", "build", "bin", ".dart_tool", "__pycache__", "node_modules"}


@dataclass
class Blad:
    plik: Path
    linia: int
    kategoria: str
    opis: str

    def formatuj(self, korzen: Path) -> str:
        try:
            sciezka = self.plik.relative_to(korzen)
        except ValueError:
            sciezka = self.plik
        return f"[{self.kategoria}] {sciezka}:{self.linia}: {self.opis}"


def slugify_heading(tekst: str) -> str:
    """Tworzy kotwicę w stylu GitHub Flavored Markdown."""
    tekst = re.sub(r"`([^`]*)`", r"\1", tekst)
    tekst = re.sub(r"\[([^\]]+)\]\([^)]+\)", r"\1", tekst)
    tekst = tekst.strip().lower()
    wynik: list[str] = []
    for ch in tekst:
        if ch.isalnum() or ch in ("_", "-"):
            wynik.append(ch)
        elif ch.isspace():
            wynik.append("-")
        elif unicodedata.category(ch).startswith(("L", "N")):
            wynik.append(ch)
    return "".join(wynik)


def zbierz_kotwice(md_path: Path) -> set[str]:
    """Zbiera wszystkie kotwice nagłówków z pliku Markdown."""
    kotwice: set[str] = set()
    licznik: dict[str, int] = {}
    in_fence = False
    fence_char = ""
    fence_len = 0

    for linia in md_path.read_text(encoding="utf-8").splitlines():
        if not in_fence:
            m_open = FENCE_OPEN_RE.match(linia)
            if m_open:
                in_fence = True
                fence_char = m_open.group(2)[0]
                fence_len = len(m_open.group(2))
                continue
            m_head = HEADING_RE.match(linia)
            if m_head:
                slug = slugify_heading(m_head.group(2))
                if slug in licznik:
                    licznik[slug] += 1
                    kotwice.add(f"{slug}-{licznik[slug]}")
                else:
                    licznik[slug] = 0
                    kotwice.add(slug)
        else:
            stripped = linia.lstrip()
            if stripped.startswith(fence_char * fence_len) and stripped.strip(fence_char).strip() == "":
                in_fence = False
    return kotwice


def wyodrebnij_frontmatter(linie: list[str]) -> tuple[dict[str, str], int]:
    """Zwraca słownik kluczy frontmattera YAML oraz indeks pierwszej linii po nim."""
    if not linie or linie[0].strip() != "---":
        return {}, 0
    klucze: dict[str, str] = {}
    for idx in range(1, len(linie)):
        if linie[idx].strip() == "---":
            return klucze, idx + 1
        m = re.match(r"^([a-zA-Z0-9_-]+)\s*:\s*(.*)$", linie[idx])
        if m:
            klucze[m.group(1)] = m.group(2).strip()
    return {}, 0


def rozdziel_sciezke_kodu(md_path: Path, plik_rel: str) -> Path:
    """Wyznacza ścieżkę pliku w katalogu `code/` względem modułu danej lekcji."""
    katalog_lekcji = md_path.parent
    return (katalog_lekcji / "code" / plik_rel).resolve()


def normalize_text(tekst: str) -> str:
    """Normalizuje końce linii do LF i zapewnia dokładnie jeden końcowy znak nowej linii."""
    tekst = tekst.replace("\r\n", "\n")
    if not tekst.endswith("\n"):
        tekst += "\n"
    return tekst


def sprawdz_plik(md_path: Path, korzen: Path, cache_kotwic: dict[Path, set[str]]) -> list[Blad]:
    bledy: list[Blad] = []
    tresc = md_path.read_text(encoding="utf-8")
    linie = tresc.splitlines()

    czy_lekcja = bool(LESSON_FILE_RE.match(md_path.name)) and md_path.parent.name != "weryfikacja"

    fm, start_idx = wyodrebnij_frontmatter(linie)
    if czy_lekcja:
        if not fm:
            bledy.append(Blad(md_path, 1, "struktura", "Brak frontmattera YAML na początku lekcji."))
        else:
            for klucz in REQUIRED_FRONTMATTER_KEYS:
                if klucz not in fm:
                    bledy.append(
                        Blad(md_path, 1, "struktura", f"Brak wymaganego pola '{klucz}' we frontmatterze.")
                    )

    sekcje_h2: set[str] = set()
    ma_details_rozwiazania = False

    in_fence = False
    fence_char = ""
    fence_len = 0
    fence_indent = ""
    fence_info = ""
    fence_start_line = 0
    fence_lines: list[str] = []

    for idx in range(start_idx, len(linie)):
        nr_linii = idx + 1
        linia = linie[idx]

        if not in_fence:
            m_open = FENCE_OPEN_RE.match(linia)
            if m_open:
                in_fence = True
                fence_indent = m_open.group(1)
                fence_char = m_open.group(2)[0]
                fence_len = len(m_open.group(2))
                fence_info = m_open.group(3).strip()
                fence_start_line = nr_linii
                fence_lines = []
                continue

            m_head = HEADING_RE.match(linia)
            if m_head and len(m_head.group(1)) == 2:
                sekcje_h2.add(m_head.group(2).strip())

            if "<details" in linia and "Rozwiązania" in linia:
                ma_details_rozwiazania = True
            elif "<summary>" in linia and "Rozwiązania" in linia:
                ma_details_rozwiazania = True

            # Szukanie niedokończonych znaczników w prozie (poza inline code)
            linia_bez_inline = re.sub(r"`[^`]*`", "", linia)
            for wzorzec in PROSE_PLACEHOLDER_PATTERNS:
                if wzorzec.search(linia_bez_inline):
                    bledy.append(
                        Blad(
                            md_path,
                            nr_linii,
                            "znacznik",
                            f"Pozostawiony znacznik redakcyjny w tekście: {linia.strip()!r}",
                        )
                    )

            # Sprawdzanie linków lokalnych (poza inline code)
            for m_link in LINK_RE.finditer(linia_bez_inline):
                cel_surowy = m_link.group(1).strip()
                # Usuń ewentualny tytuł linku w cudzysłowie: path "title"
                cel = cel_surowy.split()[0].strip("<>")
                if not cel or cel.startswith(("http://", "https://", "mailto:", "file://", "tel:")):
                    continue
                if cel.startswith("#"):
                    kotwica = cel[1:]
                    kotwice = cache_kotwic.setdefault(md_path, zbierz_kotwice(md_path))
                    if kotwica not in kotwice:
                        bledy.append(
                            Blad(md_path, nr_linii, "link", f"Martwa kotwica wewnętrzna: '{cel}'.")
                        )
                    continue

                if "#" in cel:
                    sciezka_str, kotwica = cel.split("#", 1)
                else:
                    sciezka_str, kotwica = cel, ""

                docelowy = (md_path.parent / sciezka_str).resolve()
                if not docelowy.exists():
                    bledy.append(
                        Blad(md_path, nr_linii, "link", f"Martwy link lokalny: '{cel}' (brak pliku).")
                    )
                elif kotwica and docelowy.suffix.lower() == ".md":
                    kotwice = cache_kotwic.setdefault(docelowy, zbierz_kotwice(docelowy))
                    if kotwica not in kotwice:
                        bledy.append(
                            Blad(
                                md_path,
                                nr_linii,
                                "link",
                                f"Martwa kotwica '#{kotwica}' w pliku '{sciezka_str}'.",
                            )
                        )
        else:
            stripped = linia.lstrip()
            if (
                stripped.startswith(fence_char * fence_len)
                and stripped.strip(fence_char).strip() == ""
            ):
                in_fence = False
                # Zdejmij ewentualne wcięcie listy (np. w <details>)
                wyczyszczone: list[str] = []
                for fl in fence_lines:
                    if fence_indent and fl.startswith(fence_indent):
                        wyczyszczone.append(fl[len(fence_indent):])
                    else:
                        wyczyszczone.append(fl)

                info_tokens = set(fence_info.split())
                if "nocheck" not in info_tokens and wyczyszczone:
                    # Nagłówek `plik: ...` może być w linii 0 albo w linii 1 (po shebangu `#!...`)
                    naglowek_m = PLIK_HEADER_RE.match(wyczyszczone[0].strip())
                    if not naglowek_m and len(wyczyszczone) >= 2 and wyczyszczone[0].startswith("#!"):
                        naglowek_m = PLIK_HEADER_RE.match(wyczyszczone[1].strip())

                    if naglowek_m:
                        plik_rel = naglowek_m.group(1)
                        plik_na_dysku = rozdziel_sciezke_kodu(md_path, plik_rel)
                        if not plik_na_dysku.exists():
                            bledy.append(
                                Blad(
                                    md_path,
                                    fence_start_line,
                                    "kod",
                                    f"Brak pliku '{plik_rel}' w katalogu code/ (oczekiwano: {plik_na_dysku}).",
                                )
                            )
                        else:
                            tresc_bloku = normalize_text("\n".join(wyczyszczone))
                            tresc_pliku = normalize_text(plik_na_dysku.read_text(encoding="utf-8"))
                            if tresc_bloku != tresc_pliku:
                                diff = "".join(
                                    difflib.unified_diff(
                                        tresc_pliku.splitlines(keepends=True),
                                        tresc_bloku.splitlines(keepends=True),
                                        fromfile=f"code/{plik_rel}",
                                        tofile=f"{md_path.name}:{fence_start_line}",
                                        n=2,
                                    )
                                )
                                skrot = "\n".join(diff.splitlines()[:14])
                                bledy.append(
                                    Blad(
                                        md_path,
                                        fence_start_line,
                                        "kod",
                                        f"Blok kodu dla '{plik_rel}' różni się od pliku w code/:\n{skrot}",
                                    )
                                )

                        # Sprawdź niedozwolone znaczniki w pliku uruchamialnym
                        for offset, fl in enumerate(wyczyszczone, start=1):
                            for wzorzec in CODE_PLACEHOLDER_PATTERNS:
                                if wzorzec.search(fl):
                                    bledy.append(
                                        Blad(
                                            md_path,
                                            fence_start_line + offset,
                                            "znacznik",
                                            f"Niedozwolony znacznik w bloku kodu '{plik_rel}': {fl.strip()!r}",
                                        )
                                    )
            else:
                fence_lines.append(linia)

    if in_fence:
        bledy.append(Blad(md_path, fence_start_line, "skladnia", "Niezamknięty blok kodu (```)."))

    if czy_lekcja:
        for sekcja in REQUIRED_SECTIONS:
            if sekcja not in sekcje_h2:
                bledy.append(
                    Blad(md_path, 1, "struktura", f"Brak wymaganej sekcji '## {sekcja}'.")
                )
        if "Ćwiczenia" in sekcje_h2 and not ma_details_rozwiazania:
            bledy.append(
                Blad(
                    md_path,
                    1,
                    "struktura",
                    "Sekcja '## Ćwiczenia' wymaga rozwiązań w <details><summary>Rozwiązania referencyjne</summary>.",
                )
            )

    return bledy


def znajdz_pliki_md(cele: Iterable[Path]) -> list[Path]:
    wyniki: list[Path] = []
    for cel in cele:
        if cel.is_file() and cel.suffix.lower() == ".md":
            wyniki.append(cel.resolve())
        elif cel.is_dir():
            for p in sorted(cel.rglob("*.md")):
                if any(part in IGNORED_DIRS for part in p.parts):
                    continue
                if "code" in p.relative_to(cel).parts:
                    continue
                wyniki.append(p.resolve())
    return wyniki


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Sprawdza zgodność bloków kodu z code/, martwe linki, znaczniki i strukturę lekcji."
    )
    parser.add_argument(
        "sciezki",
        nargs="*",
        help="Pliki .md lub katalogi do sprawdzenia (domyślnie cały katalog główny tutorialu).",
    )
    args = parser.parse_args(argv)

    korzen = Path(__file__).resolve().parent.parent
    cele = [Path(s) for s in args.sciezki] if args.sciezki else [korzen]
    pliki = znajdz_pliki_md(cele)

    if not pliki:
        print("Nie znaleziono plików Markdown do sprawdzenia.", file=sys.stderr)
        return 1

    cache_kotwic: dict[Path, set[str]] = {}
    wszystkie_bledy: list[Blad] = []
    for plik in pliki:
        wszystkie_bledy.extend(sprawdz_plik(plik, korzen, cache_kotwic))

    if wszystkie_bledy:
        for blad in wszystkie_bledy:
            print(blad.formatuj(korzen), file=sys.stderr)
        print(
            f"\nSprawdzono plików: {len(pliki)}. Znaleziono błędów: {len(wszystkie_bledy)}.",
            file=sys.stderr,
        )
        return 1

    print(f"OK: sprawdzono plików: {len(pliki)}, 0 błędów.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
