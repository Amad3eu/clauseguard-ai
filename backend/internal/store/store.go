// Package store guarda contratos, eventos e a trilha de auditoria.
// Memory para o modo zero-config, Postgres para api e worker em processos separados.
package store

import (
	"context"
	"errors"
	"time"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/domain"
)

var ErrNotFound = errors.New("contrato não encontrado")

type Store interface {
	CreateContract(ctx context.Context, c *domain.Contract) error
	GetContract(ctx context.Context, id string) (*domain.Contract, error)
	ListContracts(ctx context.Context) ([]domain.Contract, error)
	// Advance é um compare-and-swap: só aplica mutate e muda o status se o
	// contrato ainda estiver em from. Duas entregas da mesma mensagem não
	// avançam o contrato duas vezes.
	Advance(ctx context.Context, id string, from, to domain.Status, mutate func(*domain.Contract)) (*domain.Contract, error)
	AppendEvent(ctx context.Context, e domain.Event) (domain.Event, error)
	Events(ctx context.Context, contractID string, afterSeq int64) ([]domain.Event, error)
	AppendAudit(ctx context.Context, contractID, actor, action, payload string) (domain.AuditEntry, error)
	Audit(ctx context.Context, contractID string) ([]domain.AuditEntry, error)
}

// ErrStale volta quando o contrato já saiu de from (entrega duplicada ou corrida).
var ErrStale = errors.New("contrato já mudou de estado")

// now corta em microssegundos: é a precisão do timestamptz, e o hash da
// auditoria precisa dar o mesmo antes e depois de passar pelo banco.
func now() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

func checkTransition(current, from, to domain.Status) error {
	if current != from {
		return ErrStale
	}
	if !domain.CanTransition(from, to) {
		return domain.ErrInvalidTransition{From: from, To: to}
	}
	return nil
}
