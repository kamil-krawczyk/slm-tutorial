// plik: 03-gguf-vs-mlx/naglowek_gguf/main_test.go
package main

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestOdczytajNaglowekGGUF(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString("GGUF")
	if err := binary.Write(&buf, binary.LittleEndian, uint32(3)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(&buf, binary.LittleEndian, uint64(398)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(&buf, binary.LittleEndian, uint64(29)); err != nil {
		t.Fatal(err)
	}

	surowe := append([]byte(nil), buf.Bytes()...)
	nagl, err := OdczytajNaglowekGGUF(bytes.NewReader(surowe))
	if err != nil {
		t.Fatalf("nieoczekiwany błąd: %v", err)
	}
	if nagl.Wersja != 3 || nagl.LiczbaTens != 398 || nagl.LiczbaKV != 29 {
		t.Errorf("nieoczekiwany nagłówek: %+v", nagl)
	}

	zle := append([]byte("NOPE"), surowe[4:]...)
	if _, err := OdczytajNaglowekGGUF(bytes.NewReader(zle)); err == nil {
		t.Errorf("oczekiwano błędu dla złej sygnatury magicznej")
	}
}
