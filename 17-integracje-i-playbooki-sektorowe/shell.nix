{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
  name = "slm-modul-17-integracje";

  packages = with pkgs; [
    go
    llama-cpp
    sqlite
    jq
    python3
  ];

  shellHook = ''
    export SLM_PROFILE="''${SLM_PROFILE:-neo}"
    echo "Środowisko Modułu 18 (Integracje i playbooki sektorowe) gotowe (SLM_PROFILE=$SLM_PROFILE)."
  '';
}
