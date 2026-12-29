{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
  packages = [
    pkgs.go
    pkgs.llama-cpp
    pkgs.whisper-cpp
    pkgs.ffmpeg
    pkgs.python3
    pkgs.uv
    pkgs.jq
    pkgs.curl
  ];

  shellHook = ''
    export SLM_PROFILE="''${SLM_PROFILE:-neo}"
    export SLM_URL="''${SLM_URL:-http://127.0.0.1:8080}"
    echo "Moduł 07 (Multimodalność lokalna — Vision/OCR i Audio) gotowy (SLM_PROFILE=$SLM_PROFILE)."
  '';
}
