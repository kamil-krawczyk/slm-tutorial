{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
  name = "slm-modul-02-sprzet-kwantyzacja";

  packages = with pkgs; [
    go
    llama-cpp
    uv
    python3
    jq
    curl
  ];

  shellHook = ''
    export SLM_PROFILE="''${SLM_PROFILE:-neo}"
    echo "Moduł 02 (Sprzęt, formaty modeli i kwantyzacja) gotowy (SLM_PROFILE=$SLM_PROFILE)."
  '';
}
