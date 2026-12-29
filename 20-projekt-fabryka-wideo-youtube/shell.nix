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
    echo "Moduł 14 (Projekt: Lokalna Fabryka Wideo YouTube 100% Commercial-Safe) gotowy (SLM_PROFILE=$SLM_PROFILE)."
  '';
}
