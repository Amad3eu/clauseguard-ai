package rag

import (
	"context"
	"testing"
)

func TestFuseRRFRewardsAgreement(t *testing.T) {
	// "b" é 2º nos dois rankings; "a" é 1º num só. Concordância vence.
	s := FuseRRF([]string{"a", "b"}, []string{"c", "b"})
	if !(s["b"] > s["a"] && s["b"] > s["c"]) {
		t.Fatalf("RRF não premiou o documento presente nos dois rankings: %v", s)
	}
}

func TestHybridSearchFindsPolicy(t *testing.T) {
	idx := NewMemoryIndex(HashEmbedder{}, Policies)
	cases := map[string]string{
		"A CONTRATADA pagará multa diária de 2% sem limite por atraso na entrega.":             "POL-002",
		"O operador tratará dados pessoais dos titulares e poderá transferi-los ao exterior.": "POL-003",
		"Fica eleito o foro de Nova York, aplicando-se a lei estrangeira.":                     "POL-005",
		"A disponibilidade mínima do SLA será de 99,99% com desconto por indisponibilidade.":  "POL-010",
	}
	for clause, want := range cases {
		got, err := idx.Search(context.Background(), clause, 3)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) == 0 || got[0].PolicyID != want {
			t.Errorf("%q: esperava %s em 1º, veio %v", clause, want, got)
		}
	}
}

func TestTokensNormalize(t *testing.T) {
	got := Tokens("Multas e RESCISÃO")
	if len(got) != 2 || got[0] != "multa" || got[1] != "rescisao" {
		t.Fatalf("normalização inesperada: %v", got)
	}
}

func TestOrQueryDropsDomainNoise(t *testing.T) {
	got := orQuery("Este contrato será renovado automaticamente; a CONTRATADA's")
	if got != "renovado | automaticamente" {
		t.Fatalf("tsquery inesperada: %q", got)
	}
}

func TestRenewalFindsRenewalPolicy(t *testing.T) {
	idx := NewMemoryIndex(HashEmbedder{}, Policies)
	got, _ := idx.Search(context.Background(), "DA RENOVAÇÃO. Este contrato será renovado automaticamente por períodos de 12 meses.", 1)
	if got[0].PolicyID != "POL-004" {
		t.Fatalf("esperava POL-004, veio %v", got)
	}
}
