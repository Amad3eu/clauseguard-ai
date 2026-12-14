package rag

import (
	"context"
	"math"
	"sort"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/domain"
)

// RRFK é a constante do paper original de RRF (Cormack et al., 2009).
const RRFK = 60

// Retriever devolve as políticas mais relevantes para um trecho.
type Retriever interface {
	Search(ctx context.Context, query string, k int) ([]domain.PolicyMatch, error)
}

// FuseRRF junta rankings independentes: score = Σ 1/(k + posição).
// Só a posição importa, então o cosseno e o BM25 não precisam estar na mesma escala.
func FuseRRF(rankings ...[]string) map[string]float64 {
	scores := map[string]float64{}
	for _, ranking := range rankings {
		for pos, id := range ranking {
			scores[id] += 1.0 / float64(RRFK+pos+1)
		}
	}
	return scores
}

// MemoryIndex é o modo zero-config: cosseno + BM25 em memória.
type MemoryIndex struct {
	emb      Embedder
	policies []domain.Policy
	vecs     [][]float32
	docToks  [][]string
	df       map[string]int
	avgLen   float64
}

func NewMemoryIndex(emb Embedder, policies []domain.Policy) *MemoryIndex {
	idx := &MemoryIndex{emb: emb, policies: policies, df: map[string]int{}}
	total := 0
	for _, p := range policies {
		text := p.Title + " " + p.Body
		idx.vecs = append(idx.vecs, emb.Embed(text))
		toks := Tokens(text)
		idx.docToks = append(idx.docToks, toks)
		total += len(toks)
		seen := map[string]bool{}
		for _, t := range toks {
			if !seen[t] {
				idx.df[t]++
				seen[t] = true
			}
		}
	}
	if len(policies) > 0 {
		idx.avgLen = float64(total) / float64(len(policies))
	}
	return idx
}

// candidates limita cada ranking antes da fusão, como o LIMIT do SQL.
const candidates = 20

func (m *MemoryIndex) Search(_ context.Context, query string, k int) ([]domain.PolicyMatch, error) {
	qv := m.emb.Embed(query)
	qt := Tokens(query)

	type scored struct {
		i int
		s float64
	}
	rank := func(score func(i int) float64) []string {
		var all []scored
		for i := range m.policies {
			if s := score(i); s > 0 {
				all = append(all, scored{i, s})
			}
		}
		sort.SliceStable(all, func(a, b int) bool { return all[a].s > all[b].s })
		var ids []string
		for j, sc := range all {
			if j == candidates {
				break
			}
			ids = append(ids, m.policies[sc.i].ID)
		}
		return ids
	}

	vector := rank(func(i int) float64 { return cosine(qv, m.vecs[i]) })
	lexical := rank(func(i int) float64 { return m.bm25(qt, i) })
	return topK(FuseRRF(vector, lexical), m.policies, k), nil
}

// bm25 com k1=1.2 e b=0.75, os valores de praxe.
func (m *MemoryIndex) bm25(query []string, i int) float64 {
	const k1, b = 1.2, 0.75
	tf := map[string]int{}
	for _, t := range m.docToks[i] {
		tf[t]++
	}
	n := float64(len(m.policies))
	dl := float64(len(m.docToks[i]))
	var score float64
	for _, q := range query {
		f := float64(tf[q])
		if f == 0 {
			continue
		}
		idf := math.Log(1 + (n-float64(m.df[q])+0.5)/(float64(m.df[q])+0.5))
		score += idf * f * (k1 + 1) / (f + k1*(1-b+b*dl/m.avgLen))
	}
	return score
}

func topK(scores map[string]float64, policies []domain.Policy, k int) []domain.PolicyMatch {
	var out []domain.PolicyMatch
	for _, p := range policies {
		if s, ok := scores[p.ID]; ok {
			out = append(out, domain.PolicyMatch{PolicyID: p.ID, Title: p.Title, Score: s})
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Score > out[b].Score })
	if len(out) > k {
		out = out[:k]
	}
	return out
}
