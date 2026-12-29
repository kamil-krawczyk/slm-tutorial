# Log weryfikacji — Moduł 20, Lekcja 3 (`03-grafika-animacje-i-samonaprawa.md`)

- **Data weryfikacji:** 2026-12-28
- **Środowisko:** Apple M4 Pro (48 GiB), macOS 27.3.1, `go 1.27.4`, `ffmpeg 9.0.2`
- **Kod:** `20-projekt-fabryka-wideo-youtube/code/02-fabryka-wideo-go/`

## 1. Testy walidatora statycznego i pętli samonaprawczej + test mutacyjny

- `TestPetlaSamonaprawczaManim` — PASS: zablokowanie `os.system('rm -rf /')` oraz automatyczna naprawa brakującego `self.play(...)` w 1 próbie.
- `TestRozdzialyYouTubeIPromptFLUX` — PASS: weryfikacja stałego szablonu marki (`#0F172A`, `no text`) w `FormatujPromptKenBurnsFLUX`.
- **Test mutacyjny:** zamiana `strings.Contains(kod, z)` na `false` w `WalidujKodManimStatycznie` została natychmiast wykryta (`MUTATION KILLED OK`), po czym mutację cofnięto i potwierdzono PASS.

## 2. Render scen na żywo (Ścieżka A — 1920×1080 + 1080×1920)

- Wyrenderowano na żywo 3 pełne sceny w obu formatach (`16:9` oraz `9:16`) z animacją pojawiania się punktów i dolnym paskiem postępu:
  - `s01` (`6.32 s`): `2081 ms` (TTS + `-14 LUFS` + render 16:9 i 9:16)
  - `s02` (`7.76 s`): `2437 ms`
  - `s03` (`9.36 s`): `2865 ms`
- **Uczciwe zastrzeżenie:** Ścieżkę B (`black-forest-labs/FLUX.2-klein-4B` + `mflux 0.25.0`) zweryfikowano w API Hugging Face (`sha=e7b7dc27`, `gated=False`, `apache-2.0`) i PyPI (`mflux 0.25.0`, `MIT`), a także potwierdzono obecność filtru `zoompan` w `ffmpeg 9.0.2`; nie pobierano w tej sesji wielogigabajtowych wag modelu obrazkowego FLUX.
