import { BoardCatalog, BoardNodeSpec, formatDollars, formatMoneyCents, MatchState, Player } from './types';

/** Tarifa (em dólares) conforme a quantidade de concessões do mesmo tipo que o dono tem. */
const CONCESSION_TARIFF = [5, 10, 20, 40];

export interface PropertyAdvice {
  rents: { label: string; value: string }[];
  rentNote: string;
  pros: string[];
  cons: string[];
}

/** O que muda para o jogador se ele comprar a propriedade agora. Segue as regras do motor para cada modo. */
export function propertyAdvice(catalog: BoardCatalog, match: MatchState, node: BoardNodeSpec, me: Player): PropertyAdvice {
  const georgist = match.game_mode === 'ANTI_MONOPOLIST';
  const same = catalog.nodes.filter((n) =>
    node.type === 'LAND_LOT' ? n.group === node.group && n.type === 'LAND_LOT' : n.type === node.type
  );
  const ownerOf = (n: BoardNodeSpec) => match.assets.find((a) => a.board_index === n.index)?.owner_player_id ?? null;
  const mine = same.filter((n) => ownerOf(n) === me.id).length;
  const rivals = same.filter((n) => ownerOf(n) && ownerOf(n) !== me.id).length;

  const pros: string[] = [];
  const cons: string[] = [];
  const rents: PropertyAdvice['rents'] = [];
  let rentNote = '';

  if (node.type === 'LAND_LOT') {
    const build = formatMoneyCents(node.improvement_cost);
    const built = (level: number) => node.improvement_base_unit * catalog.parameters.improvement_multipliers[level];
    const land = node.base_rent_or_fee;
    rents.push({ label: 'Terreno', value: formatMoneyCents(land) });
    for (let level = 1; level <= 5; level++) {
      const full = georgist ? built(level) : built(level) + land * 2; // no Big Tech só constrói quem tem o grupo, que dobra
      rents.push({ label: `Nível ${level}`, value: formatMoneyCents(full) });
    }
    if (georgist) {
      rentNote = 'Do nível 1 ao 5, o valor é o que você recebe. O do terreno vai para o Tesouro Público.';
      pros.push(`Você já pode construir aqui, por ${build} o nível, sem precisar do grupo inteiro.`);
      pros.push(`Com o nível 1, cada visita de outro jogador rende ${formatMoneyCents(built(1))} para você.`);
      cons.push('Sem construir, não rende nada: o aluguel do terreno vai para o Tesouro Público.');
      if (mine > 0) cons.push(`Você já tem ${mine} do grupo: vai precisar construir por igual em todos.`);
    } else {
      rentNote = 'Tudo vai para o dono. Os níveis já contam o terreno em dobro, de quem tem o grupo inteiro.';
      if (land > 0) pros.push(`Cada visita de outro jogador rende ${formatMoneyCents(land)} para você.`);
      else cons.push('O terreno não cobra aluguel: só rende depois de construir.');
      if (mine + 1 === same.length) {
        pros.push(`Completa o grupo: o aluguel do terreno dobra e você pode construir, por ${build} o nível.`);
      } else if (rivals === 0) {
        pros.push(`Faltarão ${same.length - mine - 1} de ${same.length} para completar o grupo, dobrar o aluguel e construir.`);
      } else {
        cons.push(`Outro jogador já tem ${rivals} do grupo. Sem o grupo inteiro não dá para construir.`);
        pros.push('Impede que outro jogador complete este grupo.');
      }
    }
  } else if (node.type === 'SPECULATION') {
    const ante = formatDollars(catalog.parameters.speculation_ante);
    rentNote = 'Esta casa não cobra aluguel de quem para aqui.';
    pros.push(`Quando outro jogador aposta aqui e perde, os ${ante} dele vão para você.`);
    cons.push('Rende pouco: só quem tira 2, 3 ou 12 perde a aposta, cerca de 1 em cada 9.');
    cons.push(`Você não precisa comprar para apostar: quem para aqui já pode apostar ${ante}.`);
  } else {
    CONCESSION_TARIFF.slice(0, same.length).forEach((t, i) =>
      rents.push({ label: `Tendo ${i + 1}`, value: formatDollars(t) })
    );
    rentNote = 'A tarifa vai para o dono e depende de quantas do mesmo tipo ele tem.';
    const now = CONCESSION_TARIFF[Math.min(mine, CONCESSION_TARIFF.length - 1)];
    pros.push(`Cada visita de outro jogador rende ${formatDollars(now)} para você${mine > 0 ? ', em cada uma das que você tem' : ''}.`);
    if (mine + rivals + 1 < same.length) pros.push('A tarifa sobe a cada outra do mesmo tipo que você comprar.');
    cons.push('Não recebe benfeitorias, então a tarifa não passa desses valores.');
    if (georgist) cons.push('Quando o Tesouro Público crescer, ela vira pública e gratuita. Você recebe uma indenização.');
  }

  pros.push(`Seu patrimônio não diminui: ela vale os mesmos ${formatMoneyCents(node.purchase_price)} que você paga.`);
  const left = me.balance - node.purchase_price;
  if (left >= 0 && left < 3000) cons.push(left === 0 ? 'Você fica sem dinheiro para as próximas contas.' : `Você fica com só ${formatMoneyCents(left)} para as próximas contas.`);
  return { rents, rentNote, pros, cons };
}
