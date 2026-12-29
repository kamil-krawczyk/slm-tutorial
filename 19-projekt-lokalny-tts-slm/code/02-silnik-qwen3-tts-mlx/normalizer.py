# plik: 02-silnik-qwen3-tts-mlx/normalizer.py
"""Normalizator polskiego tekstu przed syntezą mowy (daty w dopełniaczu, miejscownik po 'w', skróty z pauzami)."""

from __future__ import annotations

import re

_JEDNOSCI = [
    "", "jeden", "dwa", "trzy", "cztery", "pięć",
    "sześć", "siedem", "osiem", "dziewięć",
]
_NASTKI = [
    "dziesięć", "jedenaście", "dwanaście", "trzynaście", "czternaście",
    "piętnaście", "szesnaście", "siedemnaście", "osiemnaście", "dziewiętnaście",
]
_DZIESIATKI = [
    "", "", "dwadzieścia", "trzydzieści", "czterdzieści", "pięćdziesiąt",
    "sześćdziesiąt", "siedemdziesiąt", "osiemdziesiąt", "dziewięćdziesiąt",
]
_SETKI = [
    "", "sto", "dwieście", "trzysta", "czterysta", "pięćset",
    "sześćset", "siedemset", "osiemset", "dziewięćset",
]
_MIESIACE = {
    1: "stycznia", 2: "lutego", 3: "marca", 4: "kwietnia",
    5: "maja", 6: "czerwca", 7: "lipca", 8: "sierpnia",
    9: "września", 10: "października", 11: "listopada", 12: "grudnia",
}
_PORZADKOWE_DOP_JED = {
    1: "pierwszego", 2: "drugiego", 3: "trzeciego", 4: "czwartego", 5: "piątego",
    6: "szóstego", 7: "siódmego", 8: "ósmego", 9: "dziewiątego",
}
_PORZADKOWE_DOP_NASTKI = {
    10: "dziesiątego", 11: "jedenastego", 12: "dwunastego", 13: "trzynastego",
    14: "czternastego", 15: "piętnastego", 16: "szesnastego", 17: "siedemnastego",
    18: "osiemnastego", 19: "dziewiętnastego",
}
_PORZADKOWE_DOP_DZ = {
    20: "dwudziestego", 30: "trzydziestego",
}
_MIEJSCOWNIK_JED = {
    1: "jednym", 2: "dwóch", 3: "trzech", 4: "czterech", 5: "pięciu",
    6: "sześciu", 7: "siedmiu", 8: "ośmiu", 9: "dziewięciu",
}
_MIEJSCOWNIK_NASTKI = {
    10: "dziesięciu", 11: "jedenastu", 12: "dwunastu", 13: "trzynastu",
    14: "czternastu", 15: "piętnastu", 16: "szesnastu", 17: "siedemnastu",
    18: "osiemnastu", 19: "dziewiętnastu",
}
_MIEJSCOWNIK_DZ = {
    20: "dwudziestu", 30: "trzydziestu", 40: "czterdziestu", 50: "pięćdziesięciu",
    60: "sześćdziesięciu", 70: "siedemdziesięciu", 80: "osiemdziesięciu", 90: "dziewięćdziesięciu",
}
_SKROTY = {
    r"\bnp\.": "na przykład",
    r"\btj\.": "to jest",
    r"\btzw\.": "tak zwany",
    r"\bm\.in\.": "między innymi",
    r"\bdr\b": "doktor",
    r"\bprof\.": "profesor",
    r"\bul\.": "ulica",
    r"\bPLN\b": "złotych",
    r"\bzł\b": "złotych",
    r"\bGB\b": "gigabajtów",
    r"\bGiB\b": "gibibajtów",
    r"\bms\b": "milisekund",
    r"\bApache\s+2\.0\b": "Apacz dwa zero",
    r"\bi\s+MIT\b": "i, Em, Aj, Ti",
    r"\bMIT\b": "Em, Aj, Ti",
    r"\bAPI\b": "Ej, Pi, Aj",
    r"\bSLM\b": "Es, El, Em",
}


def liczba_slownie(n: int) -> str:
    """Zamienia liczbę całkowitą z zakresu 0..9999 na polski zapis słowny (mianownik)."""
    if n < 0:
        return "minus " + liczba_slownie(-n)
    if n == 0:
        return "zero"
    if n >= 10000:
        return str(n)

    czesci: list[str] = []
    tys = n // 1000
    if tys == 1:
        czesci.append("tysiąc")
    elif 2 <= tys <= 4:
        czesci.append(f"{_JEDNOSCI[tys]} tysiące")
    elif tys >= 5:
        czesci.append(f"{_JEDNOSCI[tys]} tysięcy")

    reszta = n % 1000
    setki = reszta // 100
    if setki:
        czesci.append(_SETKI[setki])

    d = reszta % 100
    if 10 <= d <= 19:
        czesci.append(_NASTKI[d - 10])
    else:
        dz = d // 10
        j = d % 10
        if dz:
            czesci.append(_DZIESIATKI[dz])
        if j:
            czesci.append(_JEDNOSCI[j])
    return " ".join(czesci)


def dzien_w_dopelniaczu(dzien: int) -> str:
    """Zamienia dzień miesiąca (1..31) na naturalną polską formę dopełniacza (np. 15 -> piętnastego)."""
    if dzien in _PORZADKOWE_DOP_JED:
        return _PORZADKOWE_DOP_JED[dzien]
    if dzien in _PORZADKOWE_DOP_NASTKI:
        return _PORZADKOWE_DOP_NASTKI[dzien]
    dz = (dzien // 10) * 10
    j = dzien % 10
    if dz in _PORZADKOWE_DOP_DZ:
        if j == 0:
            return _PORZADKOWE_DOP_DZ[dz]
        return f"{_PORZADKOWE_DOP_DZ[dz]} {_PORZADKOWE_DOP_JED[j]}"
    return liczba_slownie(dzien)


def rok_w_dopelniaczu(rok: int) -> str:
    """Zamienia rok w dacie na naturalną polską formę (np. 2026 -> dwa tysiące dwudziestego szóstego)."""
    if 2001 <= rok <= 2039:
        koncowka = rok - 2000
        return f"dwa tysiące {dzien_w_dopelniaczu(koncowka)}"
    return liczba_slownie(rok)


def liczba_w_miejscowniku(n: int) -> str:
    """Zamienia liczbę 1..100 na polski miejscownik po przyimku 'w' (np. 8 -> ośmiu, 100 -> stu)."""
    if n == 100:
        return "stu"
    if n in _MIEJSCOWNIK_JED:
        return _MIEJSCOWNIK_JED[n]
    if n in _MIEJSCOWNIK_NASTKI:
        return _MIEJSCOWNIK_NASTKI[n]
    dz = (n // 10) * 10
    j = n % 10
    if dz in _MIEJSCOWNIK_DZ:
        if j == 0:
            return _MIEJSCOWNIK_DZ[dz]
        return f"{_MIEJSCOWNIK_DZ[dz]} {_MIEJSCOWNIK_JED[j]}"
    return liczba_slownie(n)


def normalizuj_tekst_pl(tekst: str) -> str:
    """Rozwija daty (w dopełniaczu), zwroty po 'w' (w miejscowniku), procenty, skróty i liczby."""
    wynik = tekst.strip()

    # 1. Daty w formacie DD.MM.RRRR (np. 15.03.2026 -> piętnastego marca dwa tysiące dwudziestego szóstego)
    def _zamien_date(m: re.Match[str]) -> str:
        dzien, mies, rok = int(m.group(1)), int(m.group(2)), int(m.group(3))
        if mies not in _MIESIACE or not (1 <= dzien <= 31):
            return m.group(0)
        return f"{dzien_w_dopelniaczu(dzien)} {_MIESIACE[mies]} {rok_w_dopelniaczu(rok)}"

    wynik = re.sub(r"\b(\d{1,2})\.(\d{1,2})\.(\d{4})\b", _zamien_date, wynik)

    # 2. Polska odmiana w miejscowniku po przyimku 'w' (np. 'w 100%' -> 'w stu procentach', 'w 8 GB' -> 'w ośmiu gigabajtach')
    wynik = re.sub(
        r"\b([Ww])\s+(\d{1,3})%",
        lambda m: f"{m.group(1)} {liczba_w_miejscowniku(int(m.group(2)))} procentach",
        wynik,
    )
    wynik = re.sub(
        r"\b([Ww])\s+(\d{1,3})\s*GB\b",
        lambda m: f"{m.group(1)} {liczba_w_miejscowniku(int(m.group(2)))} gigabajtach",
        wynik,
    )
    wynik = re.sub(
        r"\b([Ww])\s+(\d{1,3})\s*GiB\b",
        lambda m: f"{m.group(1)} {liczba_w_miejscowniku(int(m.group(2)))} gibibajtach",
        wynik,
    )
    wynik = re.sub(r"\b([Dd]o)\s+0\s*(?:PLN|zł)\b", r"\1 zera złotych", wynik)

    # 3. Pozostałe procenty (np. 23% -> dwadzieścia trzy procent)
    wynik = re.sub(
        r"\b(\d{1,4})%",
        lambda m: f"{liczba_slownie(int(m.group(1)))} procent",
        wynik,
    )

    # 4. Skróty domenowe i techniczne (z krótkimi pauzami między literami dla TTS)
    for wzorzec, rozw in _SKROTY.items():
        wynik = re.sub(wzorzec, rozw, wynik)

    # 5. Pozostałe samodzielne liczby całkowite 0..9999 (bez numerów wersji/kodów z kropką typu 2.0 lub 99.13.2026)
    wynik = re.sub(
        r"(?<![.\d])(\d{1,4})(?!\.\d|\d)",
        lambda m: liczba_slownie(int(m.group(1))),
        wynik,
    )

    # Normalizacja wielokrotnych spacji
    return re.sub(r"\s+", " ", wynik).strip()
