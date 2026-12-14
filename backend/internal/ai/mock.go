package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/domain"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/rag"
)

// MockProvider imita os dois modelos com regras fixas. Serve para rodar sem
// chave de API e para os testes contarem exatamente quem foi chamado.
type MockProvider struct {
	ReasoningModel string
	mu             sync.Mutex
	Calls          map[string]int
}

func NewMockProvider(reasoningModel string) *MockProvider {
	return &MockProvider{ReasoningModel: reasoningModel, Calls: map[string]int{}}
}

var (
	highSignals = []string{"ilimitad", "sem limite", "sem teto", "multa diaria", "cessao total", "cede integralmente", "lei estrangeira", "nova york", "99,99", "renuncia", "codigo fonte"}
	midSignals  = []string{"renovacao automatica", "renovado automaticamente", "renovada automaticamente", "unilateral", "perpetu", "90 dias", "120 dias", "dados pessoais", "garantia", "reajuste", "aceite"}
	// linguagem condicional deixa o especialista inseguro: quem decide é o raciocínio
	hedgeSignals = []string{"salvo", "exceto", "desde que", "ressalvad", "a criterio"}
)

func plain(text string) string { return strings.Join(strings.Fields(strings.ToLower(deaccent(text))), " ") }

func deaccent(s string) string {
	return strings.NewReplacer("á", "a", "à", "a", "ã", "a", "â", "a", "é", "e", "ê", "e", "í", "i", "ó", "o", "õ", "o", "ô", "o", "ú", "u", "ç", "c",
		"Á", "a", "Ã", "a", "É", "e", "Í", "i", "Ó", "o", "Ú", "u", "Ç", "c", "-", " ").Replace(s)
}

func hits(text string, signals []string) []string {
	var out []string
	for _, s := range signals {
		if strings.Contains(text, s) {
			out = append(out, s)
		}
	}
	return out
}

func (m *MockProvider) Complete(_ context.Context, req Request) (Response, error) {
	m.mu.Lock() // o worker classifica contratos em paralelo
	m.Calls[req.Model]++
	m.mu.Unlock()
	text := plain(req.Clause)
	high, mid, hedge := hits(text, highSignals), hits(text, midSignals), hits(text, hedgeSignals)

	v := Verdict{Category: "Geral", Risk: domain.RiskLow, Confidence: 0.93}
	if len(req.Policies) > 0 {
		v.Category = req.Policies[0].Title
	}
	switch {
	case len(high) > 0:
		v.Risk = domain.RiskHigh
		v.Rationale = fmt.Sprintf("Sinais de alto risco: %s.", strings.Join(high, ", "))
	case len(mid) > 0:
		v.Risk = domain.RiskMedium
		v.Rationale = fmt.Sprintf("Pontos de atenção: %s.", strings.Join(mid, ", "))
	default:
		v.Rationale = "Cláusula padrão, sem desvio das políticas."
	}
	if len(hedge) > 0 {
		v.Confidence = 0.55
	}

	if req.Model == m.ReasoningModel {
		v.Confidence = 0.9
		if len(hedge) > 0 && v.Risk == domain.RiskHigh {
			// a ressalva limita o efeito: o raciocínio rebaixa para médio
			v.Risk = domain.RiskMedium
		}
		var cited []string
		for _, p := range req.Policies {
			cited = append(cited, p.PolicyID)
		}
		v.Rationale = fmt.Sprintf("%s Comparada com %s. Ressalvas encontradas: %d. Recomendação: %s.",
			v.Rationale, strings.Join(cited, ", "), len(hedge), recommendation(v.Risk))
	}

	out, _ := json.Marshal(v)
	in := len(rag.Tokens(req.System+" "+req.Prompt)) * 4 / 3 // ~1,33 token por palavra
	outTok := len(strings.Fields(string(out))) * 4 / 3
	if req.Model == m.ReasoningModel {
		outTok += 400 // tokens de raciocínio que o modelo cobra e não mostra
	}
	return Response{Text: string(out), InputTokens: in, OutputTokens: outTok}, nil
}

func recommendation(r domain.Risk) string {
	switch r {
	case domain.RiskHigh:
		return "negociar ou recusar a cláusula"
	case domain.RiskMedium:
		return "aceitar com ressalva registrada"
	}
	return "aceitar"
}
