{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
  name = "slm-tutorial-baza";

  packages = with pkgs; [
    go
    uv
    python3
    llama-cpp
    ollama
    ffmpeg
    sqlite
    jq
    git
  ];

  shellHook = ''
    export SLM_PROFILE="''${SLM_PROFILE:-neo}"
    echo "Środowisko slm-tutorial gotowe (SLM_PROFILE=$SLM_PROFILE)."
  '';
}
