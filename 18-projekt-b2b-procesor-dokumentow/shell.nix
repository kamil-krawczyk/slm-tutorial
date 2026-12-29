{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
  name = "slm-modul-18-procesor-b2b";

  packages = with pkgs; [
    go
    govulncheck
    llama-cpp
    sqlite
    curl
    jq
    python3
  ];

  shellHook = ''
    export SLM_PROFILE="''${SLM_PROFILE:-neo}"
    echo "Środowisko Modułu 19 (Bezpieczny Procesor Dokumentów On-Premise) gotowe (SLM_PROFILE=$SLM_PROFILE)."
  '';
}
