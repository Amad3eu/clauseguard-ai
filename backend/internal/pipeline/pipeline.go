// Package pipeline liga as etapas da esteira. Cada etapa consome um subject,
// avança o contrato no store (compare-and-swap) e publica o subject seguinte.
package pipeline

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/ai"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/broker"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/domain"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/governance"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/rag"
	"github.com/Amad3eu/clauseguard-ai/backend/internal/store"
)

type Pipeline struct {
	Store     store.Store
	Broker    broker.Broker
	Retriever rag.Retriever
	Router    *ai.Router
}

// Submit roda na API. O texto é sanitizado AQUI, antes de tocar banco ou fila:
// o original com CPF, CNPJ e e-mail nunca é persistido nem publicado.
func (p *Pipeline) Submit(ctx context.Context, title, text string) (*domain.Contract, error) {
	clean, hits := governance.Sanitize(text)
	c := &domain.Contract{ID: newID(), Title: title, Status: domain.StatusReceived, SanitizedText: clean, PIIFindings: hits}
	if err := p.Store.CreateContract(ctx, c); err != nil {
		return nil, err
	}
	payload, _ := json.Marshal(map[string]any{"title": title, "pii": hits, "chars": len(text)})
	if _, err := p.Store.AppendAudit(ctx, c.ID, "api", "contract.uploaded", string(payload)); err != nil {
		return nil, err
	}
	p.emit(ctx, c.ID, "upload", fmt.Sprintf("Documento recebido; %d tipo(s) de dado pessoal mascarado(s) na entrada", len(hits)), domain.StatusReceived)
	return c, p.publish(ctx, domain.SubjectUploaded, c.ID)
}

// Start registra os consumidores. Os durables viram consumers do JetStream.
func (p *Pipeline) Start(ctx context.Context) error {
	stages := []struct {
		subject, durable string
		h                func(context.Context, string) error
	}{
		{domain.SubjectUploaded, "ingest", p.ingest},
		{domain.SubjectSanitized, "retrieve", p.retrieve},
		{domain.SubjectRetrieved, "classify", p.classify},
		{domain.SubjectClassified, "audit", p.audit},
	}
	for _, s := range stages {
		h := s.h
		err := p.Broker.Consume(ctx, s.subject, s.durable, func(ctx context.Context, data []byte) error {
			var m domain.Message
			if err := json.Unmarshal(data, &m); err != nil {
				slog.Error("mensagem ilegível descartada", "err", err)
				return nil // reentregar lixo não conserta lixo
			}
			err := h(ctx, m.ContractID)
			if errors.Is(err, store.ErrStale) {
				// entrega duplicada: outra réplica já fez esta etapa
				return nil
			}
			return err
		})
		if err != nil {
			return fmt.Errorf("consumer %s: %w", s.durable, err)
		}
	}
	return nil
}

// heading reconhece o começo de cláusula: "CLÁUSULA 3", "Cláusula Terceira", "3.", "Art. 5".
var heading = regexp.MustCompile(`(?im)^\s*(cl[áa]usula\s+\S+|art(igo|\.)\s*\d+|\d{1,2}[.)]\s)`)

// SplitClauses separa por cabeçalho; sem cabeçalho, por parágrafo.
// O preâmbulo antes da primeira cláusula (qualificação das partes) fica de fora.
func SplitClauses(text string) []string {
	var parts []string
	locs := heading.FindAllStringIndex(text, -1)
	if len(locs) == 0 {
		parts = regexp.MustCompile(`\n\s*\n`).Split(text, -1)
	} else {
		for i, loc := range locs {
			end := len(text)
			if i+1 < len(locs) {
				end = locs[i+1][0]
			}
			parts = append(parts, text[loc[0]:end])
		}
	}
	var out []string
	for _, p := range parts {
		p = strings.Join(strings.Fields(p), " ")
		if len(p) >= 25 { // título solto não é cláusula
			out = append(out, p)
		}
	}
	return out
}

func (p *Pipeline) ingest(ctx context.Context, id string) error {
	var n int
	_, err := p.Store.Advance(ctx, id, domain.StatusReceived, domain.StatusSanitized, func(c *domain.Contract) {
		c.Clauses = nil
		for i, t := range SplitClauses(c.SanitizedText) {
			c.Clauses = append(c.Clauses, domain.Clause{Index: i, Text: t})
		}
		n = len(c.Clauses)
	})
	if err != nil {
		return err
	}
	p.audited(ctx, id, "worker.ingest", "contract.sanitized", map[string]int{"clauses": n})
	p.emit(ctx, id, "ingest", fmt.Sprintf("%d cláusula(s) extraída(s)", n), domain.StatusSanitized)
	return p.publish(ctx, domain.SubjectSanitized, id)
}

func (p *Pipeline) retrieve(ctx context.Context, id string) error {
	c, err := p.Store.GetContract(ctx, id)
	if err != nil {
		return err
	}
	if c.Status != domain.StatusSanitized {
		return store.ErrStale
	}
	matches := make([][]domain.PolicyMatch, len(c.Clauses))
	for i, cl := range c.Clauses {
		if matches[i], err = p.Retriever.Search(ctx, cl.Text, 3); err != nil {
			return fmt.Errorf("busca híbrida: %w", err)
		}
	}
	_, err = p.Store.Advance(ctx, id, domain.StatusSanitized, domain.StatusRetrieved, func(c *domain.Contract) {
		for i := range c.Clauses {
			c.Clauses[i].Policies = matches[i]
		}
	})
	if err != nil {
		return err
	}
	p.audited(ctx, id, "worker.rag", "contract.retrieved", map[string]int{"clauses": len(matches)})
	p.emit(ctx, id, "rag", "Políticas de compliance recuperadas (vetorial + lexical, RRF)", domain.StatusRetrieved)
	return p.publish(ctx, domain.SubjectRetrieved, id)
}

func (p *Pipeline) classify(ctx context.Context, id string) error {
	c, err := p.Store.GetContract(ctx, id)
	if err != nil {
		return err
	}
	if c.Status != domain.StatusRetrieved {
		return store.ErrStale
	}
	// até 4 cláusulas ao mesmo tempo: o gargalo é a latência do modelo, não a CPU
	sem := make(chan struct{}, 4)
	errs := make([]error, len(c.Clauses))
	var wg sync.WaitGroup
	for i := range c.Clauses {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer func() { <-sem; wg.Done() }()
			errs[i] = p.Router.Classify(ctx, &c.Clauses[i])
		}(i)
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		// shortcut: erro do modelo reentrega até MaxDeliver e o contrato fica parado; uma fila de dead-letter marcaria "failed".
		return err
	}
	_, err = p.Store.Advance(ctx, id, domain.StatusRetrieved, domain.StatusClassified, func(stored *domain.Contract) {
		stored.Clauses = c.Clauses
	})
	if err != nil {
		return err
	}
	routed := map[string]int{}
	for _, cl := range c.Clauses {
		routed[cl.Routed]++
	}
	p.audited(ctx, id, "worker.router", "contract.classified", routed)
	p.emit(ctx, id, "router", fmt.Sprintf("Classificadas: %d no especialista, %d no raciocínio, %d do cache",
		routed["specialist"], routed["reasoning"], routed["cache"]), domain.StatusClassified)
	return p.publish(ctx, domain.SubjectClassified, id)
}

func (p *Pipeline) audit(ctx context.Context, id string) error {
	_, err := p.Store.Advance(ctx, id, domain.StatusClassified, domain.StatusAwaitingApproval, func(c *domain.Contract) {
		c.DraftOpinion = DraftOpinion(c)
	})
	if err != nil {
		return err
	}
	p.audited(ctx, id, "worker.audit", "contract.awaiting_approval", nil)
	p.emit(ctx, id, "hitl", "Parecer preliminar pronto; aguardando aprovação humana", domain.StatusAwaitingApproval)
	return nil
}

// DraftOpinion resume o contrato. Não decide nada: quem decide é a pessoa.
func DraftOpinion(c *domain.Contract) string {
	count := map[domain.Risk]int{}
	var high []string
	for _, cl := range c.Clauses {
		count[cl.Risk]++
		if cl.Risk == domain.RiskHigh {
			high = append(high, fmt.Sprintf("cláusula %d (%s)", cl.Index+1, cl.Category))
		}
	}
	verdict := "sem impeditivos; pode seguir com as ressalvas de praxe"
	switch {
	case count[domain.RiskHigh] > 0:
		verdict = "NÃO assinar sem renegociar: " + strings.Join(high, "; ")
	case count[domain.RiskMedium] > 0:
		verdict = "assinar com ressalvas registradas nas cláusulas de risco médio"
	}
	return fmt.Sprintf("%d cláusula(s) analisada(s): %d de alto risco, %d de médio, %d de baixo. Recomendação: %s.",
		len(c.Clauses), count[domain.RiskHigh], count[domain.RiskMedium], count[domain.RiskLow], verdict)
}

// Decide é o passo humano (HITL). Só existe parecer final depois dele.
func (p *Pipeline) Decide(ctx context.Context, id string, approve bool, reviewer, note string) (*domain.Contract, error) {
	to, action := domain.StatusRejected, "contract.rejected"
	if approve {
		to, action = domain.StatusApproved, "contract.approved"
	}
	c, err := p.Store.Advance(ctx, id, domain.StatusAwaitingApproval, to, func(c *domain.Contract) {
		at := time.Now().UTC()
		c.Reviewer, c.ReviewNote, c.DecidedAt = reviewer, note, &at
		c.FinalOpinion = fmt.Sprintf("%s\n\nDecisão de %s: %s.", c.DraftOpinion, reviewer, map[bool]string{true: "aprovado", false: "rejeitado"}[approve])
		if note != "" {
			c.FinalOpinion += " Observação: " + note
		}
	})
	if err != nil {
		return nil, err
	}
	p.audited(ctx, id, "human:"+reviewer, action, map[string]string{"note": note})
	p.emit(ctx, id, "decision", fmt.Sprintf("Parecer final emitido por %s (%s)", reviewer, to), to)
	return c, nil
}

func (p *Pipeline) publish(ctx context.Context, subject, id string) error {
	data, _ := json.Marshal(domain.Message{ContractID: id})
	return p.Broker.Publish(ctx, subject, data)
}

// emit grava o evento (para quem abrir a tela depois) e avisa quem está olhando agora.
func (p *Pipeline) emit(ctx context.Context, id, stage, msg string, st domain.Status) {
	e, err := p.Store.AppendEvent(ctx, domain.Event{ContractID: id, Stage: stage, Message: msg, Status: st})
	if err != nil {
		slog.Error("evento não gravado", "contract", id, "err", err)
		return
	}
	data, _ := json.Marshal(e)
	_ = p.Broker.Notify(domain.SubjectProgress+"."+id, data)
}

func (p *Pipeline) audited(ctx context.Context, id, actor, action string, payload any) {
	b, _ := json.Marshal(payload)
	if _, err := p.Store.AppendAudit(ctx, id, actor, action, string(b)); err != nil {
		// a etapa já avançou; perder o elo é grave, então fica no log de erro
		slog.Error("elo de auditoria não gravado", "contract", id, "action", action, "err", err)
	}
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
