{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
  name = "slm-modul-15-day2-ops";

  packages = with pkgs; [
    go
    llama-cpp
    sqlite
    curl
    jq
    python3
  ];

  shellHook = ''
    export SLM_PROFILE="''${SLM_PROFILE:-neo}"
    echo "Środowisko Modułu 17 (Day-2 Operations on-premise) gotowe (SLM_PROFILE=$SLM_PROFILE)."
  '';
}
