// Package domain guarda as entidades e a máquina de estados do contrato.
// Nada aqui conhece banco, fila ou modelo: é o vocabulário comum das camadas.
package domain

import (
	"fmt"
	"time"
)

type Status string

const (
	StatusReceived         Status = "received"
	StatusSanitized        Status = "sanitized"
	StatusRetrieved        Status = "retrieved"
	StatusClassified       Status = "classified"
	StatusAwaitingApproval Status = "awaiting_approval"
	StatusApproved         Status = "approved"
	StatusRejected         Status = "rejected"
	StatusFailed           Status = "failed"
)

// transitions é a máquina de estados inteira. Aprovado e rejeitado só saem
// de awaiting_approval: nenhum parecer final existe sem uma pessoa decidir (HITL).
var transitions = map[Status][]Status{
	StatusReceived:         {StatusSanitized, StatusFailed},
	StatusSanitized:        {StatusRetrieved, StatusFailed},
	StatusRetrieved:        {StatusClassified, StatusFailed},
	StatusClassified:       {StatusAwaitingApproval, StatusFailed},
	StatusAwaitingApproval: {StatusApproved, StatusRejected},
}

// CanTransition diz se from → to é permitido.
func CanTransition(from, to Status) bool {
	for _, s := range transitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

// ErrInvalidTransition volta quando alguém tenta pular etapa.
type ErrInvalidTransition struct{ From, To Status }

func (e ErrInvalidTransition) Error() string {
	return fmt.Sprintf("transição inválida: %s -> %s", e.From, e.To)
}

type Risk string

const (
	RiskLow    Risk = "low"
	RiskMedium Risk = "medium"
	RiskHigh   Risk = "high"
)

// Contract guarda só o texto já sanitizado: o original com PII nunca é persistido.
type Contract struct {
	ID            string     `json:"id"`
	Title         string     `json:"title"`
	Status        Status     `json:"status"`
	SanitizedText string     `json:"sanitized_text"`
	PIIFindings   []PIIHit   `json:"pii_findings"`
	Clauses       []Clause   `json:"clauses"`
	DraftOpinion  string     `json:"draft_opinion"`
	FinalOpinion  string     `json:"final_opinion"`
	Reviewer      string     `json:"reviewer,omitempty"`
	ReviewNote    string     `json:"review_note,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	DecidedAt     *time.Time `json:"decided_at,omitempty"`
}

// PIIHit conta o que foi mascarado, sem guardar o valor.
type PIIHit struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

type Clause struct {
	Index        int           `json:"index"`
	Text         string        `json:"text"`
	Policies     []PolicyMatch `json:"policies"`
	Category     string        `json:"category"`
	Risk         Risk          `json:"risk"`
	Rationale    string        `json:"rationale"`
	Model        string        `json:"model"`
	Routed       string        `json:"routed"` // "specialist", "reasoning" ou "cache"
	Confidence   float64       `json:"confidence"`
	InputTokens  int           `json:"input_tokens"`
	OutputTokens int           `json:"output_tokens"`
	CostUSD      float64       `json:"cost_usd"`
	// BaselineUSD é quanto a cláusula custaria se tudo fosse para o modelo de
	// raciocínio: a diferença é a economia que o roteador mostra no FinOps.
	BaselineUSD float64 `json:"baseline_usd"`
	LatencyMs   int64   `json:"latency_ms"`
}

type Policy struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

type PolicyMatch struct {
	PolicyID string  `json:"policy_id"`
	Title    string  `json:"title"`
	Score    float64 `json:"score"` // pontuação RRF
}

// Event é o que a timeline do front mostra, em ordem de Seq.
type Event struct {
	Seq        int64     `json:"seq"`
	ContractID string    `json:"contract_id"`
	Stage      string    `json:"stage"`
	Message    string    `json:"message"`
	Status     Status    `json:"status"`
	At         time.Time `json:"at"`
}

// AuditEntry é um elo da trilha encadeada por hash (ver governance.Chain).
type AuditEntry struct {
	Seq        int64     `json:"seq"`
	ContractID string    `json:"contract_id"`
	Actor      string    `json:"actor"`
	Action     string    `json:"action"`
	Payload    string    `json:"payload"`
	PrevHash   string    `json:"prev_hash"`
	Hash       string    `json:"hash"`
	At         time.Time `json:"at"`
}

// Subjects da fila. Cada etapa consome um e publica o seguinte.
const (
	SubjectUploaded   = "contract.uploaded"
	SubjectSanitized  = "contract.sanitized"
	SubjectRetrieved  = "contract.retrieved"
	SubjectClassified = "contract.classified"
	SubjectProgress   = "progress" // progress.<id>, efêmero, só para o SSE
)

// Message é o corpo de toda mensagem da fila: só o id. O estado mora no store,
// então uma reentrega nunca carrega dado velho.
type Message struct {
	ContractID string `json:"contract_id"`
}
