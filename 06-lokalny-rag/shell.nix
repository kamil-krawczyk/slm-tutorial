{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
  packages = [
    pkgs.go
    pkgs.llama-cpp
    pkgs.sqlite
    pkgs.jq
    pkgs.curl
  ];

  shellHook = ''
    export SLM_PROFILE="''${SLM_PROFILE:-neo}"
    export SLM_URL="''${SLM_URL:-http://127.0.0.1:8080}"
    echo "Moduł 06 (Lokalny RAG — Wiedza własna) gotowy (SLM_PROFILE=$SLM_PROFILE)."
  '';
}
