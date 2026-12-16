import { BoardCatalog, formatDollars, formatMoneyCents, GameMode, isOut, MatchState, Player } from './types';

export interface NowHelp {
  title: string;
  steps: string[];
}

export interface HelpTopic {
  section: string;
  question: string;
  answer: string[];
}

/** O que o jogador pode fazer neste exato momento da partida. */
export function whatNow(
  catalog: BoardCatalog,
  match: MatchState | null,
  acting: Player | null,
  userId: string | undefined
): NowHelp {
  const params = catalog.parameters;
  if (!match) {
    return {
      title: 'Você está no Salão',
      steps: [
        'Para jogar com qualquer pessoa, escolha o modo e entre na fila. A partida começa sozinha quando a sala enche, ou antes, com "Iniciar Agora", a partir de 2 jogadores.',
        'Para jogar com amigos, crie uma sala por convite e envie o código, ou digite o código que você recebeu.',
        'Para jogar sozinho, entre na fila ou crie uma sala e use "+ Jogador Virtual": ele joga sem ninguém controlar.',
        'Para jogar várias pessoas no mesmo aparelho, use "+ Jogador Local" na fila ou "Adicionar operador local" dentro da sala.',
      ],
    };
  }

  const seats = match.players.filter((p) => userId && p.user_id === userId);
  if (match.status === 'FINISHED') {
    return {
      title: 'A partida terminou',
      steps: [match.winner_summary || 'Veja o resultado no painel.', 'Toque em "Ver o patrimônio de cada jogador" para conferir o resultado.', 'Use "Voltar ao Salão" para começar outra.'],
    };
  }
  if (match.status === 'WAITING') {
    if (seats.length === 0) {
      return { title: 'A sala está esperando jogadores', steps: ['Toque em "Entrar nesta mesa" para participar.'] };
    }
    return {
      title: 'A sala está esperando jogadores',
      steps: [
        'Está sozinho? Toque em "+ Jogador Virtual" para jogar contra o computador.',
        'Envie o código de convite ou o link da sala para quem vai jogar.',
        match.players.length < 2
          ? 'É preciso ter pelo menos 2 jogadores para iniciar.'
          : 'Já dá para começar: toque em "Iniciar Partida".',
        'Se mudar de ideia, use "Sair da mesa": sua vaga fica livre para outra pessoa.',
      ],
    };
  }
  if (!acting) {
    return {
      title: 'Você está assistindo',
      steps: [
        seats.length > 0
          ? 'Você saiu da disputa desta partida e não pode voltar a jogar nela.'
          : 'A partida já começou, então não é possível entrar nela.',
        'Para jogar, volte ao Salão e entre em outra mesa.',
      ],
    };
  }

  if (match.turn_phase === 'AUCTION_IN_PROGRESS' && match.active_auction) {
    const auction = match.active_auction;
    const name = catalog.nodes.find((n) => n.index === auction.board_index)?.name_pt || `Casa ${auction.board_index}`;
    const deciding = seats.filter(
      (p) => !isOut(p) && p.id !== auction.highest_bidder_id && !auction.passed_player_ids?.includes(p.id)
    );
    const leading = seats.some((p) => p.id === auction.highest_bidder_id);
    return {
      title: `Leilão aberto: ${name}`,
      steps: [
        auction.highest_bidder_id
          ? `O maior lance é de ${formatDollars(auction.highest_bid_dollars)}.`
          : 'Ninguém deu lance ainda.',
        deciding.length > 0
          ? 'Dê um lance maior ou toque em "Passar". No leilão todos participam, mesmo fora da vez.'
          : leading
          ? 'O maior lance é seu. Aguarde os outros cobrirem ou passarem.'
          : 'Você já passou. Aguarde os outros decidirem, ou dê um lance se mudar de ideia.',
        'Cada lance dá 13 segundos para os outros responderem. Quem não responder passa automaticamente.',
        'O leilão fecha quando todos os outros passam. Sem nenhum lance, a propriedade continua no Banco.',
      ],
    };
  }

  const current = match.players.find((p) => p.turn_order === match.current_player_order);
  if (current && current.id !== acting.id) {
    return {
      title: `É a vez de ${current.user_name}`,
      steps: [
        current.is_bot
          ? 'É um jogador virtual: ele joga sozinho em alguns segundos.'
          : 'Você não precisa fazer nada agora.',
        'Enquanto espera, toque em uma casa do tabuleiro para ver o preço, o dono e o aluguel.',
      ],
    };
  }

  const sector = catalog.labor_sectors.find((s) => acting.position >= s.min_node && acting.position <= s.max_node);
  const work =
    sector && acting.status === 'ACTIVE' && !match.worked_this_turn
      ? `Você está ao lado de ${sector.name_pt}: trabalhe ali para receber ${formatMoneyCents(sector.wages)}. Vale uma vez por turno.`
      : null;
  const compact = (steps: (string | null | false | undefined)[]) => steps.filter((s): s is string => Boolean(s));

  switch (match.turn_phase) {
    case 'AWAITING_ROLL':
      if (acting.status === 'IN_JAIL') {
        const hasCard = acting.inventory?.some((i) => i.item_type === 'GET_OUT_OF_JAIL_CARD');
        return {
          title: 'Sua vez, e você está no Bloqueio',
          steps: compact([
            `Pague a fiança de ${formatDollars(params.jail_bail_fee)} para sair agora.`,
            hasCard && 'Você tem um Habeas Corpus: use-o para sair de graça.',
            'Ou lance os dados: com dois números iguais você sai sem pagar.',
            `No terceiro turno sem conseguir, a fiança de ${formatDollars(params.jail_bail_fee)} é cobrada e você sai.`,
          ]),
        };
      }
      if (acting.status === 'IN_POORHOUSE') {
        return {
          title: 'Sua vez, e você está no Apoio Social',
          steps: [
            'Toque em "Lançar Dados" e depois em "Encerrar Turno".',
            `A cada rodada você recebe ${formatDollars(params.poorhouse_relief_aid)} de auxílio e volta a andar assim que tiver saldo.`,
          ],
        };
      }
      return {
        title: 'Sua vez: lance os dados',
        steps: compact([
          work && `${work} Dá para trabalhar antes de lançar.`,
          'Toque em "Lançar Dados" para andar no tabuleiro.',
        ]),
      };
    case 'AWAITING_DECISION': {
      const node = catalog.nodes.find((n) => n.index === match.pending_asset_index);
      if (node) {
        const canBuy = acting.balance >= node.purchase_price;
        return {
          title: `Decida sobre ${node.name_pt}`,
          steps: compact([
            canBuy
              ? `Compre por ${formatMoneyCents(node.purchase_price)} ou mande para leilão.`
              : `Ela custa ${formatMoneyCents(node.purchase_price)} e você tem ${formatDollars(acting.balance_dollars)}. Mande para leilão se não conseguir o dinheiro.`,
            'No leilão você também pode dar lance, até por menos que o preço.',
            work,
            'Só é possível encerrar o turno depois de decidir.',
          ]),
        };
      }
      break;
    }
    case 'DEBT_RESOLUTION':
      return {
        title: `Você está devendo ${formatDollars(Math.abs(acting.balance_dollars))}`,
        steps: [
          'Venda benfeitorias ou hipoteque propriedades até o saldo ficar positivo: toque na casa no tabuleiro para ver as opções.',
          match.game_mode === 'ANTI_MONOPOLIST'
            ? 'Se preferir, peça Apoio Social: a dívida é perdoada, você vai para a Casa 20 e continua no jogo.'
            : 'Se não houver saída, declare falência: suas propriedades voltam ao Banco e você sai da disputa.',
        ],
      };
  }

  return {
    title: 'Sua vez: cuide dos negócios e encerre',
    steps: compact([
      work,
      acting.position === 8 &&
        !match.speculated_this_turn &&
        `Você está na Bolsa Cripto: pode apostar ${formatDollars(params.speculation_ante)}.`,
      'Para construir, vender ou hipotecar, toque em uma propriedade sua no tabuleiro.',
      match.rolled_doubles_extra
        ? 'Você tirou dados iguais: toque em "Jogar Novamente".'
        : 'Quando terminar, toque em "Encerrar Turno".',
    ]),
  };
}

/** Perguntas comuns. Em uma partida, só entram as respostas do modo dela. */
export function helpTopics(catalog: BoardCatalog, mode: GameMode | null): HelpTopic[] {
  const p = catalog.parameters;
  const $ = formatDollars;
  const topics: (HelpTopic & { mode?: GameMode })[] = [
    {
      section: 'O básico',
      question: 'Como se ganha no modo Open-Source?',
      mode: 'ANTI_MONOPOLIST',
      answer: [
        `A vitória é de todos: a partida termina quando o jogador com menos patrimônio chega a ${$(p.collective_win_net_worth)}. Ninguém é eliminado por dívida.`,
      ],
    },
    {
      section: 'O básico',
      question: 'Como se ganha no modo Big Tech?',
      mode: 'MONOPOLIST',
      answer: ['Vence quem ficar por último na mesa, depois que todos os outros falirem ou desistirem.'],
    },
    {
      section: 'O básico',
      question: 'O que é o patrimônio?',
      answer: [
        'É o seu dinheiro somado ao preço das suas propriedades e setores e ao custo das benfeitorias. Propriedade hipotecada conta pela metade.',
      ],
    },
    {
      section: 'O básico',
      question: 'Como eu ganho dinheiro?',
      answer: [
        `Você começa com ${$(p.initial_player_balance)} e recebe ${$(p.mother_earth_cycle_wage)} cada vez que chega à Casa 40 ou passa por ela.`,
        'Também ganha trabalhando nos setores do centro, cobrando aluguel e, às vezes, com as cartas de Sorte ou Revés.',
      ],
    },
    {
      section: 'O básico',
      question: 'Por que meu turno encerrou sozinho?',
      answer: [
        'Quando não há mais nada a fazer, o turno encerra em alguns segundos. Para vender ou hipotecar algo antes, toque em "Esperar": você ganha até 20 segundos no total.',
      ],
    },
    {
      section: 'O básico',
      question: 'O que acontece quando tiro dados iguais?',
      answer: ['Você joga de novo no mesmo turno. Na terceira vez seguida, vai para o Bloqueio.'],
    },
    {
      section: 'Trabalho e setores',
      question: 'Como funciona o trabalho?',
      answer: [
        'Os quatro setores do centro pagam salário a quem está em uma casa ao lado deles. Vale uma vez por turno, antes ou depois de lançar os dados.',
        ...catalog.labor_sectors.map(
          (s) =>
            `${s.name_pt}: casas ${s.min_node} a ${s.max_node}, salário de ${formatMoneyCents(s.wages)}` +
            (s.land_rent > 0 ? `, com taxa de até ${formatMoneyCents(s.land_rent)}.` : ', sem taxa.')
        ),
        'Quem está no Bloqueio ou no Apoio Social não pode trabalhar.',
      ],
    },
    {
      section: 'Trabalho e setores',
      question: 'Vale a pena comprar um setor?',
      mode: 'ANTI_MONOPOLIST',
      answer: [
        'Neste modo a taxa do setor vai para o Tesouro Público, não para o dono. A compra serve para somar patrimônio.',
      ],
    },
    {
      section: 'Trabalho e setores',
      question: 'Vale a pena comprar um setor?',
      mode: 'MONOPOLIST',
      answer: ['Sim: o dono recebe a taxa toda vez que outro jogador trabalha ali.'],
    },
    {
      section: 'Propriedades',
      question: 'Como compro uma propriedade?',
      answer: [
        'Pare em uma casa sem dono e toque em "Comprar". Se recusar, ela vai a leilão e todos podem dar lance, inclusive você.',
        'No leilão, quem não der lance em 13 segundos passa automaticamente. Cada lance novo reinicia a contagem.',
      ],
    },
    {
      section: 'Propriedades',
      question: 'Para onde vai o aluguel?',
      mode: 'ANTI_MONOPOLIST',
      answer: [
        'O aluguel do terreno vai para o Tesouro Público. O das benfeitorias vai para o dono, por isso construir é o que dá renda.',
      ],
    },
    {
      section: 'Propriedades',
      question: 'Para onde vai o aluguel?',
      mode: 'MONOPOLIST',
      answer: ['Vai todo para o dono. Quem tem todos os lotes de um grupo cobra o dobro pelo terreno.'],
    },
    {
      section: 'Propriedades',
      question: 'Quando posso construir?',
      mode: 'ANTI_MONOPOLIST',
      answer: [
        'Na sua vez, depois de lançar os dados, em qualquer lote seu que não esteja hipotecado. Cada lote aceita até 5 níveis.',
        'Se você tem mais de um lote do grupo, construa por igual: um lote não pode ficar mais de um nível à frente do outro.',
      ],
    },
    {
      section: 'Propriedades',
      question: 'Quando posso construir?',
      mode: 'MONOPOLIST',
      answer: [
        'Na sua vez, depois de lançar os dados, e só quando todos os lotes do grupo forem seus. Cada lote aceita até 5 níveis.',
        'Construa por igual: um lote não pode ficar mais de um nível à frente do outro.',
      ],
    },
    {
      section: 'Propriedades',
      question: 'E as redes 5G/6G e a energia solar?',
      answer: [
        'Não recebem benfeitorias. A tarifa depende de quantas do mesmo tipo o dono tem: $5, $10, $20 ou $40.',
      ],
    },
    {
      section: 'Dinheiro curto',
      question: 'Como funciona a hipoteca?',
      answer: [
        `Você recebe ${p.mortgage_rate_percent}% do preço na hora. Enquanto estiver hipotecada, a propriedade não cobra aluguel.`,
        `Para recuperar, devolva o valor com mais ${p.unmortgage_interest}%. Se houver benfeitorias, venda-as antes, pela metade do custo.`,
      ],
    },
    {
      section: 'Dinheiro curto',
      question: 'O que acontece se eu não conseguir pagar?',
      mode: 'ANTI_MONOPOLIST',
      answer: [
        'Você tem a chance de vender benfeitorias e hipotecar. Se não bastar, vai para o Apoio Social, na Casa 20, e continua no jogo.',
        `Lá você recebe ${$(p.poorhouse_relief_aid)} por rodada até voltar a ter saldo.`,
      ],
    },
    {
      section: 'Dinheiro curto',
      question: 'O que acontece se eu não conseguir pagar?',
      mode: 'MONOPOLIST',
      answer: [
        'Você tem a chance de vender benfeitorias e hipotecar. Se não bastar, vai à falência: suas propriedades voltam ao Banco e você sai da disputa.',
      ],
    },
    {
      section: 'Casas especiais',
      question: 'Como saio do Bloqueio?',
      answer: [
        `Pague ${$(p.jail_bail_fee)}, use um Habeas Corpus ou tire dados iguais. No terceiro turno a fiança é cobrada e você sai.`,
      ],
    },
    {
      section: 'Casas especiais',
      question: 'O que é a Bolsa Cripto?',
      answer: [
        `Na Casa 8 você pode apostar ${$(p.speculation_ante)} uma vez por turno. Com 7 ou 11 você ganha ${$(
          p.speculation_ante * 2
        )}; com 2, 3 ou 12 perde a aposta; nos outros resultados, recebe o dinheiro de volta.`,
      ],
    },
    {
      section: 'Casas especiais',
      question: 'Para que serve o Tesouro Público?',
      mode: 'ANTI_MONOPOLIST',
      answer: [
        `Ele junta o aluguel dos terrenos e, no fim das rodadas, usa o dinheiro em benefício de todos, nesta ordem: com ${$(
          p.nationalize_railroads
        )}, as redes 5G/6G ficam gratuitas; depois, com ${$(p.nationalize_utilities)}, a energia solar; depois, com ${$(
          p.nationalize_sectors
        )}, os setores deixam de cobrar taxa e o salário da volta sobe ${$(p.mother_earth_wage_boost)}.`,
        'Os donos são indenizados. Dali em diante, o excedente é dividido entre os jogadores.',
      ],
    },
    {
      section: 'Tabuleiro 3D',
      question: 'Como movimento a câmera?',
      answer: [
        'Escolha "Girar" ou "Mover" no alto do tabuleiro e arraste. Para aproximar, use a roda do mouse ou dois dedos em pinça.',
        'No computador, o botão direito do mouse faz o contrário do esquerdo, e as setas do teclado movem depois de clicar no tabuleiro. No celular, dois dedos também movem.',
        '"Ver tudo" volta à visão inicial. Com "Câmera segue" ligado, a câmera acompanha o peão a cada jogada.',
      ],
    },
    {
      section: 'Jogador virtual',
      question: 'Como jogo contra o computador?',
      answer: [
        'Antes de a partida começar, toque em "+ Jogador Virtual", na fila ou dentro da sala. Dá para colocar mais de um.',
        'Ele segue as mesmas regras que você. Se só restarem jogadores virtuais na mesa, a partida é encerrada.',
      ],
    },
    {
      section: 'Sair da partida',
      question: 'Posso desistir no meio da partida?',
      answer: [
        'Sim, a qualquer momento, em "Desistir da partida". Suas propriedades voltam ao Banco e ficam livres para compra, e a partida segue sem você.',
        'Você pode continuar assistindo, mas não volta a jogar nessa partida.',
      ],
    },
    {
      section: 'Sair da partida',
      question: 'E se eu só fechar a página?',
      answer: [
        'Você continua na partida e pode voltar pelo mesmo link. Só que, quando chegar a sua vez, os outros ficam esperando. Se não for voltar, desista.',
      ],
    },
    {
      section: 'Sair da partida',
      question: 'O que acontece se sobrar só um jogador?',
      mode: 'ANTI_MONOPOLIST',
      answer: ['A mesa é encerrada sem vencedor, porque neste modo a vitória é coletiva.'],
    },
    {
      section: 'Sair da partida',
      question: 'O que acontece se sobrar só um jogador?',
      mode: 'MONOPOLIST',
      answer: ['Quem sobrou vence.'],
    },
  ];
  return topics
    .filter((t) => !mode || !t.mode || t.mode === mode)
    .map(({ mode: only, ...t }) =>
      !mode && only && !/modo (Open-Source|Big Tech)/.test(t.question)
        ? { ...t, question: `${t.question} (${only === 'ANTI_MONOPOLIST' ? 'Open-Source' : 'Big Tech'})` }
        : t
    );
}
