{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
  packages = [
    pkgs.go
    pkgs.jq
  ];

  shellHook = ''
    echo "Moduł 12 (Komercjalizacja, Licencje, TCO i Strategia Produktowa) gotowy."
  '';
}
