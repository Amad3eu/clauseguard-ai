package governance

import (
	"strings"
	"testing"
	"time"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/domain"
)

func TestSanitizeMasksPII(t *testing.T) {
	// CPF e CNPJ fictícios com dígito verificador válido.
	in := "Contratante: CNPJ 11.222.333/0001-81, representante CPF 529.982.247-25, " +
		"e-mail juridico@exemplo.com.br. Repetindo o CPF 52998224725 e o CNPJ 11222333000181."
	out, hits := Sanitize(in)

	for _, leaked := range []string{"529.982.247-25", "52998224725", "11.222.333/0001-81", "11222333000181", "juridico@exemplo.com.br"} {
		if strings.Contains(out, leaked) {
			t.Fatalf("PII vazou: %q em %q", leaked, out)
		}
	}
	// o mesmo documento escrito de dois jeitos vira o mesmo marcador
	if strings.Count(out, "[CPF_1]") != 2 || strings.Count(out, "[CNPJ_1]") != 2 {
		t.Fatalf("marcadores inconsistentes: %q", out)
	}
	if len(hits) != 3 {
		t.Fatalf("esperava 3 tipos de PII, veio %v", hits)
	}
}

func TestSanitizeKeepsNonDocumentNumbers(t *testing.T) {
	// 11 dígitos soltos sem dígito verificador válido (número de processo) ficam.
	in := "Processo 12345678901, valor de R$ 1.500,00, prazo de 30 dias."
	out, hits := Sanitize(in)
	if out != in || len(hits) != 0 {
		t.Fatalf("mascarou o que não é documento: %q %v", out, hits)
	}
}

func TestSanitizeMasksFormattedEvenWithWrongDigit(t *testing.T) {
	out, _ := Sanitize("CPF 123.456.789-00")
	if strings.Contains(out, "123.456.789-00") {
		t.Fatalf("CPF formatado com dígito errado deveria ser mascarado: %q", out)
	}
}

func chain(n int) []domain.AuditEntry {
	prev := GenesisHash
	var out []domain.AuditEntry
	for i := 0; i < n; i++ {
		e := domain.AuditEntry{Seq: int64(i + 1), ContractID: "c1", Actor: "worker", Action: "step", Payload: "{}", PrevHash: prev, At: time.Unix(int64(i), 0)}
		e.Hash = Seal(e)
		prev = e.Hash
		out = append(out, e)
	}
	return out
}

func TestVerifyDetectsTampering(t *testing.T) {
	entries := chain(4)
	if i := Verify(entries); i != -1 {
		t.Fatalf("trilha íntegra acusada no elo %d", i)
	}
	entries[1].Payload = `{"risk":"low"}` // alguém "suaviza" um parecer antigo
	if i := Verify(entries); i != 1 {
		t.Fatalf("adulteração não detectada no elo 1, veio %d", i)
	}
}

func TestVerifyDetectsRemovedEntry(t *testing.T) {
	entries := chain(4)
	entries = append(entries[:2], entries[3:]...)
	if i := Verify(entries); i != 2 {
		t.Fatalf("remoção não detectada, veio %d", i)
	}
}
