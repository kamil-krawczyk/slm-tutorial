# Log weryfikacji — Moduł 20, Lekcja 5 (`05-monetyzacja-ypp-i-cache-scen.md`)

- **Data weryfikacji:** 2026-12-28
- **Środowisko:** Apple M4 Pro (48 GiB), macOS 27.3.1, `go 1.27.4`, `ffmpeg 9.0.2`
- **Kod:** `20-projekt-fabryka-wideo-youtube/code/02-fabryka-wideo-go/{main.go,main_test.go}`

## 1. Testy jednostkowe i mutacyjny

- `go test -v ./...`: **3/3 PASS** (`0.341s`):
  - `TestHashScenyWykrywaZmianeJednejSceny` — PASS
  - `TestPetlaSamonaprawczaManim` — PASS
  - `TestRozdzialyYouTubeIPromptFLUX` — PASS
- Test mutacyjny na `WalidujKodManimStatycznie`: `MUTATION KILLED OK`.

## 2. Empiryczny test przyrostowego cache scen (edycja 1 sceny `s02`)

- Zimny przebieg (3 sceny): `s01 = 2081 ms`, `s02 = 2437 ms`, `s03 = 2865 ms`, łącznie **`15.39 s`**.
- Po edycji wyłącznie sceny `s02` (`headline` + `narration`) w `/tmp/m14_studio/scenopis_live.json`:
  - `s01` (`hash=5ae0c3276cb89137`): `audio_cache=true`, `wideo_cache=true`, **`52 ms`** (**40× szybciej**).
  - `s02` (`hash=903bb6370cf68642`): `audio_cache=false`, `wideo_cache=false`, `3961 ms` (przerenderowana od zera).
  - `s03` (`hash=bcc726ca4a133e10`): `audio_cache=true`, `wideo_cache=true`, **`46 ms`** (**62× szybciej**).
  - Łączny czas przyrostowy: **`9.67 s`**, oba pliki MP4 (`16:9` i `9:16`) zaktualizowane i spójne z nowym `-14.7 LUFS` i nowymi napisami `.srt`.
