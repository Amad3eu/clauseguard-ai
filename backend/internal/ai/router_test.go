package ai

import (
	"context"
	"testing"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/domain"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/rag"
)

func newTestRouter() (*Router, *MockProvider) {
	mock := NewMockProvider("reasoner")
	r := NewRouter(RouterConfig{
		SpecialistModel: "specialist", ReasoningModel: "reasoner",
		SpecialistPrice: Price{0.1, 0.4}, ReasoningPrice: Price{3, 15}, MinConfidence: 0.7,
	}, mock, NewMemoryCache(0.97), rag.HashEmbedder{})
	return r, mock
}

func TestLowRiskStaysOnSpecialist(t *testing.T) {
	r, mock := newTestRouter()
	c := &domain.Clause{Text: "O pagamento será feito em 30 dias após a emissão da nota fiscal."}
	if err := r.Classify(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	if c.Routed != "specialist" || mock.Calls["reasoner"] != 0 {
		t.Fatalf("cláusula comum foi para o raciocínio: %+v %v", c, mock.Calls)
	}
	if c.CostUSD >= c.BaselineUSD {
		t.Fatalf("especialista deveria custar menos que a linha de base: %v >= %v", c.CostUSD, c.BaselineUSD)
	}
}

func TestHighRiskEscalates(t *testing.T) {
	r, mock := newTestRouter()
	c := &domain.Clause{Text: "A CONTRATADA responde de forma ilimitada por qualquer dano."}
	if err := r.Classify(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	if c.Routed != "reasoning" || mock.Calls["reasoner"] != 1 || mock.Calls["specialist"] != 1 {
		t.Fatalf("alto risco não escalou: %+v %v", c, mock.Calls)
	}
	if c.Risk != domain.RiskHigh {
		t.Fatalf("risco esperado high, veio %s", c.Risk)
	}
}

func TestLowConfidenceEscalates(t *testing.T) {
	r, _ := newTestRouter()
	c := &domain.Clause{Text: "A multa diária sem limite se aplica, salvo caso fortuito ou força maior."}
	if err := r.Classify(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	if c.Routed != "reasoning" || c.Risk != domain.RiskMedium {
		t.Fatalf("ressalva deveria escalar e rebaixar para médio: %+v", c)
	}
}

func TestSemanticCacheSkipsModels(t *testing.T) {
	r, mock := newTestRouter()
	ctx := context.Background()
	first := &domain.Clause{Text: "A CONTRATADA responde de forma ilimitada por qualquer dano."}
	second := &domain.Clause{Text: "A CONTRATADA responde de forma ilimitada por qualquer dano!"}
	_ = r.Classify(ctx, first)
	before := mock.Calls["specialist"] + mock.Calls["reasoner"]
	_ = r.Classify(ctx, second)
	if mock.Calls["specialist"]+mock.Calls["reasoner"] != before || second.Routed != "cache" || second.CostUSD != 0 {
		t.Fatalf("cláusula quase igual deveria vir do cache sem custo: %+v %v", second, mock.Calls)
	}
}

func TestUnknownRiskFailsSafe(t *testing.T) {
	v, err := parseVerdict(`{"category":"x","risk":"baixo","confidence":0.9}`)
	if err != nil || v.Risk != domain.RiskHigh {
		t.Fatalf("risco fora do enum deveria virar high: %+v %v", v, err)
	}
}
