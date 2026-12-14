# ClauseGuard AI

Auditoria e triagem de contratos e editais, orientada a eventos. O documento entra pela API, tem CPF, CNPJ e e-mail mascarados antes de ser gravado, passa por uma esteira assíncrona (segmentação, Hybrid RAG contra as políticas de compliance, classificação roteada entre dois modelos) e para numa fila de aprovação humana. O parecer final só existe depois que uma pessoa aprova ou rejeita.

![Visualizador de contrato](docs/contrato.png)

## Rodar em 1 minuto (sem Docker, sem chave de API)

```bash
# terminal 1: API com o worker embutido, tudo em memória, provedor mock
cd backend && go run ./cmd/api

# terminal 2: front
cd frontend && npm install && npm run dev
```

Abra http://localhost:3000, clique em um dos três exemplos e em **Auditar**. A timeline mostra cada etapa ao vivo (SSE). No fim, o parecer preliminar espera a sua decisão.

## Rodar o modo distribuído

```bash
docker compose -f infra/docker-compose.yml up -d     # Postgres 16 + pgvector, NATS JetStream, Redis

export DATABASE_URL=postgres://clauseguard:clauseguard@localhost:5432/clauseguard
export NATS_URL=nats://localhost:4222
export REDIS_URL=redis://localhost:6379/0

cd backend
go run ./cmd/api        # só recebe, publica e serve o SSE
go run ./cmd/worker     # quantas réplicas quiser; os consumers duráveis dividem as mensagens
```

As variáveis estão todas em [.env.example](.env.example). Para usar modelos reais, defina `LLM_BASE_URL`, `LLM_API_KEY`, `SPECIALIST_MODEL` e `REASONING_MODEL` (qualquer API compatível com `/chat/completions`: OpenAI, vLLM servindo um modelo fine-tuned, Ollama).

## Arquitetura orientada a eventos

```mermaid
flowchart LR
    UI[Next.js 16<br/>painel, fila HITL] -- POST /api/contracts --> API
    API -- SSE /events --> UI

    subgraph API[cmd/api]
        PII[Sanitizador de PII<br/>CPF, CNPJ, e-mail]
    end

    PII -- só texto mascarado --> DB[(PostgreSQL 16<br/>pgvector + FTS)]
    API -- contract.uploaded --> JS{{NATS JetStream<br/>stream CLAUSEGUARD}}

    subgraph W[cmd/worker, N réplicas]
        ING[ingest<br/>segmenta cláusulas]
        RAG[retrieve<br/>Hybrid RAG + RRF]
        RT[classify<br/>Model Router]
        AUD[audit<br/>parecer preliminar]
    end

    JS -- uploaded --> ING -- sanitized --> JS
    JS -- sanitized --> RAG -- retrieved --> JS
    JS -- retrieved --> RT -- classified --> JS
    JS -- classified --> AUD

    RAG <--> DB
    RT <--> CACHE[(Redis<br/>cache semântico)]
    W -- progress.id --> NATS[(NATS core)] --> API
    AUD -- awaiting_approval --> DB
    UI -- POST /decision --> API -- approved / rejected --> DB
```

Cada etapa lê o contrato do banco e avança o status com um compare-and-swap: trava a linha com `SELECT ... FOR UPDATE`, confere se o status ainda é o de onde a etapa partiu e só então grava. Duas entregas da mesma mensagem nunca avançam o contrato duas vezes, e a segunda entrega é confirmada sem chamar o modelo de novo. A mensagem da fila leva só o id: uma reentrega nunca traz dado velho.

O progresso vai por NATS puro (efêmero, em leque) e também é gravado em `contract_events`. Quem abre a tela tarde recebe o histórico do banco, e quem reconecta manda o `Last-Event-ID` e recebe só o que perdeu.

Sem `NATS_URL`, o broker é uma implementação em memória com a mesma interface (reentrega com limite, wildcard `>`), e o worker roda dentro do processo da API.

## Roteamento de modelos

```mermaid
flowchart TD
    C[Cláusula + 3 políticas do RAG] --> SC{Cache semântico<br/>cosseno ≥ 0,97?}
    SC -- sim --> HIT[Veredito do cache<br/>custo zero]
    SC -- não --> SP[Modelo especialista / fine-tuned<br/>saída JSON: categoria, risco, confiança]
    SP --> D{risco alto<br/>ou confiança abaixo de 0,7?}
    D -- não --> OUT[Veredito do especialista]
    D -- sim --> RS[Modelo de raciocínio<br/>pesa ressalvas, cita políticas]
    RS --> OUT2[Veredito do raciocínio]
    OUT --> PUT[Grava no cache]
    OUT2 --> PUT
```

O especialista resolve a maior parte das cláusulas. O modelo caro só entra quando o especialista marca risco alto ou não tem confiança, por exemplo numa cláusula com "salvo", "exceto" ou "desde que". Nos três exemplos do front, 11 de 17 cláusulas ficaram no especialista, e a economia contra mandar tudo para o raciocínio ficou em 63%. Reenviar o mesmo documento custou zero: todas as cláusulas vieram do cache.

Cada cláusula grava tokens, custo, latência e quanto custaria no modelo de raciocínio. O painel FinOps (`GET /api/metrics`) soma isso a partir do banco, então funciona com a API e os workers em processos separados.

Se o modelo devolver um risco fora do enum, o roteador grava `high`, e a cláusula vai para a revisão humana como de alto risco.

## Hybrid RAG

Duas buscas sobre as políticas, fundidas por Reciprocal Rank Fusion (`score = Σ 1/(60 + posição)`):

- Vetorial: pgvector com índice HNSW e distância de cosseno.
- Lexical: full-text search do Postgres com uma configuração `pt_unaccent` (unaccent + stemmer português). Sem ela, "automática" vira `automát` e não casa com "automaticamente" (`automat`).

RRF usa só a posição, então o cosseno e o `ts_rank_cd` não precisam estar na mesma escala. O modo em memória faz o mesmo com cosseno e BM25.

## Governança

- PII: CPF e CNPJ são validados pelo dígito verificador quando vêm só com dígitos (número de processo não vira CPF). Formatados com máscara são mascarados sempre. O mesmo documento recebe o mesmo marcador (`[CPF_1]`), para o modelo ainda perceber que duas cláusulas falam da mesma parte. A sanitização acontece na API, antes do banco e da fila: o texto original não é gravado em lugar nenhum.
- Trilha de auditoria: cada elo guarda o hash do anterior (SHA-256 sobre todos os campos com separador). `GET /api/contracts/{id}/audit` recalcula a cadeia e diz onde ela quebrou. No banco, um trigger recusa `UPDATE` e `DELETE` em `audit_logs`.
- HITL: a máquina de estados não tem caminho de `classified` para `approved`. Rejeitar exige justificativa, e a decisão grava quem decidiu. O banco também tem um `CHECK` que barra contrato aprovado sem revisor.

## Testes

```bash
cd backend && go test -race ./...
cd frontend && npm run lint && npm run typecheck && npm test && npm run build
```

O backend tem testes de ponta a ponta da esteira e da API HTTP (incluindo o SSE), com o provedor mock contando cada chamada. Quatro regras foram quebradas de propósito, uma de cada vez, para conferir que os testes pegam cada uma:

| Regra quebrada | Testes que falharam |
|---|---|
| Permitir `classified → approved` (pular o HITL) | 2 |
| Tirar o compare-and-swap do store | 3 |
| Nunca escalar para o raciocínio | 4 |
| Não mascarar PII na entrada | 2 |

O modo distribuído foi conferido à mão com o compose: API e dois workers no JetStream, os três exemplos processados, workers derrubados com um documento na fila e retomando ao voltar, `UPDATE` em `audit_logs` recusado pelo trigger.

## Limites conhecidos

- **Não foi testado com modelo real.** O provedor mock decide por regras fixas. O `OpenAIProvider` está pronto, mas nunca rodou contra uma API de verdade.
- O embedding é feature hashing de palavras e bigramas (`HashEmbedder`): reproduzível e sem rede, mas sem semântica. Para trocar, basta implementar a interface `Embedder` com um modelo de embedding de dimensão 256 e mudar uma linha em `internal/app`.
- Upload aceita texto e `.txt`. PDF e DOCX pediriam um extrator antes da API.
- Sem autenticação: o revisor é um campo de texto livre.
- Se o modelo falhar 5 vezes seguidas numa etapa, a mensagem é descartada e o contrato fica parado no status em que estava. O caminho certo é uma fila de dead-letter que marque `failed`.
- O cache semântico no Redis percorre a lista toda (até 2.000 itens). Acima disso, o certo é o índice vetorial do Redis Stack.

## Estrutura

```text
backend/
  cmd/api, cmd/worker   dois binários, mesma montagem (internal/app)
  internal/domain       entidades e máquina de estados
  internal/governance   sanitizador de PII e trilha encadeada
  internal/rag          embedding, RRF, índice em memória e pgvector
  internal/ai           roteador, cache semântico, provedores mock e OpenAI
  internal/broker       NATS JetStream e broker em memória
  internal/store        Postgres e memória, com Advance (compare-and-swap)
  internal/pipeline     as quatro etapas da esteira e a decisão humana
  internal/httpapi      HTTP, SSE e métricas FinOps
frontend/src
  app                   painel, /contracts/[id] e /approvals
  components            timeline SSE, visualizador dividido, fila HITL, upload
infra/                  docker-compose.yml e init.sql
```

![Painel FinOps](docs/painel.png)
