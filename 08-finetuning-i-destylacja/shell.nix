{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
  packages = [
    pkgs.go
    pkgs.llama-cpp
    pkgs.python3
    pkgs.uv
    pkgs.jq
    pkgs.curl
  ];

  shellHook = ''
    export SLM_PROFILE="''${SLM_PROFILE:-pro}"
    export SLM_URL="''${SLM_URL:-http://127.0.0.1:8080}"
    echo "Moduł 08 (Fine-tuning LoRA i destylacja PRO -> NEO) gotowy (SLM_PROFILE=$SLM_PROFILE)."
  '';
}
