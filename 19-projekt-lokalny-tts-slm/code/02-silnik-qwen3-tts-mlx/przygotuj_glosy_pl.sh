#!/usr/bin/env bash
# plik: 02-silnik-qwen3-tts-mlx/przygotuj_glosy_pl.sh
# Generuje dwie 100% bezlicencyjne (CC0) polskie próbki referencyjne 24 kHz mono
# (męski: darkman, żeński: gosia) w ~/.cache/slm_tutorial/glosy_pl/ dla Chatterbox v3.
set -euo pipefail

CEL="${HOME}/.cache/slm_tutorial/glosy_pl"
TMP_DIR="/tmp/slm_glosy_pl_gen"
mkdir -p "$CEL" "$TMP_DIR"

TEKST_REF="Witaj w lokalnym studiu mowy. Dzisiaj sprawdzimy, jak naturalnie brzmi polski lektor działający całkowicie offline."

for PARA in "meski:pl_PL-darkman-medium" "zenski:pl_PL-gosia-medium"; do
  NAZWA="${PARA%%:*}"
  MODEL="${PARA##*:}"
  URL="https://github.com/k2-fsa/sherpa-onnx/releases/download/tts-models/vits-piper-${MODEL}.tar.bz2"
  KAT="$TMP_DIR/vits-piper-${MODEL}"
  if [ ! -f "$KAT/${MODEL}.onnx" ]; then
    echo "Pobieranie wzorca CC0 (${MODEL})..."
    curl -fsSL "$URL" -o "$TMP_DIR/${MODEL}.tar.bz2"
    tar -xjf "$TMP_DIR/${MODEL}.tar.bz2" -C "$TMP_DIR"
  fi
  echo "$TEKST_REF" | uv run --python 3.12 --with piper-tts piper \
    -m "$KAT/${MODEL}.onnx" \
    -f "$TMP_DIR/${NAZWA}_raw.wav"
  ffmpeg -y -i "$TMP_DIR/${NAZWA}_raw.wav" -ar 24000 -ac 1 -c:a pcm_s16le "$CEL/${NAZWA}.wav" >/dev/null 2>&1
  echo "Gotowe: $CEL/${NAZWA}.wav"
done
