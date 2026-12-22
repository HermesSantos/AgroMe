export interface Base {
  id: string
  label: string
  company: string
  suggestions: string[]
}

export const bases: Base[] = [
  {
    id: 'agro',
    label: 'Agro',
    company: 'Cooperativa Grão Forte (fictícia)',
    suggestions: [
      'Como agendo a entrega de soja?',
      'Qual a umidade máxima aceita para milho?',
      'Quanto é o desconto por impureza?',
      'Em quantos dias recebo depois de vender?',
      'Minha nota fiscal veio com erro, e agora?',
      'Posso receber na conta do meu filho?',
    ],
  },
  {
    id: 'lojista',
    label: 'Lojista',
    company: 'PagaFácil Maquininhas (fictícia)',
    suggestions: [
      'Quando cai o dinheiro de uma venda no crédito?',
      'Qual a taxa no débito?',
      'Quanto custa antecipar R$ 1.000?',
      'Recebi um chargeback, o que faço?',
      'Minha maquininha não liga, e agora?',
      'Como cancelo uma venda no crédito?',
    ],
  },
  {
    id: 'cobranca',
    label: 'Cobrança',
    company: 'CobraJá Pagamentos (fictícia)',
    suggestions: [
      'Como tiro a segunda via do boleto?',
      'Paguei com Pix e não baixou, o que faço?',
      'O link de pagamento vale por quanto tempo?',
      'O vencimento caiu no domingo, pago com juros?',
      'Quanto tempo demora um estorno?',
      'Posso mudar a data de vencimento?',
    ],
  },
  {
    id: 'financas',
    label: 'Finanças',
    company: 'Asaas (dados públicos da Central de Ajuda)',
    suggestions: [
      'Qual é o prazo de compensação do boleto?',
      'Quantos Pix gratuitos posso receber por mês?',
      'Qual o prazo para contestar um chargeback?',
      'O que preciso para antecipar um boleto?',
      'Preciso de nota fiscal para negativar no Serasa?',
      'Por que meu saldo ficou negativo?',
    ],
  },
]
