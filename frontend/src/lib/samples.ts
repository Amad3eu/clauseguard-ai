// Documentos de exemplo. Todos os dados são fictícios (CNPJ e CPF de teste com
// dígito verificador válido, para o sanitizador ter o que mascarar).
export const samples = [
  {
    title: "Contrato SaaS com cláusulas agressivas",
    hint: "PII + responsabilidade ilimitada + foro estrangeiro",
    text: `CONTRATO DE LICENCIAMENTO DE SOFTWARE COMO SERVIÇO

CONTRATANTE: Mercado Exemplo S.A., CNPJ 11.222.333/0001-81, representada por João da Silva, CPF 529.982.247-25, e-mail juridico@mercadoexemplo.com.br.
CONTRATADA: Nuvem Fictícia Tecnologia Ltda.

CLÁUSULA 1 - DO OBJETO. A CONTRATADA licencia à CONTRATANTE o uso da plataforma de gestão de estoque, em regime de assinatura mensal.

CLÁUSULA 2 - DO PAGAMENTO. O pagamento será feito em 30 dias após a emissão da nota fiscal, com reajuste anual pelo IPCA.

CLÁUSULA 3 - DA RESPONSABILIDADE. A CONTRATADA responde de forma ilimitada por qualquer dano direto ou indireto, inclusive lucros cessantes, causado à CONTRATANTE.

CLÁUSULA 4 - DA MULTA. Em caso de indisponibilidade, a CONTRATADA pagará multa diária de 2% do valor anual, sem limite.

CLÁUSULA 5 - DOS DADOS PESSOAIS. A CONTRATADA tratará dados pessoais de clientes da CONTRATANTE e poderá transferi-los a servidores fora do Brasil.

CLÁUSULA 6 - DA RENOVAÇÃO. Este contrato será renovado automaticamente por períodos de 12 meses.

CLÁUSULA 7 - DO FORO. Fica eleito o foro de Nova York, aplicando-se a lei estrangeira do Estado de Nova York.`,
  },
  {
    title: "Edital de pregão eletrônico",
    hint: "Garantia, SLA e prazo de pagamento",
    text: `EDITAL DE PREGÃO ELETRÔNICO Nº 045/2026 - Prefeitura Municipal Exemplo

1. DO OBJETO. Contratação de empresa para suporte técnico e hospedagem do portal de serviços ao cidadão.

2. DA GARANTIA. A contratada prestará garantia contratual de 10% do valor global, em seguro-garantia com vigência de 36 meses.

3. DO NÍVEL DE SERVIÇO. A disponibilidade mínima exigida é de 99,99% ao mês, com desconto por indisponibilidade aplicado sobre a fatura sem teto.

4. DO PAGAMENTO. O pagamento ocorrerá em até 90 dias após o aceite definitivo, a critério da fiscalização.

5. DA HABILITAÇÃO. A licitante apresentará atestado de capacidade técnica de serviço compatível com o objeto.

6. DAS PENALIDADES. O atraso injustificado sujeita a contratada a multa de 0,5% ao dia, limitada a 10% do valor do contrato.`,
  },
  {
    title: "Acordo de confidencialidade (NDA)",
    hint: "Majoritariamente de baixo risco, com uma ressalva",
    text: `ACORDO DE CONFIDENCIALIDADE

As partes, Alfa Consultoria Ltda (contato: parcerias@alfa-exemplo.com.br) e Beta Indústria Ltda, firmam o presente acordo.

CLÁUSULA 1 - As informações trocadas para avaliação do projeto serão mantidas em sigilo por 3 anos após o término das conversas.

CLÁUSULA 2 - Não são confidenciais as informações já públicas ou obtidas legitimamente de terceiros, nem as exigidas por ordem judicial.

CLÁUSULA 3 - A obrigação de confidencialidade é perpétua para a Beta, salvo autorização escrita da Alfa.

CLÁUSULA 4 - Cada parte arcará com os próprios custos decorrentes deste acordo.`,
  },
];
