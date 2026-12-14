package store

import (
	"context"
	"sort"
	"sync"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/domain"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/governance"
)

type Memory struct {
	mu        sync.Mutex
	contracts map[string]*domain.Contract
	events    []domain.Event
	audit     map[string][]domain.AuditEntry
	seq       int64
}

func NewMemory() *Memory {
	return &Memory{contracts: map[string]*domain.Contract{}, audit: map[string][]domain.AuditEntry{}}
}

// clone evita que quem lê altere o estado guardado sem passar por Advance.
func clone(c *domain.Contract) *domain.Contract {
	cp := *c
	cp.Clauses = append([]domain.Clause(nil), c.Clauses...)
	cp.PIIFindings = append([]domain.PIIHit(nil), c.PIIFindings...)
	return &cp
}

func (m *Memory) CreateContract(_ context.Context, c *domain.Contract) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	c.CreatedAt, c.UpdatedAt = now(), now()
	m.contracts[c.ID] = clone(c)
	return nil
}

func (m *Memory) GetContract(_ context.Context, id string) (*domain.Contract, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.contracts[id]
	if !ok {
		return nil, ErrNotFound
	}
	return clone(c), nil
}

func (m *Memory) ListContracts(_ context.Context) ([]domain.Contract, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]domain.Contract, 0, len(m.contracts))
	for _, c := range m.contracts {
		out = append(out, *clone(c))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (m *Memory) Advance(_ context.Context, id string, from, to domain.Status, mutate func(*domain.Contract)) (*domain.Contract, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.contracts[id]
	if !ok {
		return nil, ErrNotFound
	}
	if err := checkTransition(c.Status, from, to); err != nil {
		return nil, err
	}
	next := clone(c)
	if mutate != nil {
		mutate(next)
	}
	next.Status, next.UpdatedAt = to, now()
	m.contracts[id] = next
	return clone(next), nil
}

func (m *Memory) AppendEvent(_ context.Context, e domain.Event) (domain.Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seq++
	e.Seq, e.At = m.seq, now()
	m.events = append(m.events, e)
	return e, nil
}

func (m *Memory) Events(_ context.Context, id string, after int64) ([]domain.Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.Event
	for _, e := range m.events {
		if e.ContractID == id && e.Seq > after {
			out = append(out, e)
		}
	}
	return out, nil
}

func (m *Memory) AppendAudit(_ context.Context, id, actor, action, payload string) (domain.AuditEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	chain := m.audit[id]
	prev := governance.GenesisHash
	if len(chain) > 0 {
		prev = chain[len(chain)-1].Hash
	}
	e := domain.AuditEntry{Seq: int64(len(chain) + 1), ContractID: id, Actor: actor, Action: action, Payload: payload, PrevHash: prev, At: now()}
	e.Hash = governance.Seal(e)
	m.audit[id] = append(chain, e)
	return e, nil
}

func (m *Memory) Audit(_ context.Context, id string) ([]domain.AuditEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.AuditEntry(nil), m.audit[id]...), nil
}
