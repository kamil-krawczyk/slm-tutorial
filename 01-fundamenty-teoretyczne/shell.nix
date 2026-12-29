{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
  name = "slm-modul-01-fundamenty";

  packages = with pkgs; [
    go
    llama-cpp
    python3
    jq
    curl
  ];

  shellHook = ''
    export SLM_PROFILE="''${SLM_PROFILE:-neo}"
    echo "Moduł 01 (Fundamenty teoretyczne SLM) gotowy (SLM_PROFILE=$SLM_PROFILE)."
  '';
}
