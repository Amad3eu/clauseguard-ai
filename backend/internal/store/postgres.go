package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/domain"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/governance"
)

// Postgres usa o schema de infra/init.sql.
type Postgres struct{ pool *pgxpool.Pool }

func NewPostgres(pool *pgxpool.Pool) *Postgres { return &Postgres{pool: pool} }

const contractCols = `id, title, status, sanitized_text, pii_findings, draft_opinion, final_opinion, reviewer, review_note, created_at, updated_at, decided_at`

func scanContract(row pgx.Row) (*domain.Contract, error) {
	var c domain.Contract
	var pii []byte
	err := row.Scan(&c.ID, &c.Title, &c.Status, &c.SanitizedText, &pii, &c.DraftOpinion, &c.FinalOpinion, &c.Reviewer, &c.ReviewNote, &c.CreatedAt, &c.UpdatedAt, &c.DecidedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(pii, &c.PIIFindings)
	return &c, nil
}

func (p *Postgres) CreateContract(ctx context.Context, c *domain.Contract) error {
	c.CreatedAt, c.UpdatedAt = now(), now()
	pii, _ := json.Marshal(c.PIIFindings)
	_, err := p.pool.Exec(ctx, `INSERT INTO contracts (`+contractCols+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		c.ID, c.Title, c.Status, c.SanitizedText, pii, c.DraftOpinion, c.FinalOpinion, c.Reviewer, c.ReviewNote, c.CreatedAt, c.UpdatedAt, c.DecidedAt)
	return err
}

func (p *Postgres) GetContract(ctx context.Context, id string) (*domain.Contract, error) {
	c, err := scanContract(p.pool.QueryRow(ctx, `SELECT `+contractCols+` FROM contracts WHERE id = $1`, id))
	if err != nil {
		return nil, err
	}
	c.Clauses, err = loadClauses(ctx, p.pool, id)
	return c, err
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func loadClauses(ctx context.Context, q querier, id string) ([]domain.Clause, error) {
	rows, err := q.Query(ctx, `SELECT data FROM clauses WHERE contract_id = $1 ORDER BY idx`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Clause
	for rows.Next() {
		var raw []byte
		var c domain.Clause
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (p *Postgres) ListContracts(ctx context.Context) ([]domain.Contract, error) {
	rows, err := p.pool.Query(ctx, `SELECT `+contractCols+` FROM contracts ORDER BY created_at DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Contract
	for rows.Next() {
		c, err := scanContract(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// cláusulas entram para a lista mostrar risco; um SELECT só para todos
	byID := map[string]int{}
	ids := make([]string, len(out))
	for i, c := range out {
		byID[c.ID], ids[i] = i, c.ID
	}
	crows, err := p.pool.Query(ctx, `SELECT contract_id, data FROM clauses WHERE contract_id = ANY($1) ORDER BY contract_id, idx`, ids)
	if err != nil {
		return nil, err
	}
	defer crows.Close()
	for crows.Next() {
		var id string
		var raw []byte
		var cl domain.Clause
		if err := crows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		if json.Unmarshal(raw, &cl) == nil {
			out[byID[id]].Clauses = append(out[byID[id]].Clauses, cl)
		}
	}
	return out, crows.Err()
}

func (p *Postgres) Advance(ctx context.Context, id string, from, to domain.Status, mutate func(*domain.Contract)) (*domain.Contract, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // depois do Commit é no-op

	// FOR UPDATE segura a linha: dois workers com a mesma mensagem fazem fila aqui.
	c, err := scanContract(tx.QueryRow(ctx, `SELECT `+contractCols+` FROM contracts WHERE id = $1 FOR UPDATE`, id))
	if err != nil {
		return nil, err
	}
	if err := checkTransition(c.Status, from, to); err != nil {
		return nil, err
	}
	if c.Clauses, err = loadClauses(ctx, tx, id); err != nil {
		return nil, err
	}
	if mutate != nil {
		mutate(c)
	}
	c.Status, c.UpdatedAt = to, now()
	pii, _ := json.Marshal(c.PIIFindings)
	_, err = tx.Exec(ctx, `UPDATE contracts SET status=$2, sanitized_text=$3, pii_findings=$4, draft_opinion=$5, final_opinion=$6,
		reviewer=$7, review_note=$8, updated_at=$9, decided_at=$10 WHERE id=$1`,
		id, c.Status, c.SanitizedText, pii, c.DraftOpinion, c.FinalOpinion, c.Reviewer, c.ReviewNote, c.UpdatedAt, c.DecidedAt)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM clauses WHERE contract_id = $1`, id); err != nil {
		return nil, err
	}
	for _, cl := range c.Clauses {
		data, _ := json.Marshal(cl)
		if _, err := tx.Exec(ctx, `INSERT INTO clauses (contract_id, idx, risk, routed, data) VALUES ($1,$2,$3,$4,$5)`,
			id, cl.Index, cl.Risk, cl.Routed, data); err != nil {
			return nil, err
		}
	}
	return c, tx.Commit(ctx)
}

func (p *Postgres) AppendEvent(ctx context.Context, e domain.Event) (domain.Event, error) {
	e.At = now()
	err := p.pool.QueryRow(ctx, `INSERT INTO contract_events (contract_id, stage, message, status, at) VALUES ($1,$2,$3,$4,$5) RETURNING seq`,
		e.ContractID, e.Stage, e.Message, e.Status, e.At).Scan(&e.Seq)
	return e, err
}

func (p *Postgres) Events(ctx context.Context, id string, after int64) ([]domain.Event, error) {
	rows, err := p.pool.Query(ctx, `SELECT seq, contract_id, stage, message, status, at FROM contract_events WHERE contract_id = $1 AND seq > $2 ORDER BY seq`, id, after)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (domain.Event, error) {
		var e domain.Event
		err := r.Scan(&e.Seq, &e.ContractID, &e.Stage, &e.Message, &e.Status, &e.At)
		return e, err
	})
}

func (p *Postgres) AppendAudit(ctx context.Context, id, actor, action, payload string) (domain.AuditEntry, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return domain.AuditEntry{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// trava por contrato: sem ela, dois elos simultâneos apontariam para o mesmo anterior
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, id); err != nil {
		return domain.AuditEntry{}, err
	}
	e := domain.AuditEntry{ContractID: id, Actor: actor, Action: action, Payload: payload, PrevHash: governance.GenesisHash, At: now()}
	err = tx.QueryRow(ctx, `SELECT seq, hash FROM audit_logs WHERE contract_id = $1 ORDER BY seq DESC LIMIT 1`, id).Scan(&e.Seq, &e.PrevHash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return e, err
	}
	if errors.Is(err, pgx.ErrNoRows) {
		e.PrevHash = governance.GenesisHash
	}
	e.Seq++
	e.Hash = governance.Seal(e)
	_, err = tx.Exec(ctx, `INSERT INTO audit_logs (contract_id, seq, actor, action, payload, prev_hash, hash, at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		e.ContractID, e.Seq, e.Actor, e.Action, e.Payload, e.PrevHash, e.Hash, e.At)
	if err != nil {
		return e, err
	}
	return e, tx.Commit(ctx)
}

func (p *Postgres) Audit(ctx context.Context, id string) ([]domain.AuditEntry, error) {
	rows, err := p.pool.Query(ctx, `SELECT seq, contract_id, actor, action, payload, prev_hash, hash, at FROM audit_logs WHERE contract_id = $1 ORDER BY seq`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (domain.AuditEntry, error) {
		var e domain.AuditEntry
		err := r.Scan(&e.Seq, &e.ContractID, &e.Actor, &e.Action, &e.Payload, &e.PrevHash, &e.Hash, &e.At)
		e.At = e.At.UTC()
		return e, err
	})
}
