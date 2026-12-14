// Package ai roteia a classificação de cada cláusula entre um modelo
// especialista (barato, saída estruturada) e um modelo de raciocínio
// (caro, só para o que é de alto risco ou incerto), com cache semântico na frente.
package ai

import (
	"context"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/domain"
)

// Request leva o prompt pronto e também os dados crus, para o provedor mock
// decidir sem precisar interpretar texto.
type Request struct {
	Model    string
	System   string
	Prompt   string
	Clause   string
	Policies []domain.PolicyMatch
}

type Response struct {
	Text         string
	InputTokens  int
	OutputTokens int
}

type Provider interface {
	Complete(ctx context.Context, req Request) (Response, error)
}

// Verdict é o JSON que os dois modelos devolvem.
type Verdict struct {
	Category   string      `json:"category"`
	Risk       domain.Risk `json:"risk"`
	Confidence float64     `json:"confidence"`
	Rationale  string      `json:"rationale"`
}
