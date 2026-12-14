// Package governance cuida do que não pode vazar nem ser reescrito:
// mascarar PII antes de qualquer modelo ver o texto e a trilha de auditoria.
package governance

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/domain"
)

var (
	emailRe = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	// CNPJ antes do CPF: um CNPJ só de dígitos contém sequências de 11 dígitos.
	cnpjRe = regexp.MustCompile(`\b\d{2}\.?\d{3}\.?\d{3}/?\d{4}-?\d{2}\b`)
	cpfRe  = regexp.MustCompile(`\b\d{3}\.?\d{3}\.?\d{3}-?\d{2}\b`)
)

// Sanitize troca e-mail, CNPJ e CPF por marcadores estáveis ([CPF_1]...).
// O mesmo valor recebe sempre o mesmo marcador, para o modelo ainda perceber
// que duas cláusulas falam da mesma parte.
func Sanitize(text string) (string, []domain.PIIHit) {
	counts := map[string]int{}
	out := replace(text, emailRe, "EMAIL", nil, counts)
	out = replace(out, cnpjRe, "CNPJ", validCNPJ, counts)
	out = replace(out, cpfRe, "CPF", validCPF, counts)

	var hits []domain.PIIHit
	for _, kind := range []string{"EMAIL", "CNPJ", "CPF"} {
		if counts[kind] > 0 {
			hits = append(hits, domain.PIIHit{Kind: kind, Count: counts[kind]})
		}
	}
	return out, hits
}

func replace(text string, re *regexp.Regexp, kind string, valid func(string) bool, counts map[string]int) string {
	tokens := map[string]string{}
	return re.ReplaceAllStringFunc(text, func(m string) string {
		digits := onlyDigits(m)
		// Formatado (com ponto ou barra) é mascarado mesmo com dígito errado: quem
		// digita com máscara quis escrever um documento. Só dígitos soltos precisam
		// bater o dígito verificador, senão número de processo e telefone virariam CPF.
		formatted := digits != m
		if valid != nil && !formatted && !valid(digits) {
			return m
		}
		key := digits
		if valid == nil {
			key = strings.ToLower(m)
		}
		if tok, ok := tokens[key]; ok {
			return tok
		}
		counts[kind]++
		tok := fmt.Sprintf("[%s_%d]", kind, counts[kind])
		tokens[key] = tok
		return tok
	})
}

func onlyDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func allSame(d string) bool { return strings.Count(d, d[:1]) == len(d) }

func validCPF(d string) bool {
	if len(d) != 11 || allSame(d) {
		return false
	}
	check := func(n int) int {
		sum := 0
		for i := 0; i < n; i++ {
			sum += int(d[i]-'0') * (n + 1 - i)
		}
		r := sum * 10 % 11
		if r == 10 {
			r = 0
		}
		return r
	}
	return check(9) == int(d[9]-'0') && check(10) == int(d[10]-'0')
}

func validCNPJ(d string) bool {
	if len(d) != 14 || allSame(d) {
		return false
	}
	check := func(weights []int) int {
		sum := 0
		for i, w := range weights {
			sum += int(d[i]-'0') * w
		}
		r := sum % 11
		if r < 2 {
			return 0
		}
		return 11 - r
	}
	w1 := []int{5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2}
	w2 := []int{6, 5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2}
	return check(w1) == int(d[12]-'0') && check(w2) == int(d[13]-'0')
}
