// plik: 03-sampling/main_test.go
package main

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
)

func przykladLogity() []Kandydat {
	return []Kandydat{
		{Token: "NIP", Logit: 4.2},
		{Token: "konta", Logit: 3.5},
		{Token: "zamówienia", Logit: 2.1},
		{Token: "telefonu", Logit: 0.8},
		{Token: "smoka", Logit: -1.5},
	}
}

func TestSoftmax(t *testing.T) {
	greedy, err := Softmax(przykladLogity(), 0)
	if err != nil {
		t.Fatalf("Softmax T=0 zwrócił błąd: %v", err)
	}
	if greedy[0].Prob != 1.0 || greedy[1].Prob != 0.0 {
		t.Errorf("dla T=0 oczekiwano 1.0 na NIP, otrzymano %+v", greedy)
	}

	r1, err := Softmax(przykladLogity(), 1.0)
	if err != nil {
		t.Fatalf("Softmax T=1.0 zwrócił błąd: %v", err)
	}
	suma := 0.0
	for _, k := range r1 {
		suma += k.Prob
	}
	if math.Abs(suma-1.0) > 1e-9 {
		t.Errorf("suma prawdopodobieństw = %f, oczekiwano 1.0", suma)
	}

	rZimna, err := Softmax(przykladLogity(), 0.2)
	if err != nil {
		t.Fatalf("Softmax T=0.2 zwrócił błąd: %v", err)
	}
	rGoraca, err := Softmax(przykladLogity(), 1.5)
	if err != nil {
		t.Fatalf("Softmax T=1.5 zwrócił błąd: %v", err)
	}
	if !(rZimna[0].Prob > r1[0].Prob && r1[0].Prob > rGoraca[0].Prob) {
		t.Errorf("niższa temperatura powinna wyostrzać lidera: T=0.2(%.3f) > T=1.0(%.3f) > T=1.5(%.3f)",
			rZimna[0].Prob, r1[0].Prob, rGoraca[0].Prob)
	}

	if _, err := Softmax(przykladLogity(), -0.5); err == nil {
		t.Errorf("oczekiwano błędu dla ujemnej temperatury")
	}
}

func TestFiltrySamplingu(t *testing.T) {
	r, err := Softmax(przykladLogity(), 1.0)
	if err != nil {
		t.Fatalf("błąd Softmax: %v", err)
	}

	topK := FiltrTopK(r, 2)
	if len(topK) != 2 || topK[0].Token != "NIP" || topK[1].Token != "konta" {
		t.Errorf("FiltrTopK(2) zwrócił nieoczekiwaną listę: %+v", topK)
	}

	// Przy T=1.0: NIP ~60.1%, konta ~29.9%, razem ~90.0% -> top_p=0.85 zostawia 2 tokeny.
	topP := FiltrTopP(r, 0.85)
	if len(topP) != 2 {
		t.Errorf("FiltrTopP(0.85) zostawił %d tokenów, oczekiwano 2 (%+v)", len(topP), topP)
	}

	// min_p=0.10 przy p_max ~0.601 daje próg ~0.0601 -> zostają NIP (~0.601), konta (~0.299), zamówienia (~0.074).
	minP := FiltrMinP(r, 0.10)
	if len(minP) != 3 {
		t.Errorf("FiltrMinP(0.10) zostawił %d tokenów, oczekiwano 3 (%+v)", len(minP), minP)
	}
}

func TestRepeatPenalty(t *testing.T) {
	po, err := ZastosujRepeatPenalty(przykladLogity(), map[string]bool{"NIP": true, "smoka": true}, 1.5)
	if err != nil {
		t.Fatalf("nieoczekiwany błąd: %v", err)
	}
	// Dodatni logit maleje przez dzielenie (4.2 / 1.5 = 2.8), ujemny przez mnożenie (-1.5 * 1.5 = -2.25).
	if math.Abs(po[0].Logit-2.8) > 1e-9 {
		t.Errorf("NIP logit = %.4f, oczekiwano 2.8", po[0].Logit)
	}
	if math.Abs(po[4].Logit-(-2.25)) > 1e-9 {
		t.Errorf("smoka logit = %.4f, oczekiwano -2.25", po[4].Logit)
	}
}

func TestWyslijZapytanie(t *testing.T) {
	serwer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(`{"choices":[{"message":{"content":"Test."},"logprobs":{"content":[{"token":"Test","logprob":-0.1,"top_logprobs":[{"token":"Test","logprob":-0.1}]}]}}]}`))
		if err != nil {
			t.Errorf("błąd zapisu odpowiedzi testowej: %v", err)
		}
	}))
	defer serwer.Close()

	odp, err := wyslijZapytanie(context.Background(), serwer.Client(), serwer.URL, zadanieChat{Model: "test"})
	if err != nil {
		t.Fatalf("wyslijZapytanie zwróciło błąd: %v", err)
	}
	if odp.Choices[0].Message.Content != "Test." || len(odp.Choices[0].Logprobs.Content) != 1 {
		t.Errorf("nieoczekiwana odpowiedź: %+v", odp)
	}
}
