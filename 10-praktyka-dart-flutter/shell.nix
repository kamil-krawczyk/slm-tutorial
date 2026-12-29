{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
  packages = [
    pkgs.llama-cpp
    pkgs.jq
    pkgs.curl
  ];

  shellHook = ''
    export PATH="/opt/homebrew/bin:$PATH"
    export SLM_PROFILE="''${SLM_PROFILE:-neo}"
    export SLM_URL="''${SLM_URL:-http://127.0.0.1:8080}"
    echo "Moduł 10 (Praktyka w Dart i Flutter — Offline-first) gotowy (SLM_PROFILE=$SLM_PROFILE)."
  '';
}
