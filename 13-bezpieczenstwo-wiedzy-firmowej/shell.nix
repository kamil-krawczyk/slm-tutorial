{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
  name = "slm-modul-13-bezpieczenstwo";

  packages = with pkgs; [
    go
    llama-cpp
    sqlite
    jq
    curl
    python3
  ];

  shellHook = ''
    export SLM_PROFILE="''${SLM_PROFILE:-neo}"
    echo "Środowisko Modułu 15 (Bezpieczeństwo wiedzy firmowej) gotowe (SLM_PROFILE=$SLM_PROFILE)."
  '';
}
