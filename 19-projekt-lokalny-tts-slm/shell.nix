{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
  packages = [
    pkgs.go
    pkgs.python3
    pkgs.uv
    pkgs.ffmpeg
    pkgs.jq
    pkgs.curl
  ];

  shellHook = ''
    export PATH="/opt/homebrew/bin:$PATH"
    export SLM_PROFILE="''${SLM_PROFILE:-neo}"
    echo "Moduł 13 (Projekt: Lokalny TTS SLM + Serwer Go + Flutter) gotowy (SLM_PROFILE=$SLM_PROFILE)."
  '';
}
