{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
  name = "slm-modul-16-linux-gpu-k3s-edge";

  packages = with pkgs; [
    go
    jq
    python3
  ];

  shellHook = ''
    export SLM_PROFILE="''${SLM_PROFILE:-neo}"
    echo "Środowisko Modułu 16 (Infrastruktura Air-Gapped Linux+NVIDIA/K3s i Taktyczny Edge) gotowe."
  '';
}
