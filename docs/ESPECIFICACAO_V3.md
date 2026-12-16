# Especificação Completa de Produto, Tabuleiro e Arquitetura: *O Jogo do Senhorio* (*The Landlord's Game*)

**Versão:** 3.1 — Edição IA & Rede  
**Base Histórica:** Patente US 748,626 (5 de Janeiro de 1904) e Edição *Economic Game Co.* (1906) — Elizabeth Magie  
**Status Legal:** Domínio Público (Adaptação Original em Português Brasileiro)  
**Stack de Backend:** Go (Golang) + PostgreSQL  

---

## 1. Visão Geral e Propósito do Sistema

Este documento reúne a especificação completa de design de produto, layout visual do tabuleiro, regras econômicas, modelagem relacional (PostgreSQL) e arquitetura de software (Go) para **O Jogo do Senhorio**, uma adaptação fiel em português do jogo original criado por **Elizabeth Magie**.

O sistema opera como um **Servidor de Regras Autoritativo** (*Authoritative Game Server*) em **Go**, com persistência transacional ACID e livro-razão contábil em **PostgreSQL**. Seu núcleo preserva as três mecânicas originais de Magie:
1. **Dualidade de Regras (`GAME_MODE`):** Alternância entre o modo **Antimonopolista / Georgista** (`ANTI_MONOPOLIST`) e o modo **Monopolista** (`MONOPOLIST`).
2. **Oportunidades Naturais de Trabalho:** Quatro áreas produtivas no interior do tabuleiro onde os jogadores geram riqueza através do trabalho, sujeitas ou não à renda fundiária.
3. **Separação entre Renda da Terra e Rendimento do Trabalho:** No modo Georgista, o aluguel do solo é recolhido pelo **Tesouro Público** para financiar serviços gratuitos e dividendos coletivos, enquanto o proprietário retém apenas o rendimento das benfeitorias que construiu.

---

## 2. Especificação Visual, Espacial e Semântica do Tabuleiro

O tabuleiro é um quadrado simétrico composto por uma **pista externa de 40 casas numeradas de 1 a 40** (em sentido horário, partindo da casa seguinte ao canto inferior direito) e um **miolo central** dividido entre os **4 Setores de Trabalho** e o **Painel do Tesouro Público**.

### 2.1. Identidade Visual

A edição vigente é a **"IA & Rede"**: o tabuleiro de 1906 foi trazido para a economia digital brasileira, mantendo a mecânica, as posições e os valores originais. Paleta, tipografia, componentes e telas estão em [`DESCRITIVO_TELAS_E_INTERFACE.md`](DESCRITIVO_TELAS_E_INTERFACE.md).

Os nomes de 1906 permanecem apenas como referência histórica (campo `original_name` do catálogo, exibido no inspetor de propriedades) e em identificadores internos, como `SECTOR_COAL_MINES` e `IN_POORHOUSE`.

### 2.2. Os Quatro Cantos Estratégicos

1. **Casa 40 (inferior direito), `Ponto Partida`** (*Mother Earth*): início do jogo. Ao completar uma volta, chegando ou passando por ela, o jogador recebe o salário da volta (**$100** iniciais). Sair da Casa 40 no começo da volta não paga salário.
2. **Casa 10 (inferior esquerdo), `Hotel $10 / Bloqueio`** (*Shelter / Jail*): quem cai por movimento normal paga `$10` de hospedagem. Quem é enviado por invasão, carta ou três duplas seguidas fica detido no Bloqueio.
3. **Casa 20 (superior esquerdo), `Praça Wi-Fi / Apoio Social`** (*Central Park / Poorhouse*): descanso gratuito para quem cai por movimento. No modo georgista, abriga no Apoio Social os jogadores insolventes.
4. **Casa 30 (superior direito), `Condomínio VIP`** (*Lord Blueblood's Estate*): envia o jogador direto ao Bloqueio da Casa 10, sem salário.

### 2.3. O Miolo Central do Tabuleiro

* **Os 4 Setores Produtivos**, um em cada lado interno da pista: *Economia Colaborativa*, *Entregas & Comércio*, *Serviços de Nuvem & 5G* e *Empresas de IA*, com o salário pago e o aluguel cobrado.
* **Painel central:** baralho *Sorte ou Azar*, última rolagem de dados, Cofre Público, salário da volta e marcos de estatização.

---

## 3. Catálogo Completo do Tabuleiro e Baralho (Dados Mestres)

Fonte da verdade: `internal/domain/board/catalog.go`. Ao alterar o catálogo, atualize as tabelas abaixo.

### 3.1. Parâmetros Globais de Economia

| Parâmetro | Valor Padrão | Descrição |
| :--- | :--- | :--- |
| `initial_player_balance` | `$100.00` | Saldo inicial de cada jogador. |
| `mother_earth_cycle_wage` | `$100.00` | Salário base ao completar o ciclo pela Casa 40. |
| `jail_bail_fee` | `$50.00` | Fiança para sair imediatamente da Prisão. |
| `speculation_ante` | `$10.00` | Aposta mínima na Bolsa de Especulação (Casa 8). |
| `mortgage_rate` | `50%` | Percentual do valor de compra obtido ao hipotecar. |
| `unmortgage_interest` | `10%` | Juros cobrados sobre o valor hipotecado para resgate. |
| `improvement_multipliers` | `0: 0x \| 1: 5x \| 2: 15x \| 3: 45x \| 4: 80x \| 5: 125x` | Multiplicadores sobre o `base_rent` conforme o nível de benfeitorias (1 a 5). |

### 3.2. Os 4 Setores Internos de Trabalho (`labor_sectors`)

| ID do Setor | Nome em Português (Original) | Lado / Casas Adjacentes | Compra | Salário (`WAGES`) | Aluguel Terra (`RENT`) | Regime Inicial |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| `SECTOR_TIMBERLAND` | **Economia Colaborativa (Livre)** (*Timberland - No Man's Land*) | Inferior (`1–9`) | Não comprável | `$40` | `$0` | Trabalho Livre (Taxa $0) |
| `SECTOR_FARMLANDS` | **Entregas & Comércio** (*Farmlands*) | Esquerdo (`11–19`) | `$150` | `$60` | `$25` | Concessão Digital |
| `SECTOR_COAL_MINES` | **Serviços de Nuvem & 5G** (*Coal Mines - Wylie Bear*) | Superior (`21–29`) | `$250` | `$80` | `$50` | Infraestrutura de Nuvem |
| `SECTOR_OIL_FIELDS` | **Empresas de IA** (*Oil Fields - John D. Squeezum*) | Direito (`31–39`) | `$350` | `$100` | `$75` | Clusters de IA |

### 3.3. As 40 Casas da Pista Perimetral (`board_nodes`)

| Nº | Nome em Português (Original 1906) | Tipo de Nó | Grupo | Compra | Aluguel Base / Tarifa | Custo Melhoria |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **01** | **Vila Popular** (*Wayback*) | `LAND_LOT` | Grupo 1 (Acesso) | `$25` | `$0` *(solo livre)* | `$25` |
| **02** | **Internet Casa** (*Necessity: Fuel*) | `ABSOLUTE_NECESSITY` | — | — | Taxa: `$10` | — |
| **03** | **Rua do Wi-Fi** (*Lonely Lane*) | `LAND_LOT` | Grupo 1 (Acesso) | `$25` | `$2` | `$25` |
| **04** | **Área Privada** (*D.F. Hogg's Preserves*) | `GO_TO_JAIL` | — | — | Vai p/ Casa 10 | — |
| **05** | **Metrô Elétr.** (*Royal Rusher R.R.*) | `RAILROAD` | Backbone & Mobilidade | `$50` | Tarifa: `$5` | — |
| **06** | **Av. dos Apps** (*The Pike*) | `LAND_LOT` | Grupo 1 (Acesso) | `$25` | `$4` | `$25` |
| **07** | **Café Wi-Fi** (*The Farm*) | `LAND_LOT` | Grupo 1 (Acesso) | `$25` | `$4` | `$25` |
| **08** | **Bolsa Cripto** (*Speculation - I.B. Sharp*) | `SPECULATION` | Especulação Digital | `$50` | Aposta: `$10` | — |
| **09** | **Bairro Solar** (*Rubeville*) | `LAND_LOT` | Grupo 1 (Acesso) | `$25` | `$6` | `$25` |
| **10** | **Hotel $10 / Bloqueio** (*Shelter / Jail*) | `JAIL_AND_NECESSITY` | Canto | — | Hotel: `$10` / Fiança: `$50` | — |
| **11** | **Polo Digital** (*Boomtown*) | `LAND_LOT` | Grupo 2 (Digital) | `$50` | `$6` | `$50` |
| **12** | **Rua Delivery** (*Goat Alley*) | `LAND_LOT` | Grupo 2 (Digital) | `$50` | `$8` | `$50` |
| **13** | **Energia Solar** (*Soakum Lighting*) | `UTILITY` | Energia Limpa | `$50` | Tarifa: `$5` | — |
| **14** | **Home Office** (*Beggarman's Court*) | `LAND_LOT` | Grupo 2 (Digital) | `$50` | `$8` | `$50` |
| **15** | **Rede 5G** (*Shooting Star R.R.*) | `RAILROAD` | Backbone & Mobilidade | `$50` | Tarifa: `$5` | — |
| **16** | **Loja Online** (*Rickety Row*) | `LAND_LOT` | Grupo 2 (Digital) | `$50` | `$10` | `$50` |
| **17** | **Conta de Luz** (*Necessity: Food*) | `ABSOLUTE_NECESSITY` | — | — | Taxa: `$10` | — |
| **18** | **Shop. Virtual** (*Market Place*) | `LAND_LOT` | Grupo 2 (Digital) | `$50` | `$10` | `$50` |
| **19** | **Lofts Smart** (*Cottage Terrace*) | `LAND_LOT` | Grupo 2 (Digital) | `$50` | `$12` | `$50` |
| **20** | **Praça Wi-Fi / Apoio Social** (*Central Park / Poorhouse*) | `PARK_AND_POORHOUSE` | Canto | — | Livre / Apoio Social | — |
| **21** | **Rua da Fibra** (*Easy Street*) | `LAND_LOT` | Grupo 3 (Inovação) | `$75` | `$12` | `$75` |
| **22** | **Sorte ou Azar** (*Chance*) | `ACTION_CARD` | Carta | — | Saca carta | — |
| **23** | **Av. Inovação** (*George Street*) | `LAND_LOT` | Grupo 3 (Inovação) | `$75` | `$14` | `$75` |
| **24** | **Edifício Smart** (*Maguire Flats*) | `LAND_LOT` | Grupo 3 (Inovação) | `$75` | `$14` | `$75` |
| **25** | **Rede 6G** (*Gee Whiz R.R.*) | `RAILROAD` | Backbone & Mobilidade | `$50` | Tarifa: `$5` | — |
| **26** | **Al. Drones** (*Fairhope Avenue*) | `LAND_LOT` | Grupo 3 (Inovação) | `$75` | `$16` | `$75` |
| **27** | **Carros Elétr.** (*Slambang Trolley*) | `RAILROAD` | Backbone & Mobilidade | `$50` | Tarifa: `$5` | — |
| **28** | **Praça da IA** (*Johnson Circle*) | `LAND_LOT` | Grupo 3 (Inovação) | `$75` | `$16` | `$75` |
| **29** | **Streaming Hub** (*The Bowery*) | `LAND_LOT` | Grupo 3 (Inovação) | `$75` | `$18` | `$75` |
| **30** | **Condomínio VIP** (*Lord Blueblood's Estate*) | `GO_TO_JAIL` | Canto | — | Vai p/ Casa 10 | — |
| **31** | **Distrito IA** (*Broadway*) | `LAND_LOT` | Grupo 4 (Mercado & IA) | `$100` | `$18` | `$100` |
| **32** | **Plano Saúde** (*Necessity: Clothing*) | `ABSOLUTE_NECESSITY` | — | — | Taxa: `$10` | — |
| **33** | **Praça Futuro** (*Madison Square*) | `LAND_LOT` | Grupo 4 (Mercado & IA) | `$100` | `$20` | `$100` |
| **34** | **5ª Av. Digital** (*Fifth Avenue*) | `LAND_LOT` | Grupo 4 (Mercado & IA) | `$100` | `$20` | `$100` |
| **35** | **Trem Bala** (*P.D. & Q. R.R.*) | `RAILROAD` | Backbone & Mobilidade | `$50` | Tarifa: `$5` | — |
| **36** | **Av. Startups** (*Grand Boulevard*) | `LAND_LOT` | Grupo 4 (Mercado & IA) | `$100` | `$22` | `$100` |
| **37** | **Sorte ou Azar** (*Chance*) | `ACTION_CARD` | Carta | — | Saca carta | — |
| **38** | **Faria Lima** (*Wall Street*) | `LAND_LOT` | Grupo 4 (Mercado & IA) | `$100` | `$22` | `$100` |
| **39** | **Imposto Luxo** (*Luxury $75*) | `TAX_OR_FEE` | — | — | Taxa: `$75` | — |
| **40** | **Ponto Partida** (*Mother Earth*) | `START` | Canto | — | Salário: `$100` | — |

### 3.4. Baralho de Eventos: Sorte ou Azar (`action_cards`)

| ID | Texto da Carta | Tipo de Ação no Motor | Parâmetros |
| :--- | :--- | :--- | :--- |
| `C01` | *Projeto open-source adotado globalmente na rede! Receba $100.* | `CREDIT_PLAYER` | `amount: 100` |
| `C02` | *O oligopólio da nuvem elevou o custo dos servidores. Pague $25 ao dono de Serviços de Nuvem & 5G ou ao Banco.* | `PAY_SECTOR_OWNER_OR_BANK` | `amount: 25`, `target_sector: SECTOR_COAL_MINES` |
| `C03` | *Firewall acionado por invadir o Condomínio VIP! Vá diretamente para o Bloqueio (Casa 10).* | `SEND_TO_JAIL` | `target_node: 10` |
| `C04` | *Apagão nas redes 5G e transporte elétrico paralisa a mobilidade. Perca 1 turno.* | `SKIP_NEXT_TURN` | `skip_turns: 1` |
| `C05` | *Imposto Único sobre imóveis parados. Pague $10 por cada propriedade sua ao Tesouro Público.* | `PAY_PER_LAND_LOT_TO_TREASURY` | `amount: 10` |
| `C06` | *Habeas Corpus Digital concedido! Guarde este token para sair livre do Bloqueio.* | `GRANT_ITEM` | `item_granted: GET_OUT_OF_JAIL_CARD` |
| `C07` | *Avance até o Ponto de Partida (Casa 40) e receba seu salário da volta.* | `MOVE_TO_NODE` | `target_node: 40`, `collect_pass_go: true` |
| `C08` | *Crash repentino na Bolsa Cripto! Pague $20 ao dono da Bolsa Cripto ou ao Tesouro Público.* | `PAY_NODE_OWNER_OR_TREASURY` | `amount: 20`, `target_node: 8` |
| `C09` | *Recorde de entregas e vendas digitais na semana. Receba $40.* | `CREDIT_PLAYER` | `amount: 40` |
| `C10` | *Despesas extras com energia, internet e plano de saúde. Pague $20.* | `DEBIT_PLAYER` | `amount: 20` |
| `C11` | *Conexão livre na Praça Wi-Fi (Casa 20). Avance para descansar sem taxas.* | `MOVE_TO_NODE` | `target_node: 20`, `collect_pass_go: false` |
| `C12` | *Dividendo digital distribuído pelo Tesouro Público. Receba $30.* | `CREDIT_FROM_TREASURY_OR_BANK` | `amount: 30` |

---

## 4. Regras de Negócio e Motores Econômicos

### 4.1. Mecânica de Trabalho nos Setores Produtivos
* Ao cair ou iniciar o turno adjacente a um dos 4 setores produtivos, o jogador pode optar por **Trabalhar**:
  * O jogador recebe o salário (`WAGES`) do setor diretamente do Banco.
  * Se o setor não for terra livre (`SECTOR_TIMBERLAND`), desconta-se o aluguel da terra (`LAND_RENT`):
    * **No modo `MONOPOLIST`:** O aluguel vai para o proprietário privado da concessão.
    * **No modo `ANTI_MONOPOLIST`:** O aluguel vai integralmente para o **Tesouro Público**.

### 4.2. Cálculo de Aluguel e Benfeitorias
* **Terrenos (`LAND_LOT`):** $\text{AluguelTotal} = \text{AluguelTerra} + \text{RendimentoBenfeitorias}$.
  * No modo `MONOPOLIST`, possuir todos os terrenos de um mesmo grupo (`Grupo 1` a `Grupo 4`) dobra o `AluguelTerra` base e `100%` do `AluguelTotal` vai para o proprietário.
  * No modo `ANTI_MONOPOLIST`, o `AluguelTerra` nunca dobra e vai sempre para o **Tesouro Público**; o proprietário recebe apenas o `RendimentoBenfeitorias` (construídas de forma uniforme entre os lotes do grupo).
* **Backbone & Mobilidade e Energia Solar:** Tarifa base de `$5`, multiplicada pelo número de concessões do mesmo proprietário (`$5`, `$10`, `$20`, `$40`).
* **Bolsa Cripto (Casa 8):** O jogador pode apostar `$10` (`ANTE`) nos dados: soma `7` ou `11` ganha o dobro (`+$20`); soma `2`, `3` ou `12` perde a aposta para o dono da Bolsa (ou Tesouro); demais somas devolvem o valor.

### 4.3. Insolvência: Falência vs. Apoio Social (*Poorhouse*)
* Quando `balance < 0` após pagar aluguel ou uma *Necessidade Absoluta*:
  * Primeiro, o jogador deve vender benfeitorias (pela metade do custo) ou hipotecar ativos (`50%` do valor de compra).
  * Se ainda assim não cobrir a dívida:
    * **Modo `MONOPOLIST`:** O jogador é declarado **`BANKRUPT`** e eliminado. O último jogador solvente vence.

#### Desistência (`CMD_RESIGN`)

* Aceita a qualquer momento da partida, mesmo fora da vez ou durante um leilão. O jogador passa a `RESIGNED`: pode assistir, mas não volta a jogar.
* Propriedades e concessões voltam ao Banco sem benfeitorias nem hipoteca. O saldo vai para o Tesouro Público (`ANTI_MONOPOLIST`) ou para o Banco (`MONOPOLIST`); saldo negativo é assumido pelo Banco.
* Se era dele o maior lance do leilão, o lance é cancelado e todos podem disputar de novo. Se era a vez dele, ela passa adiante (quando há leilão, só depois que ele fecha).
* Restando um jogador, a partida termina: no `MONOPOLIST` ele vence; no `ANTI_MONOPOLIST` a mesa é encerrada sem vencedor.
* Antes do início não há desistência: `POST /api/matches/{id}/leave` libera todos os assentos da conta, e a sala vazia é fechada.
* Se só restarem jogadores virtuais (dois ou mais), a partida é encerrada sem vencedor.

#### Prazo do leilão

* Na abertura e a cada lance, os outros jogadores têm 13 segundos (`AuctionResponseTime`) para responder. Quem não responde passa automaticamente, e o leilão fecha: leva quem deu o maior lance ou, sem lances, a propriedade continua no Banco.
* Quem encerra é o ator da partida, no servidor, mesmo com o jogador desconectado. O prazo fica em `active_auctions.expires_at`; a tela recebe o que resta em `expires_in_ms`.

#### Jogador virtual (`is_bot`)

* Entra por `POST /api/matches/{id}/bots` e sai por `POST /api/matches/{id}/bots/{playerID}/remove`, só antes do início e a pedido de quem tem assento na mesa. Não tem conta, e ninguém pode enviar comandos por ele.
* As decisões ficam em `internal/domain/engine/bot.go`, com regras fixas, e passam pelo mesmo `Execute` dos demais. Quem dá o ritmo é o ator da partida (`Manager.BotDelay`), que também retoma a vez do jogador virtual após um reinício do servidor.
* No modo `MONOPOLIST`, como não há troca de propriedades, os grupos tendem a ficar divididos e a partida pode não terminar.
    * **Modo `ANTI_MONOPOLIST`:** O jogador é enviado para o **Apoio Social (`IN_POORHOUSE` — Casa 20)**, onde fica isento de taxas e recebe auxílio mínimo do Tesouro Público até acumular saldo para voltar a produzir.

### 4.4. Gatilhos de Estatização e Vitória Coletiva (`ANTI_MONOPOLIST`)
Ao final de cada rodada completa, o servidor avalia o saldo acumulado no `PublicTreasury`:
1. **Saldo $\ge \$200$:** Estatização compulsória das **Backbone & Mobilidade**: Metrô Elétrico, Rede 5G, Rede 6G, Carros Elétricos e Trem Bala (uso gratuito).
2. **Saldo $\ge \$100$ (após o Backbone):** Estatização da **Energia Solar** (tarifa zerada).
3. **Saldo $\ge \$300$ (após utilidades):** Estatização dos **Setores Produtivos** (trabalhadores passam a reter 100% de seus salários) e incremento de `+$20` no salário da volta.
4. **Vitória Coletiva:** Quando o jogador de menor patrimônio líquido atingir **`$1.000,00`**, a partida encerra com **vitória compartilhada de todos os participantes**.

---

## 5. Arquitetura de Software (Go) e Modelagem (PostgreSQL)

### 5.1. Organização de Pacotes em Go (*Clean Architecture*)
* **`internal/domain/board`**: Carregamento e validação imutável das 40 casas, grupos, setores de trabalho e baralho.
* **`internal/domain/engine`**: Máquina de estados finita do turno, cálculo de aluguéis, estratégia dual (`AntiMonopolistStrategy` / `MonopolistStrategy`) e regras da *Poorhouse*.
* **`internal/domain/ledger`**: Motor contábil de partidas dobradas (*Double-Entry Bookkeeping*), garantindo que toda movimentação financeira tenha origem, destino e trilha de auditoria.
* **`internal/repository/postgres`**: Persistência transacional utilizando driver `pgx` com bloqueio pessimista por partida (`SELECT ... FOR UPDATE`).
* **`internal/transport/realtime`**: API REST para criação/listagem de salas e WebSockets para envio de comandos e transmissão em tempo real de eventos de jogo.

### 5.2. Esquema Relacional no PostgreSQL

| Tabela | Colunas e Responsabilidade | Chaves e Restrições |
| :--- | :--- | :--- |
| **`users`** | `id`, `handle`, `email`, `password_hash`, `pawn_color` | `PK (id UUID)`, únicos sem diferenciar maiúsculas |
| **`matches`** | `id`, `game_mode`, `status`, `current_turn`, `current_player_order`, `mother_earth_wage`, `version` | `PK (id UUID)`, `CHECK (game_mode IN ('ANTI_MONOPOLIST', 'MONOPOLIST'))` |
| **`public_treasuries`** | `match_id`, `fund_balance`, `railroads_nationalized`, `utilities_nationalized`, `sectors_nationalized`, `total_dividends_paid` | `PK/FK (match_id)`, `CHECK (fund_balance >= 0)` |
| **`match_players`** | `id`, `match_id`, `user_id` (conta que controla o peão), `user_name`, `turn_order`, `balance`, `position`, `status`, `jail_turns`, `consecutive_doubles`, `skip_next_turn` | `PK (id UUID)`, `UNIQUE (match_id, turn_order)`, `CHECK (position BETWEEN 1 AND 40)` |
| **`match_assets`** | `id`, `match_id`, `board_index`, `asset_type`, `owner_player_id`, `improvements_count`, `is_mortgaged`, `is_publicly_owned` | `PK (id UUID)`, `UNIQUE (match_id, board_index)`, `CHECK (improvements_count BETWEEN 0 AND 5)` |
| **`match_labor_sectors`** | `id`, `match_id`, `sector_id`, `owner_player_id`, `is_nationalized`, `total_workers_served` | `PK (id UUID)`, `UNIQUE (match_id, sector_id)` |
| **`player_inventory`** | `id`, `player_id`, `item_type`, `acquired_at_turn` | `PK (id UUID)`, `FK (player_id)` |
| **`active_auctions`** | `id`, `match_id`, `asset_id`, `highest_bid`, `highest_bidder_id`, `expires_at`, `status` | `PK (id UUID)`, `FK (match_id)` |
| **`ledger_transactions`** | `id`, `match_id`, `turn_number`, `source_type`, `source_id`, `dest_type`, `dest_id`, `amount`, `tx_type`, `created_at` | `PK (id UUID)`, `FK (match_id)`, `amount NUMERIC(12,2)` |
| **`match_events_log`** | `sequence_id`, `match_id`, `event_type`, `payload`, `created_at` | `PK (sequence_id BIGSERIAL)`, `payload JSONB` |

### 5.3. Controle de Concorrência e Fluxo de Turno
1. **Exclusão Mútua por Partida:** Em memória (Go), um *Actor/Channel* por `match_id` serializa os comandos recebidos; no PostgreSQL, cada operação abre transação com `SELECT ... FOR UPDATE` na linha da partida.
2. **Fases do Turno (`TurnPhase`):**
   * `AWAITING_ROLL` $\rightarrow$ `RESOLVING_MOVEMENT` $\rightarrow$ `AWAITING_DECISION` (compra, trabalho em setor ou aposta na especulação) $\rightarrow$ `AUCTION_IN_PROGRESS` (se recusar compra) $\rightarrow$ `DEBT_RESOLUTION` (se saldo negativo) $\rightarrow$ `MANAGEMENT_PHASE` (construção/hipoteca) $\rightarrow$ `END_OF_ROUND_HOOKS` (estatizações do Tesouro).
3. **Contratos WebSocket:**
   * *Comandos de Entrada:* `CMD_ROLL_DICE`, `CMD_WORK_SECTOR`, `CMD_SPECULATE_BET`, `CMD_BUY_ASSET`, `CMD_DECLINE_ASSET`, `CMD_PLACE_BID`, `CMD_BUILD_IMPROVEMENT`, `CMD_MORTGAGE_ASSET`, `CMD_PAY_BAIL`, `CMD_END_TURN`, `CMD_BUY_SECTOR`, `CMD_PASS_AUCTION`, `CMD_SELL_IMPROVEMENT`, `CMD_UNMORTGAGE_ASSET`, `CMD_USE_JAIL_CARD`, `CMD_RESOLVE_INSOLVENCY`, `CMD_RESIGN`.
   * *Eventos de Saída:* `EVT_DICE_ROLLED`, `EVT_LABOR_COMPLETED`, `EVT_RENT_SPLIT_PAID`, `EVT_SENT_TO_POORHOUSE`, `EVT_SENT_TO_JAIL`, `EVT_TREASURY_NATIONALIZATION`, `EVT_CARD_DRAWN`, `EVT_GAME_OVER`.
4. **Autorização:**
   * Criar, entrar, iniciar e jogar exigem sessão (`Authorization: Bearer <token>`). No WebSocket, o cliente envia `{"type":"AUTH","token":"..."}` logo após conectar; sem isso, só assiste.
   * Cada peão pertence à conta que o adicionou (`match_players.user_id`), e só ela pode enviar comandos por ele. Uma conta pode ter vários peões na mesma mesa (jogadores locais).
   * Só participantes podem iniciar a partida. Nas filas e nos convites, o nome do peão é sempre o codinome da conta.
