// plik: 03-gguf-vs-mlx/naglowek_gguf/main.go
package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

// NaglowekGGUF reprezentuje stały 24-bajtowy nagłówek pliku GGUF v2/v3.
type NaglowekGGUF struct {
	Magia       [4]byte
	Wersja      uint32
	LiczbaTens  uint64
	LiczbaKV    uint64
	RozmiarPlik int64
}

// OdczytajNaglowekGGUF wczytuje sygnaturę "GGUF", wersję oraz liczniki tensorów i metadanych.
func OdczytajNaglowekGGUF(r io.Reader) (NaglowekGGUF, error) {
	var n NaglowekGGUF
	if _, err := io.ReadFull(r, n.Magia[:]); err != nil {
		return n, fmt.Errorf("odczyt sygnatury: %w", err)
	}
	if string(n.Magia[:]) != "GGUF" {
		return n, fmt.Errorf("niepoprawna sygnatura %q (oczekiwano \"GGUF\")", string(n.Magia[:]))
	}
	if err := binary.Read(r, binary.LittleEndian, &n.Wersja); err != nil {
		return n, fmt.Errorf("odczyt wersji: %w", err)
	}
	if n.Wersja < 2 || n.Wersja > 3 {
		return n, fmt.Errorf("nieobsługiwana wersja GGUF: %d", n.Wersja)
	}
	if err := binary.Read(r, binary.LittleEndian, &n.LiczbaTens); err != nil {
		return n, fmt.Errorf("odczyt liczby tensorów: %w", err)
	}
	if err := binary.Read(r, binary.LittleEndian, &n.LiczbaKV); err != nil {
		return n, fmt.Errorf("odczyt liczby metadanych KV: %w", err)
	}
	return n, nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "użycie: go run . <ścieżka-do-pliku.gguf> [kolejne-pliki...]")
		os.Exit(1)
	}
	for _, sciezka := range os.Args[1:] {
		f, err := os.Open(sciezka)
		if err != nil {
			fmt.Fprintf(os.Stderr, "błąd otwarcia %s: %v\n", sciezka, err)
			os.Exit(1)
		}
		info, err := f.Stat()
		if err != nil {
			f.Close()
			fmt.Fprintf(os.Stderr, "błąd stat %s: %v\n", sciezka, err)
			os.Exit(1)
		}
		nagl, err := OdczytajNaglowekGGUF(f)
		f.Close()
		if err != nil {
			fmt.Fprintf(os.Stderr, "błąd parsowania %s: %v\n", sciezka, err)
			os.Exit(1)
		}
		nagl.RozmiarPlik = info.Size()
		fmt.Printf("%s\n  format: %s v%d | rozmiar: %.2f GiB | tensory: %d | wpisy metadanych KV: %d\n",
			info.Name(), string(nagl.Magia[:]), nagl.Wersja,
			float64(nagl.RozmiarPlik)/(1024*1024*1024), nagl.LiczbaTens, nagl.LiczbaKV)
	}
}
