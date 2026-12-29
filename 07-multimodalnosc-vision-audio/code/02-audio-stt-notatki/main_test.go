// plik: 02-audio-stt-notatki/main_test.go
package main

import (
	"testing"
)

func TestWyczyscTranskrypcje(t *testing.T) {
	surowe := "[00:00:00.000 --> 00:00:03.200]   Anna przygotuje raport do piątku.\n" +
		"[00:00:03.200 --> 00:00:06.500]   Piotr wdroży poprawkę w poniedziałek.\n"
	oczek := "Anna przygotuje raport do piątku. Piotr wdroży poprawkę w poniedziałek."
	if got := WyczyscTranskrypcje(surowe); got != oczek {
		t.Errorf("WyczyscTranskrypcje =\n%q\noczekiwano:\n%q", got, oczek)
	}
}
