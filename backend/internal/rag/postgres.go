package rag

import (
	"context"
	"strconv"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/domain"
)

// PgIndex faz a mesma busca híbrida dentro do Postgres: pgvector (cosseno) e
// full-text search em português, fundidos por RRF numa consulta só.
type PgIndex struct {
	pool *pgxpool.Pool
	emb  Embedder
}

func NewPgIndex(pool *pgxpool.Pool, emb Embedder) *PgIndex { return &PgIndex{pool: pool, emb: emb} }

// Seed grava as políticas com o embedding calculado pelo mesmo Embedder da busca.
func (p *PgIndex) Seed(ctx context.Context, policies []domain.Policy) error {
	batch := &pgx.Batch{}
	for _, pol := range policies {
		batch.Queue(`INSERT INTO policies (id, title, body, embedding) VALUES ($1, $2, $3, $4::vector)
			ON CONFLICT (id) DO UPDATE SET title = EXCLUDED.title, body = EXCLUDED.body, embedding = EXCLUDED.embedding`,
			pol.ID, pol.Title, pol.Body, vectorLiteral(p.emb.Embed(pol.Title+" "+pol.Body)))
	}
	return p.pool.SendBatch(ctx, batch).Close()
}

const hybridSQL = `
WITH vec AS (
	SELECT id, ROW_NUMBER() OVER (ORDER BY embedding <=> $1::vector) AS r
	FROM policies ORDER BY embedding <=> $1::vector LIMIT 20
), lex AS (
	SELECT id, ROW_NUMBER() OVER (ORDER BY ts_rank_cd(tsv, q) DESC) AS r
	FROM policies, to_tsquery('pt_unaccent', $2) q
	WHERE $2 <> '' AND tsv @@ q
	ORDER BY ts_rank_cd(tsv, q) DESC LIMIT 20
)
SELECT p.id, p.title,
	COALESCE(1.0 / ($3 + vec.r), 0) + COALESCE(1.0 / ($3 + lex.r), 0) AS score
FROM policies p
LEFT JOIN vec ON vec.id = p.id
LEFT JOIN lex ON lex.id = p.id
WHERE vec.id IS NOT NULL OR lex.id IS NOT NULL
ORDER BY score DESC
LIMIT $4`

func (p *PgIndex) Search(ctx context.Context, query string, k int) ([]domain.PolicyMatch, error) {
	rows, err := p.pool.Query(ctx, hybridSQL, vectorLiteral(p.emb.Embed(query)), orQuery(query), RRFK, k)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (domain.PolicyMatch, error) {
		var m domain.PolicyMatch
		err := r.Scan(&m.PolicyID, &m.Title, &m.Score)
		return m, err
	})
}

// orQuery monta "multa | diaria | limite": OR, porque uma cláusula inteira em AND
// quase nunca casa com uma política. Só letras entram, o que também impede
// que o texto do contrato quebre a sintaxe do to_tsquery.
func orQuery(text string) string {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) })
	var keep []string
	for _, w := range words {
		// Tokens tira acento e descarta stopword: palavra que some ali não entra aqui
		if len([]rune(w)) >= 4 && len(Tokens(w)) > 0 {
			keep = append(keep, w)
		}
	}
	return strings.Join(keep, " | ")
}

func vectorLiteral(v []float32) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, x := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(x), 'f', -1, 32))
	}
	b.WriteByte(']')
	return b.String()
}
