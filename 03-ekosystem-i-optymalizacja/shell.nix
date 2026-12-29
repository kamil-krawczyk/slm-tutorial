{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
  name = "slm-modul-03-ekosystem-optymalizacja";

  packages = with pkgs; [
    go
    llama-cpp
    ollama
    uv
    python3
    jq
    curl
  ];

  shellHook = ''
    export SLM_PROFILE="''${SLM_PROFILE:-neo}"
    echo "Moduł 03 (Ekosystem, silniki inferencji i optymalizacja) gotowy (SLM_PROFILE=$SLM_PROFILE)."
  '';
}
