// Package rag faz a busca híbrida das políticas de compliance:
// vetorial + lexical, fundidas por Reciprocal Rank Fusion (RRF).
package rag

import (
	"hash/fnv"
	"math"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Dim precisa bater com vector(256) do init.sql.
const Dim = 256

// Embedder transforma texto em vetor normalizado (norma 1).
type Embedder interface {
	Embed(text string) []float32
}

// HashEmbedder é um embedding determinístico por feature hashing de palavras e
// bigramas. Não entende sinônimo, mas roda sem rede e sem GPU, e deixa os
// testes reproduzíveis.
// shortcut: sem semântica real; trocar por um modelo de embedding (mesma Dim) para produção.
type HashEmbedder struct{}

func (HashEmbedder) Embed(text string) []float32 {
	v := make([]float32, Dim)
	toks := Tokens(text)
	add := func(s string, w float32) {
		h := fnv.New32a()
		h.Write([]byte(s))
		sum := h.Sum32()
		sign := float32(1)
		if sum&1 == 1 { // o bit de sinal espalha colisões em vez de somá-las
			sign = -1
		}
		v[(sum>>1)%Dim] += sign * w
	}
	for i, t := range toks {
		add(t, 1)
		if i > 0 {
			add(toks[i-1]+"_"+t, 0.5)
		}
	}
	var norm float64
	for _, x := range v {
		norm += float64(x * x)
	}
	if norm > 0 {
		n := float32(math.Sqrt(norm))
		for i := range v {
			v[i] /= n
		}
	}
	return v
}

var stopwords = map[string]bool{}

var domainStopwords = strings.Fields("contrato contratos contratada contratante clausula partes parte presente este esta")

func init() {
	for _, w := range strings.Fields("a o as os de da do das dos e em no na nos nas um uma por para com que se ao aos sua seu suas seus pela pelo ou ser sera serao como mais") {
		stopwords[w] = true
	}
	// vocabulário que aparece em toda cláusula não distingue política nenhuma: só puxa ruído
	for _, w := range domainStopwords {
		stopwords[w] = true
	}
}


// Tokens normaliza (minúsculas, sem acento, sem stopword, radical simples).
func Tokens(text string) []string {
	// o Transformer guarda estado: um por chamada, senão as goroutines do worker colidem
	stripAccents := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	plain, _, _ := transform.String(stripAccents, strings.ToLower(text))
	fields := strings.FieldsFunc(plain, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	out := fields[:0]
	for _, f := range fields {
		if len(f) < 3 || stopwords[f] {
			continue
		}
		out = append(out, stem(f))
	}
	return out
}

// stem corta plural e alguns sufixos comuns, o bastante para "multas" achar "multa".
func stem(w string) string {
	for _, suf := range []string{"mente", "coes", "cao", "oes", "es", "s"} {
		if len(w) > len(suf)+3 && strings.HasSuffix(w, suf) {
			return w[:len(w)-len(suf)]
		}
	}
	return w
}

func cosine(a, b []float32) float64 {
	var dot float64
	for i := range a {
		dot += float64(a[i] * b[i])
	}
	return dot // os dois já têm norma 1
}
