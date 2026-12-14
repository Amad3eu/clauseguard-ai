package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/domain"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/rag"
)

// Price em dólares por milhão de tokens.
type Price struct{ InputPerM, OutputPerM float64 }

func (p Price) cost(in, out int) float64 {
	return (float64(in)*p.InputPerM + float64(out)*p.OutputPerM) / 1e6
}

type RouterConfig struct {
	SpecialistModel string
	ReasoningModel  string
	SpecialistPrice Price
	ReasoningPrice  Price
	// MinConfidence: abaixo disso o especialista não decide sozinho.
	MinConfidence float64
}

type Router struct {
	cfg      RouterConfig
	provider Provider
	cache    SemanticCache
	emb      rag.Embedder
}

func NewRouter(cfg RouterConfig, p Provider, c SemanticCache, emb rag.Embedder) *Router {
	return &Router{cfg: cfg, provider: p, cache: c, emb: emb}
}

const specialistSystem = `Você é um classificador de cláusulas contratuais treinado para extração estruturada.
Responda só JSON: {"category": string, "risk": "low"|"medium"|"high", "confidence": 0..1, "rationale": string}.`

const reasoningSystem = `Você é um advogado sênior de compliance. Compare a cláusula com as políticas internas,
pese ressalvas e exceções, e responda só JSON: {"category": string, "risk": "low"|"medium"|"high", "confidence": 0..1, "rationale": string}.
Cite as políticas pelo id na justificativa.`

// Classify preenche categoria, risco e o custo da cláusula.
// Regra: cache → especialista → raciocínio só se risco alto ou confiança baixa.
func (r *Router) Classify(ctx context.Context, clause *domain.Clause) error {
	start := time.Now()
	defer func() { clause.LatencyMs = time.Since(start).Milliseconds() }()

	vec := r.emb.Embed(clause.Text)
	if v, ok := r.cache.Get(ctx, vec); ok {
		apply(clause, v, "cache", "cache")
		// custo zero, mas a linha de base conta: é a chamada que o cache evitou
		// shortcut: tokens estimados por palavra (~1,33), sem o tokenizer do modelo.
		clause.BaselineUSD = r.cfg.ReasoningPrice.cost(len(strings.Fields(buildPrompt(clause)))*4/3, 450)
		return nil
	}

	prompt := buildPrompt(clause)
	req := Request{Model: r.cfg.SpecialistModel, System: specialistSystem, Prompt: prompt, Clause: clause.Text, Policies: clause.Policies}
	res, err := r.provider.Complete(ctx, req)
	if err != nil {
		return fmt.Errorf("especialista: %w", err)
	}
	v, err := parseVerdict(res.Text)
	if err != nil {
		return fmt.Errorf("especialista devolveu JSON inválido: %w", err)
	}
	inTok, outTok := res.InputTokens, res.OutputTokens
	cost := r.cfg.SpecialistPrice.cost(res.InputTokens, res.OutputTokens)
	// a linha de base é a mesma cláusula toda no modelo de raciocínio
	clause.BaselineUSD = r.cfg.ReasoningPrice.cost(res.InputTokens, res.OutputTokens+400)
	routed, model := "specialist", r.cfg.SpecialistModel

	if v.Risk == domain.RiskHigh || v.Confidence < r.cfg.MinConfidence {
		req.Model, req.System = r.cfg.ReasoningModel, reasoningSystem
		res, err = r.provider.Complete(ctx, req)
		if err != nil {
			return fmt.Errorf("raciocínio: %w", err)
		}
		if v, err = parseVerdict(res.Text); err != nil {
			return fmt.Errorf("raciocínio devolveu JSON inválido: %w", err)
		}
		inTok += res.InputTokens
		outTok += res.OutputTokens
		cost += r.cfg.ReasoningPrice.cost(res.InputTokens, res.OutputTokens)
		clause.BaselineUSD = r.cfg.ReasoningPrice.cost(res.InputTokens, res.OutputTokens)
		routed, model = "reasoning", r.cfg.ReasoningModel
	}

	apply(clause, v, routed, model)
	clause.InputTokens, clause.OutputTokens, clause.CostUSD = inTok, outTok, cost
	r.cache.Put(ctx, vec, v)
	return nil
}

func apply(c *domain.Clause, v Verdict, routed, model string) {
	c.Category, c.Risk, c.Confidence, c.Rationale, c.Routed, c.Model = v.Category, v.Risk, v.Confidence, v.Rationale, routed, model
}

func buildPrompt(c *domain.Clause) string {
	var b strings.Builder
	b.WriteString("Políticas relevantes:\n")
	for _, p := range c.Policies {
		fmt.Fprintf(&b, "- %s %s\n", p.PolicyID, p.Title)
	}
	b.WriteString("\nCláusula:\n")
	b.WriteString(c.Text)
	return b.String()
}

func parseVerdict(text string) (Verdict, error) {
	var v Verdict
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		return v, err
	}
	switch v.Risk {
	case domain.RiskLow, domain.RiskMedium, domain.RiskHigh:
	default:
		// risco fora do enum nunca vira "low" por omissão: o modelo erra para o lado seguro
		v.Risk = domain.RiskHigh
	}
	return v, nil
}
