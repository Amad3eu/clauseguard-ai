-- Schema do ClauseGuard AI. Roda sozinho na primeira subida do container
-- (docker-entrypoint-initdb.d). A API grava as políticas na partida (Seed).

CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS unaccent;

-- O stemmer "portuguese" sozinho guarda o acento: "automática" vira 'automát' e
-- não casa com "automaticamente" ('automat'). Esta configuração tira o acento antes.
DO $$ BEGIN
    CREATE TEXT SEARCH CONFIGURATION pt_unaccent (COPY = portuguese);
    ALTER TEXT SEARCH CONFIGURATION pt_unaccent
        ALTER MAPPING FOR hword, hword_part, word WITH unaccent, portuguese_stem;
EXCEPTION WHEN unique_violation THEN NULL;
END $$;

-- Políticas de compliance: embedding para a busca vetorial e tsvector para a lexical.
CREATE TABLE IF NOT EXISTS policies (
    id         TEXT PRIMARY KEY,
    title      TEXT NOT NULL,
    body       TEXT NOT NULL,
    embedding  vector(256) NOT NULL,  -- bate com rag.Dim
    tsv        tsvector GENERATED ALWAYS AS (to_tsvector('pt_unaccent', title || ' ' || body)) STORED
);
-- HNSW com cosseno; com 10 políticas o planner nem usa, mas é o índice certo quando crescer.
CREATE INDEX IF NOT EXISTS policies_embedding_idx ON policies USING hnsw (embedding vector_cosine_ops);
CREATE INDEX IF NOT EXISTS policies_tsv_idx ON policies USING gin (tsv);

-- Só o texto sanitizado é gravado: o original com PII nunca chega aqui.
CREATE TABLE IF NOT EXISTS contracts (
    id             TEXT PRIMARY KEY,
    title          TEXT NOT NULL,
    status         TEXT NOT NULL CHECK (status IN ('received','sanitized','retrieved','classified','awaiting_approval','approved','rejected','failed')),
    sanitized_text TEXT NOT NULL,
    pii_findings   JSONB NOT NULL DEFAULT '[]',
    draft_opinion  TEXT NOT NULL DEFAULT '',
    final_opinion  TEXT NOT NULL DEFAULT '',
    reviewer       TEXT NOT NULL DEFAULT '',
    review_note    TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL,
    updated_at     TIMESTAMPTZ NOT NULL,
    decided_at     TIMESTAMPTZ,
    -- parecer final só com alguém responsável por ele
    CHECK (status NOT IN ('approved','rejected') OR (reviewer <> '' AND decided_at IS NOT NULL))
);
CREATE INDEX IF NOT EXISTS contracts_status_idx ON contracts (status);

CREATE TABLE IF NOT EXISTS clauses (
    contract_id TEXT NOT NULL REFERENCES contracts(id) ON DELETE CASCADE,
    idx         INT  NOT NULL,
    risk        TEXT NOT NULL DEFAULT '',
    routed      TEXT NOT NULL DEFAULT '',
    data        JSONB NOT NULL,  -- domain.Clause inteira: texto, políticas, custo, latência
    PRIMARY KEY (contract_id, idx)
);

-- Eventos da timeline: o SSE manda daqui o histórico de quem conecta tarde.
CREATE TABLE IF NOT EXISTS contract_events (
    seq         BIGSERIAL PRIMARY KEY,
    contract_id TEXT NOT NULL REFERENCES contracts(id) ON DELETE CASCADE,
    stage       TEXT NOT NULL,
    message     TEXT NOT NULL,
    status      TEXT NOT NULL,
    at          TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS contract_events_contract_idx ON contract_events (contract_id, seq);

-- Trilha de auditoria encadeada por hash (governance.Seal). Sem FK de propósito:
-- a trilha sobrevive mesmo que o contrato seja apagado.
CREATE TABLE IF NOT EXISTS audit_logs (
    contract_id TEXT NOT NULL,
    seq         BIGINT NOT NULL,
    actor       TEXT NOT NULL,
    action      TEXT NOT NULL,
    payload     TEXT NOT NULL,
    prev_hash   CHAR(64) NOT NULL,
    hash        CHAR(64) NOT NULL UNIQUE,
    at          TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (contract_id, seq)
);

-- Imutável no banco também: UPDATE e DELETE falham para qualquer usuário da aplicação.
CREATE OR REPLACE FUNCTION audit_logs_immutable() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs é append-only';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS audit_logs_no_update ON audit_logs;
CREATE TRIGGER audit_logs_no_update BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION audit_logs_immutable();
