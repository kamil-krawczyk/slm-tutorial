# Log weryfikacji — Moduł 19, Lekcja 1 (`01-teoria-llm-tts-i-kodeki.md`)

- **Data weryfikacji:** 2026-12-28
- **Zakres:** Audyt repozytoriów Hugging Face i paczek PyPI (licencje, `gated`, SHA commitów) dla całego stosu TTS Modułu 19.

## Zweryfikowane repozytoria Hugging Face (`https://huggingface.co/api/models/...`)

| Repozytorium | SHA (8 znaków) | `gated` | Licencja |
|---|---|---|---|
| `Qwen/Qwen3-TTS-12Hz-0.6B-CustomVoice` | `85e237c1` | `False` | `apache-2.0` |
| `Qwen/Qwen3-TTS-12Hz-0.6B-Base` | `5d839924` | `False` | `apache-2.0` |
| `Qwen/Qwen3-TTS-12Hz-1.7B-CustomVoice` | `0c0e3051` | `False` | `apache-2.0` |
| `Qwen/Qwen3-TTS-12Hz-1.7B-Base` | `fd4b2543` | `False` | `apache-2.0` |
| `Qwen/Qwen3-TTS-12Hz-1.7B-VoiceDesign` | `5ecdb673` | `False` | `apache-2.0` |
| `mlx-community/Qwen3-TTS-12Hz-0.6B-CustomVoice-8bit` | `049ef77f` | `False` | `apache-2.0` |
| `mlx-community/Qwen3-TTS-12Hz-0.6B-Base-8bit` | `50f45ef0` | `False` | `apache-2.0` |
| `mlx-community/Qwen3-TTS-12Hz-1.7B-CustomVoice-8bit` | `41d3337e` | `False` | `apache-2.0` |
| `mlx-community/Qwen3-TTS-12Hz-1.7B-VoiceDesign-8bit` | `f90d6177` | `False` | `apache-2.0` |
| `ResembleAI/chatterbox` | `5bb1f6ee` | `False` | `mit` |
| `hexgrad/Kokoro-82M` | `f3ff3571` | `False` | `apache-2.0` |
| `rhasspy/piper-voices` | `21413ff6` | `False` | `mit` |

## Zweryfikowane paczki PyPI (`https://pypi.org/pypi/.../json`)

- `mlx-audio 0.6.13` — `MIT` (`requires_python >=3.11`)
- `chatterbox-tts 0.1.7` — `MIT` (`requires_python >=3.10`)
- `piper-tts 1.9.2` — **`GPL-3.0-or-later`** (wykryto zmianę licencji względem starszego `rhasspy/piper <= 1.2.0` MIT i ostrzeżono w treści lekcji!).
