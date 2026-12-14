package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/ai"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/broker"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/domain"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/governance"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/rag"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/store"
)

const contract = `CONTRATO DE PRESTAÇÃO DE SERVIÇOS
Contratante: Exemplo Ltda, CNPJ 11.222.333/0001-81, e-mail juridico@exemplo.com.br.

CLÁUSULA 1 - O pagamento será feito em 30 dias após a emissão da nota fiscal.

CLÁUSULA 2 - A CONTRATADA responde de forma ilimitada por qualquer dano causado à CONTRATANTE.

CLÁUSULA 3 - O contrato será renovado automaticamente por iguais períodos.
`

func newPipeline(t *testing.T) (*Pipeline, *ai.MockProvider, context.Context) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	mock := ai.NewMockProvider("reasoner")
	p := &Pipeline{
		Store:     store.NewMemory(),
		Broker:    broker.NewMemory(),
		Retriever: rag.NewMemoryIndex(rag.HashEmbedder{}, rag.Policies),
		Router: ai.NewRouter(ai.RouterConfig{SpecialistModel: "specialist", ReasoningModel: "reasoner",
			SpecialistPrice: ai.Price{InputPerM: 0.1, OutputPerM: 0.4}, ReasoningPrice: ai.Price{InputPerM: 3, OutputPerM: 15}, MinConfidence: 0.7},
			mock, ai.NewMemoryCache(0.97), rag.HashEmbedder{}),
	}
	if err := p.Start(ctx); err != nil {
		t.Fatal(err)
	}
	return p, mock, ctx
}

func waitStatus(t *testing.T, s store.Store, id string, want domain.Status) *domain.Contract {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		c, _ := s.GetContract(context.Background(), id)
		if c != nil && c.Status == want {
			return c
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("contrato %s não chegou em %s", id, want)
	return nil
}

func TestEndToEndStopsForHumanApproval(t *testing.T) {
	p, mock, ctx := newPipeline(t)
	c, err := p.Submit(ctx, "Prestação de serviços", contract)
	if err != nil {
		t.Fatal(err)
	}
	got := waitStatus(t, p.Store, c.ID, domain.StatusAwaitingApproval)

	if len(got.Clauses) != 3 {
		t.Fatalf("esperava 3 cláusulas, vieram %d: %+v", len(got.Clauses), got.Clauses)
	}
	risks := []domain.Risk{got.Clauses[0].Risk, got.Clauses[1].Risk, got.Clauses[2].Risk}
	if risks[0] != domain.RiskLow || risks[1] != domain.RiskHigh || risks[2] != domain.RiskMedium {
		t.Fatalf("riscos inesperados: %v", risks)
	}
	// só a cláusula de alto risco paga o modelo de raciocínio
	if mock.Calls["reasoner"] != 1 {
		t.Fatalf("esperava 1 chamada ao raciocínio, vieram %v", mock.Calls)
	}
	if got.FinalOpinion != "" || !strings.Contains(got.DraftOpinion, "NÃO assinar") {
		t.Fatalf("parecer final não pode existir antes da decisão humana: %+v", got)
	}

	// nenhum dado pessoal em lugar nenhum do que foi gravado
	events, _ := p.Store.Events(ctx, c.ID, 0)
	audit, _ := p.Store.Audit(ctx, c.ID)
	dump, _ := json.Marshal([]any{got, events, audit})
	for _, pii := range []string{"11.222.333/0001-81", "juridico@exemplo.com.br"} {
		if strings.Contains(string(dump), pii) {
			t.Fatalf("PII %q persistida", pii)
		}
	}

	final, err := p.Decide(ctx, c.ID, true, "ana.revisora", "ok com renegociação da cláusula 2")
	if err != nil {
		t.Fatal(err)
	}
	if final.Status != domain.StatusApproved || !strings.Contains(final.FinalOpinion, "ana.revisora") {
		t.Fatalf("decisão não registrada: %+v", final)
	}
	// a mesma decisão não vale duas vezes, nem a decisão contrária depois
	if _, err := p.Decide(ctx, c.ID, false, "outra.pessoa", ""); !errors.Is(err, store.ErrStale) {
		t.Fatalf("segunda decisão deveria falhar com ErrStale, veio %v", err)
	}

	audit, _ = p.Store.Audit(ctx, c.ID)
	if governance.Verify(audit) != -1 || audit[len(audit)-1].Actor != "human:ana.revisora" {
		t.Fatalf("trilha inválida ou sem a decisão humana: %+v", audit)
	}
}

func TestDuplicateDeliveryIsIgnored(t *testing.T) {
	p, mock, ctx := newPipeline(t)
	c, _ := p.Submit(ctx, "x", contract)
	waitStatus(t, p.Store, c.ID, domain.StatusAwaitingApproval)
	calls := mock.Calls["specialist"]

	// o JetStream pode reentregar depois de um ack perdido
	for _, s := range []string{domain.SubjectUploaded, domain.SubjectRetrieved} {
		_ = p.publish(ctx, s, c.ID)
	}
	time.Sleep(100 * time.Millisecond)
	if mock.Calls["specialist"] != calls {
		t.Fatalf("reentrega chamou o modelo de novo: %d -> %d", calls, mock.Calls["specialist"])
	}
	if got, _ := p.Store.GetContract(ctx, c.ID); got.Status != domain.StatusAwaitingApproval {
		t.Fatalf("reentrega mudou o estado: %s", got.Status)
	}
}

func TestSplitClausesWithoutHeadings(t *testing.T) {
	got := SplitClauses("Primeiro parágrafo com texto suficiente.\n\nSegundo parágrafo com texto suficiente.\n\ncurto")
	if len(got) != 2 {
		t.Fatalf("esperava 2 parágrafos, veio %v", got)
	}
}
