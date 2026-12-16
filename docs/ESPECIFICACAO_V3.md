# Especificação Completa de Produto, Tabuleiro e Arquitetura: *O Jogo do Senhorio* (*The Landlord's Game*)

**Versão:** 3.0 (Documento Único Consolidado)  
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

### 2.1. Identidade Visual e Estética Editorial (Estilo Tipográfico de 1906)

* **Paleta Cromática Histórica:**
  * **Fundo do Miolo e Cartas:** Papel pergaminho creme envelhecido (`#F3EBD3`) com bordas duplas pretas (`#1C1C1C`).
  * **Escala Progressiva de Terras (4 Lados):** Os terrenos evoluem em tonalidade de verde conforme o valor fundiário aumenta ao redor do tabuleiro:
    * *Lado Inferior (Casas 1 a 9 — Preço `$25`):* Verde-claro amarelado (`#A8C66C`).
    * *Lado Esquerdo (Casas 11 a 19 — Preço `$50`):* Verde-folha médio (`#7BA05B`).
    * *Lado Superior (Casas 21 a 29 — Preço `$75`):* Verde-oliva (`#5B8246`).
    * *Lado Direito (Casas 31 a 38 — Preço `$100`):* Verde-esmeralda escuro (`#3A6332`).
  * **Ferrovias e Bondes:** Terracota / Salmão (`#D97E6A`).
  * **Utilidades, Impostos e Setores de Trabalho:** Amarelo-ocre (`#E5C158`).
  * **Áreas de Invasão (*No Trespassing*):** Ilustração campestre cercada com placas de *"Proibido Invadir — Vá para a Prisão"*.
* **Anatomia de Cada Casa da Pista:**
  * **Canto Superior Externo:** Número sequencial da casa (`1` a `40`).
  * **Cabeçalho:** Nome da propriedade ou serviço em caixa alta.
  * **Rodapé:** Valor de compra (`À VENDA $XX`) à esquerda e valor do aluguel da terra (`ALUGUEL TERRA $XX`) ou tarifa (`TARIFA $XX`) à direita.

### 2.2. Os Quatro Cantos Estratégicos

1. **Casa 40 (Canto Inferior Direito) — `TERRA MÃE` (*Mother Earth*):**
   * *Visual:* Globo terrestre ilustrado envolvido por uma faixa dourada com o lema *"O Trabalho sobre a Mãe Terra Produz Salários"*.
   * *Função:* Ponto de partida (`COMECE AQUI`). Ao completar uma volta produtiva, o jogador recebe **$100** de salário base.
2. **Casa 10 (Canto Inferior Esquerdo) — `ABRIGO` / `PRISÃO` (*Shelter / Jail*):**
   * *Visual:* Canto bipartido. A faixa externa em L representa a Necessidade Absoluta **Abrigo** (`$10`). O quadrado interno gradeado em vermelho-tijolo representa a **Prisão**.
   * *Função:* Jogadores que caem na casa por movimento normal pagam `$10` de abrigo. Jogadores enviados por invasão de propriedade ou cartas ficam detidos na grade interna.
3. **Casa 20 (Canto Superior Esquerdo) — `PARQUE CENTRAL` / `CASA DOS POBRES` (*Central Park / Poorhouse*):**
   * *Visual:* Canto bipartido. A faixa externa curva é o **Parque Central (Livre)**. O canto interno (ilustrado com um casarão de tijolos) é a **Casa dos Pobres**.
   * *Função:* Quem cai por movimento descansa gratuitamente no Parque Central. Jogadores insolventes que não conseguem pagar suas *Necessidades Absolutas* ou aluguéis são acolhidos na **Casa dos Pobres** até recuperarem recursos.
4. **Casa 30 (Canto Superior Direito) — `PROPRIEDADE DE LORDE SANGUE-AZUL` (*Lord Blueblood's Estate*):**
   * *Visual:* Propriedade murada com placa *"Proibido Invadir — Vá para a Prisão"* (Proprietário: Lorde Sangue-Azul, Londres).
   * *Função:* Envia o jogador diretamente para a cela interna da Casa 10, sem direito a receber salário.

### 2.3. O Miolo Central do Tabuleiro

* **As 4 Oportunidades Naturais de Trabalho:** Quatro faixas retangulares posicionadas na borda interna dos quatro lados da pista (*Terras Madeireiras*, *Terras Agrícolas*, *Minas de Carvão* e *Campos de Petróleo*), exibindo o salário pago pelo trabalho (`SALÁRIO $XX`) e a renda cobrada pela terra (`ALUGUEL $XX`).
* **Painel Central Duplo (Simétrico para leitura dos dois lados da mesa):**
  * **Metade Inferior (`TESOURO PÚBLICO`):** Título *O Jogo do Senhorio*, os 5 círculos coloridos das denominações monetárias (`$1`, `$5`, `$10`, `$50`, `$100`) e o cofre onde se acumulam os impostos sobre a terra.
  * **Metade Superior (`DIVERSOS`):** Espaço destinado ao baralho de *Sorte ou Revés*, títulos de propriedade e reservas do banco.

---

## 3. Catálogo Completo do Tabuleiro e Baralho (Dados Mestres)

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
| `SECTOR_TIMBERLAND` | **Terras Madeireiras** (*Timberland - No Man's Land*) | Inferior (`1–9`) | Não comprável | `$40.00` | `$0.00` | Terra Livre (Margem de Cultivo) |
| `SECTOR_FARMLANDS` | **Terras Agrícolas** (*Farmlands*) | Esquerdo (`11–19`) | `$150.00` | `$60.00` | `$25.00` | Concessão Privada |
| `SECTOR_COAL_MINES` | **Minas de Carvão** (*Coal Mines - Wylie Bear*) | Superior (`21–29`) | `$250.00` | `$80.00` | `$50.00` | Concessão Privada |
| `SECTOR_OIL_FIELDS` | **Campos de Petróleo** (*Oil Fields - John D. Squeezum*) | Direito (`31–39`) | `$350.00` | `$100.00` | `$75.00` | Concessão Privada |

### 3.3. As 40 Casas da Pista Perimetral (`board_nodes`)

| Nº | Nome em Português (Original 1906) | Tipo de Nó | Grupo | Compra | Aluguel Base / Tarifa | Custo Melhoria |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **01** | **Caminho de Volta** (*Wayback*) | `LAND_LOT` | Grupo 1 | `$25` | `$0` *(terra marginal)* | `$25` |
| **02** | **Combustível e Lenha** (*Necessity: Fuel*) | `ABSOLUTE_NECESSITY` | — | — | Taxa: `$10` | — |
| **03** | **Alameda Solitária** (*Lonely Lane*) | `LAND_LOT` | Grupo 1 | `$25` | `$2` | `$25` |
| **04** | **Reserva de Caça do Sr. Porco** (*D.F. Hogg's Preserves*) | `GO_TO_JAIL` | — | — | Vai p/ Casa 10 | — |
| **05** | **Ferrovia Expresso Real** (*Royal Rusher R.R.*) | `RAILROAD` | Ferrovia | `$50` | Tarifa: `$5` | — |
| **06** | **Estrada da Pedra** (*The Pike*) | `LAND_LOT` | Grupo 1 | `$25` | `$4` | `$25` |
| **07** | **A Fazenda** (*The Farm*) | `LAND_LOT` | Grupo 1 | `$25` | `$4` | `$25` |
| **08** | **Bolsa de Especulação** (*Speculation - I.B. Sharp*) | `SPECULATION` | Bolsa | `$50` | Aposta: `$10` | — |
| **09** | **Vila Caipira** (*Rubeville*) | `LAND_LOT` | Grupo 1 | `$25` | `$6` | `$25` |
| **10** | **Abrigo e Moradia / Prisão** (*Shelter / Jail*) | `JAIL_AND_NECESSITY` | Canto | — | Abrigo: `$10` / Fiança: `$50` | — |
| **11** | **Cidade do Ouro** (*Boomtown*) | `LAND_LOT` | Grupo 2 | `$50` | `$6` | `$50` |
| **12** | **Beco do Bode** (*Goat Alley*) | `LAND_LOT` | Grupo 2 | `$50` | `$8` | `$50` |
| **13** | **Companhia de Iluminação a Gás** (*Soakum Lighting*) | `UTILITY` | Utilidade | `$50` | Conta: `$5` | — |
| **14** | **Pátio dos Mendigos** (*Beggarman's Court*) | `LAND_LOT` | Grupo 2 | `$50` | `$8` | `$50` |
| **15** | **Ferrovia Estrela Cadente** (*Shooting Star R.R.*) | `RAILROAD` | Ferrovia | `$50` | Tarifa: `$5` | — |
| **16** | **Fileira Precária** (*Rickety Row*) | `LAND_LOT` | Grupo 2 | `$50` | `$10` | `$50` |
| **17** | **Alimentação Básica** (*Necessity: Food*) | `ABSOLUTE_NECESSITY` | — | — | Taxa: `$10` | — |
| **18** | **Praça do Mercado** (*Market Place*) | `LAND_LOT` | Grupo 2 | `$50` | `$10` | `$50` |
| **19** | **Terraço das Cabanas** (*Cottage Terrace*) | `LAND_LOT` | Grupo 2 | `$50` | `$12` | `$50` |
| **20** | **Parque Central / Casa dos Pobres** (*Park / Poorhouse*) | `PARK_AND_POORHOUSE` | Canto | — | Livre / Abrigo Social | — |
| **21** | **Rua Fácil** (*Easy Street*) | `LAND_LOT` | Grupo 3 | `$75` | `$12` | `$75` |
| **22** | **Sorte ou Revés** (*Chance*) | `ACTION_CARD` | Carta | — | Saca Carta | — |
| **23** | **Rua George** (*George Street*) | `LAND_LOT` | Grupo 3 | `$75` | `$14` | `$75` |
| **24** | **Apartamentos Maguire** (*Maguire Flats*) | `LAND_LOT` | Grupo 3 | `$75` | `$14` | `$75` |
| **25** | **Ferrovia Relâmpago** (*Gee Whiz R.R.*) | `RAILROAD` | Ferrovia | `$50` | Tarifa: `$5` | — |
| **26** | **Avenida Boa Esperança** (*Fairhope Avenue*) | `LAND_LOT` | Grupo 3 | `$75` | `$16` | `$75` |
| **27** | **Bonde Bate-Bate** (*Slambang Trolley*) | `RAILROAD` | Ferrovia | `$50` | Tarifa: `$5` | — |
| **28** | **Praça Johnson** (*Johnson Circle*) | `LAND_LOT` | Grupo 3 | `$75` | `$16` | `$75` |
| **29** | **O Bowery** (*The Bowery*) | `LAND_LOT` | Grupo 3 | `$75` | `$18` | `$75` |
| **30** | **Propriedade de Lorde Sangue-Azul** (*Lord Blueblood*) | `GO_TO_JAIL` | Canto | — | Vai p/ Casa 10 | — |
| **31** | **Broadway** (*Broadway*) | `LAND_LOT` | Grupo 4 | `$100` | `$18` | `$100` |
| **32** | **Vestuário Básico** (*Necessity: Clothing*) | `ABSOLUTE_NECESSITY` | — | — | Taxa: `$10` | — |
| **33** | **Praça Madison** (*Madison Square*) | `LAND_LOT` | Grupo 4 | `$100` | `$20` | `$100` |
| **34** | **Quinta Avenida** (*Fifth Avenue*) | `LAND_LOT` | Grupo 4 | `$100` | `$20` | `$100` |
| **35** | **Ferrovia P.D. & Q.** (*P.D. & Q. R.R.*) | `RAILROAD` | Ferrovia | `$50` | Tarifa: `$5` | — |
| **36** | **Grande Boulevard** (*Grand Boulevard*) | `LAND_LOT` | Grupo 4 | `$100` | `$22` | `$100` |
| **37** | **Sorte ou Revés** (*Chance*) | `ACTION_CARD` | Carta | — | Saca Carta | — |
| **38** | **Wall Street** (*Wall Street*) | `LAND_LOT` | Grupo 4 | `$100` | `$22` | `$100` |
| **39** | **Imposto sobre Artigos de Luxo** (*Luxury $75*) | `TAX_OR_FEE` | — | — | Taxa: `$75` | — |
| **40** | **Terra Mãe (Comece Aqui)** (*Mother Earth*) | `START` | Canto | — | Salário: `$100` | — |

### 3.4. Baralho de Eventos: Sorte ou Revés (`action_cards`)

| ID | Texto da Carta | Tipo de Ação no Motor | Parâmetros |
| :--- | :--- | :--- | :--- |
| `C01` | *O trabalho produtivo na Terra Mãe rendeu frutos. Receba $100.* | `CREDIT_PLAYER` | `amount: 100` |
| `C02` | *O monopólio do carvão elevou o preço do aquecimento. Pague $25 ao dono das Minas de Carvão ou ao Banco.* | `PAY_SECTOR_OWNER_OR_BANK` | `sector: SECTOR_COAL_MINES`, `amount: 25` |
| `C03` | *Preso por invadir a propriedade privada de Lorde Sangue-Azul! Vá diretamente para a Prisão (Casa 10).* | `SEND_TO_JAIL` | `target: 10` |
| `C04` | *Greve nas ferrovias e bondes paralisa o transporte. Perca 1 turno.* | `SKIP_NEXT_TURN` | `turns: 1` |
| `C05` | *Imposto Único sobre o valor da terra ociosa. Pague $10 por cada terreno que possuir ao Tesouro Público.* | `PAY_PER_LAND_LOT_TO_TREASURY` | `amount_per_lot: 10` |
| `C06` | *Habeas Corpus concedido pelo tribunal. Guarde esta carta para sair livre da prisão.* | `GRANT_ITEM` | `item: GET_OUT_OF_JAIL_CARD` |
| `C07` | *Avance até a Terra Mãe (Casa 40) e receba seu salário de $100.* | `MOVE_TO_NODE` | `target: 40`, `collect_pass_go: true` |
| `C08` | *Queda na Bolsa de Especulação do Sr. I.B. Sharp. Pague $20 ao dono da Bolsa ou ao Tesouro Público.* | `PAY_NODE_OWNER_OR_TREASURY` | `node: 8`, `amount: 20` |
| `C09` | *Colheita abundante nas Fazendas. Receba $40.* | `CREDIT_PLAYER` | `amount: 40` |
| `C10` | *Despesas extraordinárias de alimentação e vestuário. Pague $20.* | `DEBIT_PLAYER` | `amount: 20` |
| `C11` | *Dia de descanso gratuito no Parque Central (Casa 20). Avance sem passar pela Casa dos Pobres.* | `MOVE_TO_NODE` | `target: 20`, `collect_pass_go: false` |
| `C12` | *Benefício social distribuído pelo Tesouro Público. Receba $30.* | `CREDIT_FROM_TREASURY_OR_BANK` | `amount: 30` |

---

## 4. Regras de Negócio e Motores Econômicos

### 4.1. Mecânica de Trabalho nos Setores Naturais
* Ao cair ou iniciar o turno adjacente a um dos 4 setores internos, o jogador pode optar por **Trabalhar**:
  * O jogador recebe o salário (`WAGES`) do setor diretamente do Banco.
  * Se o setor não for terra livre (`SECTOR_TIMBERLAND`), desconta-se o aluguel da terra (`LAND_RENT`):
    * **No modo `MONOPOLIST`:** O aluguel vai para o proprietário privado da concessão.
    * **No modo `ANTI_MONOPOLIST`:** O aluguel vai integralmente para o **Tesouro Público**.

### 4.2. Cálculo de Aluguel e Benfeitorias
* **Terrenos (`LAND_LOT`):** $\text{AluguelTotal} = \text{AluguelTerra} + \text{RendimentoBenfeitorias}$.
  * No modo `MONOPOLIST`, possuir todos os terrenos de um mesmo grupo (`Grupo 1` a `Grupo 4`) dobra o `AluguelTerra` base e `100%` do `AluguelTotal` vai para o proprietário.
  * No modo `ANTI_MONOPOLIST`, o `AluguelTerra` nunca dobra e vai sempre para o **Tesouro Público**; o proprietário recebe apenas o `RendimentoBenfeitorias` (construídas de forma uniforme entre os lotes do grupo).
* **Ferrovias e Utilidades:** Tarifa base de `$5`, multiplicada pelo número de concessões do mesmo proprietário (`$5`, `$10`, `$20`, `$40`).
* **Bolsa de Especulação (Casa 8):** O jogador pode apostar `$10` (`ANTE`) nos dados: soma `7` ou `11` ganha o dobro (`+$20`); soma `2`, `3` ou `12` perde a aposta para o dono da Bolsa (ou Tesouro); demais somas devolvem o valor.

### 4.3. Insolvência: Falência vs. Casa dos Pobres (*Poorhouse*)
* Quando `balance < 0` após pagar aluguel ou uma *Necessidade Absoluta*:
  * Primeiro, o jogador deve vender benfeitorias (pela metade do custo) ou hipotecar ativos (`50%` do valor de compra).
  * Se ainda assim não cobrir a dívida:
    * **Modo `MONOPOLIST`:** O jogador é declarado **`BANKRUPT`** e eliminado. O último jogador solvente vence.
    * **Modo `ANTI_MONOPOLIST`:** O jogador é enviado para a **Casa dos Pobres (`IN_POORHOUSE` — Casa 20)**, onde fica isento de taxas e recebe auxílio mínimo do Tesouro Público até acumular saldo para voltar a produzir.

### 4.4. Gatilhos de Estatização e Vitória Coletiva (`ANTI_MONOPOLIST`)
Ao final de cada rodada completa, o servidor avalia o saldo acumulado no `PublicTreasury`:
1. **Saldo $\ge \$200$:** Estatização compulsória das **Ferrovias e Bonde** (transporte torna-se gratuito).
2. **Saldo $\ge \$100$ (após ferrovias):** Estatização da **Companhia de Iluminação a Gás** (tarifa zerada).
3. **Saldo $\ge \$300$ (após utilidades):** Estatização dos **Setores Naturais de Trabalho** (trabalhadores passam a reter 100% de seus salários) e incremento de `+$20` no salário base da *Terra Mãe*.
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
| **`matches`** | `id`, `game_mode`, `status`, `current_turn`, `current_player_order`, `mother_earth_wage`, `version` | `PK (id UUID)`, `CHECK (game_mode IN ('ANTI_MONOPOLIST', 'MONOPOLIST'))` |
| **`public_treasuries`** | `match_id`, `fund_balance`, `railroads_nationalized`, `utilities_nationalized`, `sectors_nationalized`, `total_dividends_paid` | `PK/FK (match_id)`, `CHECK (fund_balance >= 0)` |
| **`match_players`** | `id`, `match_id`, `user_name`, `turn_order`, `balance`, `position`, `status`, `jail_turns`, `consecutive_doubles`, `skip_next_turn` | `PK (id UUID)`, `UNIQUE (match_id, turn_order)`, `CHECK (position BETWEEN 1 AND 40)` |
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
   * *Comandos de Entrada:* `CMD_ROLL_DICE`, `CMD_WORK_SECTOR`, `CMD_SPECULATE_BET`, `CMD_BUY_ASSET`, `CMD_DECLINE_ASSET`, `CMD_PLACE_BID`, `CMD_BUILD_IMPROVEMENT`, `CMD_MORTGAGE_ASSET`, `CMD_PAY_BAIL`, `CMD_END_TURN`.
   * *Eventos de Saída:* `EVT_DICE_ROLLED`, `EVT_LABOR_COMPLETED`, `EVT_RENT_SPLIT_PAID`, `EVT_SENT_TO_POORHOUSE`, `EVT_SENT_TO_JAIL`, `EVT_TREASURY_NATIONALIZATION`, `EVT_CARD_DRAWN`, `EVT_GAME_OVER`.
