# CLAUDE.md

Regras deste repositório para quem (pessoa ou agente) for mexer nele.

## Comandos

- Backend: `cd backend && go vet ./... && go test -race ./...`. Rodar: `go run ./cmd/api` (zero-config) ou api + `go run ./cmd/worker` com as variáveis do `.env.example`.
- Front: `cd frontend && npm run lint && npm run typecheck && npm test && npm run build`. O `typecheck` roda `next typegen` antes do `tsc`, porque o `PageProps` é gerado.
- Infra: `docker compose -f infra/docker-compose.yml up -d`. Mudou o `init.sql`? Ele só roda num volume novo: `down -v` antes.

## Regras que não se negociam

- PII é mascarada em `pipeline.Submit`, antes de banco e fila. Nada grava, publica ou manda para modelo o texto original.
- Status só muda por `store.Advance` (compare-and-swap). Nenhuma etapa escreve status direto.
- Não existe caminho para `approved` ou `rejected` fora de `awaiting_approval` + `Pipeline.Decide`. Não adicione um.
- `audit_logs` é append-only. Qualquer coisa que precise "corrigir" a trilha grava um elo novo.
- Risco desconhecido vira `high`, nunca `low`.
- Mensagem da fila leva só o id do contrato. O estado vem do store.

## Convenções

- Código e identificadores em inglês; comentários, README e mensagens de erro em português, explicando o porquê.
- Toda interface externa tem as duas implementações: memória (zero-config, testes) e real (Postgres, NATS, Redis, OpenAI). Mudou uma, muda a outra.
- Os tipos de `frontend/src/lib/api.ts` espelham `backend/internal/domain`. Mudou o JSON, muda os dois.
- Teste novo de regra central: quebre a regra de propósito e confira que o teste falha.
- Atalho com limite conhecido leva comentário `shortcut: <limite>, <quando trocar>`.
