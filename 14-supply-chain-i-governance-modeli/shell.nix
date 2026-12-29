{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
  name = "slm-modul-14-supply-chain";

  packages = with pkgs; [
    go
    govulncheck
    llama-cpp
    gnutar
    jq
    python3
  ];

  shellHook = ''
    export SLM_PROFILE="''${SLM_PROFILE:-neo}"
    echo "Środowisko Modułu 16 (Supply-chain i governance modeli) gotowe (SLM_PROFILE=$SLM_PROFILE)."
  '';
}
