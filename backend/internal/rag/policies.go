package rag

import "github.com/Amad3eu/clauseguard-ai/backend/internal/domain"

// Policies são as políticas internas de compliance de exemplo. Ficam no código
// para o modo zero-config; no modo Postgres são gravadas na partida (Seed).
var Policies = []domain.Policy{
	{ID: "POL-001", Title: "Limite de responsabilidade", Body: "Cláusulas de limitação de responsabilidade devem prever teto mínimo equivalente a 12 meses de contrato. Responsabilidade ilimitada da contratada ou renúncia total de indenização exige aprovação do jurídico."},
	{ID: "POL-002", Title: "Multa e penalidades", Body: "Multa contratual acima de 10% do valor total, multa diária sem teto ou penalidade cumulativa é considerada de alto risco e deve ser negociada."},
	{ID: "POL-003", Title: "Proteção de dados pessoais (LGPD)", Body: "Contratos que envolvam tratamento de dados pessoais devem definir controlador e operador, finalidade, prazo de retenção, incidentes de segurança e transferência internacional, conforme a LGPD."},
	{ID: "POL-004", Title: "Rescisão e renovação automática", Body: "Renovação automática sem aviso prévio, rescisão unilateral sem justa causa pela contratante ou aviso prévio inferior a 30 dias são de risco médio."},
	{ID: "POL-005", Title: "Foro e lei aplicável", Body: "O foro deve ser no Brasil, preferencialmente na comarca da sede da empresa. Arbitragem internacional ou lei estrangeira exige revisão do jurídico."},
	{ID: "POL-006", Title: "Propriedade intelectual", Body: "Cessão total de propriedade intelectual, código-fonte ou software preexistente da empresa ao cliente é vedada sem aprovação da diretoria. Licença de uso não exclusiva é o padrão."},
	{ID: "POL-007", Title: "Pagamento e reajuste", Body: "Prazo de pagamento superior a 60 dias, ausência de índice de reajuste anual (IPCA ou IGP-M) ou pagamento condicionado a aceite subjetivo são de risco médio."},
	{ID: "POL-008", Title: "Confidencialidade", Body: "Obrigação de confidencialidade deve ter prazo definido e exceções para informação pública e ordem judicial. Confidencialidade perpétua e unilateral é de risco médio."},
	{ID: "POL-009", Title: "Garantias e seguro em licitação", Body: "Editais que exigem garantia contratual acima de 5% do valor, seguro-garantia com prazo superior à vigência ou atestados de capacidade técnica restritivos devem ser avaliados antes da proposta."},
	{ID: "POL-010", Title: "Nível de serviço (SLA)", Body: "SLA com disponibilidade acima de 99,9%, tempo de resposta inferior a 1 hora ou desconto por indisponibilidade sem teto representam risco operacional alto."},
}
