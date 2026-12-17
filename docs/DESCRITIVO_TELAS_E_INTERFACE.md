# Descritivo Completo de Telas, Funções e Interface — *O Jogo do Senhorio: Edição IA & Rede* (v3.1)

Este documento descreve todas as telas, componentes visuais, tokens de design, fluxos de matchmaking, convites, estados do tabuleiro e contratos de API da **Edição IA & Rede** de **O Jogo do Senhorio** (*The Landlord's Game* — Elizabeth Magie, 1904, reimaginado para a economia digital contemporânea).

---

## 1. Fluxo Geral das 4 Telas

```mermaid
flowchart TD
    Boot["Acesso (/)"] --> TokenCheck{"Possui sessão autenticada\n(senhorio_auth_token)?"}
    TokenCheck -- "Não" --> T0["TELA 0: Apresentação, Pré-cadastro & Login\n(AuthView.tsx)"]
    T0 -- "POST /api/auth/register ou /login" --> T1["TELA 1: Salão Principal (LobbyView.tsx)\n• Aba 1: Partida Aleatória (Matchmaking Squad)\n• Aba 2: Sala Fechada por Código de Convite"]

    TokenCheck -- "Sim (sem ?match)" --> T1
    T1 -- "Matchmaking iniciado ou Abrir Sala" --> T2["TELA 2: Sincronização Inicial (SyncView.tsx)\n• GET /api/board (40 nós, 4 setores, 12 cartas)\n• INITIAL_SNAPSHOT via WebSocket"]
    T2 --> T3["TELA 3: Mesa de Jogo Principal\n• Tabuleiro 11x11 IA & Rede + Peões 3D SVG\n• Central de Comando Lateral (400px)"]
    T3 -- "Voltar ao Salão" --> T1
```

---

## 2. Design System — *Edição IA & Rede* (Tailwind CSS)

Definido em `web/tailwind.config.js` e `web/src/styles/theme.css`:

* **Tipografia Google Fonts:**
  * `Outfit` (`600`, `700`): Títulos, manchetes e iniciais dos peões 3D (`font-display`, `font-headline`, `font-title`).
  * `Work Sans` (`400`, `600`): Corpo de texto, botões e rótulos (`font-body`, `font-label`).
  * `Space Mono` (`400`, `700`): Valores monetários, códigos de convite, coordenadas de nós e livro-razão (`font-mono`).
  * **Ícones:** `Material Symbols Outlined` (`hub`, `shuffle`, `vpn_key`, `sync`, `casino`, `domain_add`, `gavel`, `work`, `candlestick_chart`, `cell_tower`, `solar_power`, `electric_car`, `security`, `volunteer_activism`, etc.).
* **Superfícies e Bordas Neo-Brutalistas:**
  * Fundo base quente `#FDF9F6` (`light-background`), cartões `#FFFFFF` / `#F7F3F0` com bordas nítidas de `1.5px` em `#1C1B1A` (`light-on-surface`) e sombra sólida deslocada (`shadow-[0_2px_0_#1C1B1A]` e `shadow-[0_4px_0_#1C1B1A]`).
* **Cores Semânticas do Tabuleiro:**
  * **Primária (Terracota):** `#9B2F00` (`light-primary`) / Container `#C2410C`.
  * **Secundária (Jade / Georgista):** `#006A61` (`light-secondary`) / Container `#86F2E4`.
  * **Terciária (Cobalto):** `#0051AF` (`light-tertiary`).
  * **Escala dos 4 Grupos de Lotes:** Grupo 1 `#84CC16` (Acesso `$25`) $\rightarrow$ Grupo 2 `#10B981` (Digital `$50`) $\rightarrow$ Grupo 3 `#0D9488` (Inovação `$75`) $\rightarrow$ Grupo 4 `#0F766E` (Mercado & IA `$100`).
  * **Backbone & Mobilidade (5G, 6G, Metrô, Trem Bala, Carros Elétricos):** `#EA580C` (`backbone`).
  * **Utilidades, Energia Solar, Cripto e Taxas:** `#D97706` (`utility` / `accent`).
  * **Firewall / Áreas Restritas:** `#DC2626` (`firewall`).

---

## 3. Cabeçalho Global Fixo (`App.tsx`)

Barra superior `sticky top-0 z-30` presente nas 4 telas:
* **Identidade à esquerda:** Ícone `hub` em caixa terracota com sombra sólida, título **`O JOGO DO SENHORIO`**, selo **`IA & REDE`** em jade e subtítulo contextual.
* **Controles contextuais à direita:**
  * *Na Tela 0:* Selo **`● SERVIDOR ONLINE`**.
  * *Na Tela 1:* Crachá do operador autenticado com a cor do seu peão (`● Ada_Lovelace`) + botão **`Sair`** (`logout`).
  * *Nas Telas 2 e 3:* Botão **`Copiar Link da Sala`** (`link`) e botão **`Voltar ao Salão`** (`arrow_back`).

---

## 4. Tela 0 — Apresentação, Pré-cadastro & Login (`AuthView.tsx`)

Grid de 12 colunas (`lg:grid-cols-12`):
* **Coluna Esquerda (7 colunas) — Apresentação:**
  * Manchete: *"Economia Compartilhada ou Monopólio Digital?"*.
  * 3 Cartões de Pilares: **Dualidade de Regras** (`balance`), **Economia do Dia a Dia** (`memory`) e **Salas Online** (`groups`).
  * Rodapé técnico: `2 a 6 jogadores por mesa • Livro-Razão contábil em tempo real • Sincronização WebSocket`.
* **Coluna Direita (5 colunas) — Cartão de Autenticação:**
  * **Aba `Pré-cadastro` (`POST /api/auth/register`):** Campos `Codinome na Rede *`, `E-mail *`, `Senha *` (hash `bcrypt` salvo na tabela PostgreSQL `users`), seletor visual de **Cor do Peão 3D** (*Terracota `#9B2F00`*, *Jade `#006A61`*, *Cobalto `#0051AF`*, *Âmbar `#D97706`*) e botão `Avançar para Seleção de Sala`.
  * **Aba `Já tenho conta` (`POST /api/auth/login`):** Entrada por e-mail ou codinome + senha, emitindo token assinado HMAC-SHA256 persistido em `localStorage`.

---

## 5. Tela 1 — Salão Principal: Matchmaking & Convites (`LobbyView.tsx`)

* **Banner Superior:** *"Como você quer jogar hoje?"* acompanhado do contador em tempo real **`N operadores online`** (`GET /api/lobby/stats`).
* **Aba 1 — `Partida Aleatória (Matchmaking)` (`shuffle`):**
  * *Configuração da Fila (5 colunas):* Seleção entre **`Open-Source (Georgista)`** e **`Big Tech (Monopolista)`** + botão **`Buscar Partida Aleatória`** (`POST /api/matchmaking/join`).
  * *Lobby Squad Estilo Call of Duty (7 colunas):* Conecta via WebSocket à sala `SALA #MM-XXXX`, exibindo os 4 slots em tempo real (`VOCÊ • PRONTO`, `CONECTADO • PRONTO` e `Pareando jogador...` com ícone `radar`). Inicia automaticamente ao fechar 4 operadores, ou permite iniciar imediatamente a partir de 2 operadores (`Iniciar Agora`) e adicionar jogadores locais (`+ Jogador Local`).
* **Aba 2 — `Sala por Convite` (`vpn_key`):**
  * *Criar Nova Sala Privada:* Define nome da mesa, regime econômico e gera código exclusivo **`SENHORIO-AI-XXXX`** com botão `Copiar` e ação `Abrir Sala Privada`.
  * *Entrar com Código de Convite:* Aceita código `SENHORIO-AI-XXXX` ou URL completa da sala (`POST /api/matches/join-by-code`).
* **Faixa Inferior — `Mesas em Andamento & Recentes`:** Atalho rápido para reabrir salas ativas.

---

## 6. Tela 2 — Sincronização Inicial (`SyncView.tsx`)

Cartão elevado centralizado exibido durante a carga inicial da partida:
* Ícone `sync` pulsante + identificador `?match=<ID>`.
* Checklist em duas etapas com status dinâmico (`CARREGANDO`/`SINCRONIZANDO` $\rightarrow$ `OK`):
  1. **Catálogo Mestre do Tabuleiro** (`GET /api/board • 40 nós, 4 clusters, 12 cartas`).
  2. **Snapshot WebSocket** (`INITIAL_SNAPSHOT • Saldos, peões e livro-razão`).
* Rodapé de telemetria (`Heartbeat 18s • Auto-reconexão ativa • v3.0.0`).

---

## 7. Tela 3 — Mesa de Jogo Principal (`Board1906.tsx`, `CenterCore.tsx`, `ActionPanel.tsx`)

### 7.1. Tabuleiro 11×11 — Topologia IA & Rede
* **Orientação Anatômica das Barras de Grupo:**
  * *Lados Superior (`21–29`) e Inferior (`1–9`):* Barra colorida horizontal no topo (`h-2.5`), exibindo pontos brancos/âmbar para as benfeitorias construídas (`1–5`).
  * *Lado Esquerdo (`11–19`):* Barra colorida vertical na borda interna direita (`w-2.5`).
  * *Lado Direito (`31–39`):* Barra colorida vertical na borda interna esquerda (`w-2.5`).
* **Os 4 Cantos:**
  * **Casa 40 (Inferior Direito):** `Comece Aqui` / `Ponto Partida` (`language`) — `SALÁRIO $100+`.
  * **Casa 10 (Inferior Esquerdo):** Bipartido `HOTEL $10` (visitantes) e `Bloqueio` (`lock`, `Fiança $50`, detidos).
  * **Casa 20 (Superior Esquerdo):** Bipartido `PRAÇA WI-FI` (livre) e `Apoio Social` (`volunteer_activism`, `Abrigo Sem Taxa`).
  * **Casa 30 (Superior Direito):** `Proibido Invadir` / `Condomínio VIP` (`security`) — `VÁ P/ BLOQUEIO`.
* **Peões 3D SVG (`PawnPiece.tsx`) e Destaques:**
  * Casa do jogador da vez recebe fundo `bg-light-surface-variant` e anel `ring-2 ring-light-primary`.
  * Peão 3D com inicial em fonte `Outfit`, borda branca e animação `pawn-turn` no turno ativo.

### 7.1.1. Tabuleiro 3D (`Board3D.tsx`, `three/BoardScene.ts`)
* Modo padrão da mesa; o botão `Tabuleiro 2D` / `Tabuleiro 3D` do cabeçalho alterna e a escolha fica salva no navegador. Sem WebGL, cai no 2D.
* Dados rolam na praça central, a câmera segue o peão casa a casa e volta à vista geral. `Câmera livre` desliga o acompanhamento e `Ver tudo` reposiciona.
* Benfeitorias viram prédios (níveis 1 a 4) e uma torre (nível 5). A borda da casa mostra a cor do dono, hipotecas ficam em cinza e a pilha de moedas representa o Cofre Público.
* Celular em pé exibe `Deite o celular para jogar em 3D`, com opção de usar o 2D. Deitado, o tabuleiro fica fixo e o painel rola ao lado.

### 7.2. Miolo Central 9×9 (`CenterCore.tsx`)
* **4 Setores Produtivos Clicáveis:**
  * Inferior (`1–9`): **Economia Colaborativa (Livre)** — Salário `$40` • Taxa `$0`.
  * Esquerdo (`11–19`): **Entregas & Comércio** — Salário `$60` • Aluguel `$25` • Concessão `$150`.
  * Superior (`21–29`): **Serviços de Nuvem & 5G** — Salário `$80` • Aluguel `$50` • Concessão `$250`.
  * Direito (`31–39`): **Empresas de IA** — Salário `$100` • Aluguel `$75` • Concessão `$350`.
* **Painel Central Duplo:**
  * *Superior:* Selo do regime (`ECONOMIA ABERTA (GEORGISTA)` ou `BIG TECH (MONOPOLISTA)`), `RODADA #XX`, caixa **Baralho Sorte ou Azar**, resultado da última rolagem de dados e botão rápido **`Trabalhar Agora (+$XX)`**.
  * *Inferior (`TESOURO PÚBLICO`):* 5 medalhões monetários (`$1` a `$100`), mostradores **Cofre Público** e **Salário da Volta**, e os 3 marcos Georgistas (`1º 5G / 6G ($200)`, `2º Energia ($100)`, `3º Setores ($300)`).

### 7.3. Central de Comando Lateral (`ActionPanel.tsx`)
1. **Status da Sala & Perspectiva:** Selo `TEMPO REAL ATIVO`, fase traduzida, código de convite em salas `WAITING`, alertas de erro/vitória e seletor `Perspectiva de Controle` (aparece quando a conta tem mais de um peão na mesa) salvo em `sessionStorage`. Quem abre o link sem participar vê `Entrar nesta mesa` ou, com a partida em andamento, apenas assiste.
2. **Painel de Leilão Público (`AUCTION_IN_PROGRESS`):** O leilão abre em uma janela sobre o jogo para cada participante, com a propriedade, o maior lance, a contagem e os botões de lance e `Passar`. Ela some para quem passou; o ✕ a guarda em um botão `Voltar ao leilão`, e ela reabre se o lance do jogador for coberto. O painel lateral continua com Lances rápidos `+$5`, `+$10`, `Passar` ou valor customizado, para os peões da própria conta. Uma contagem mostra os 13 s para responder; no fim dela o servidor passa por quem não respondeu.
3. **Ações do Turno (`SUA_VEZ` / `AGUARDANDO`):** Botões contextuais para `Lançar Dados`, `Fiança ($50)`, `Habeas Corpus`, `Comprar Ativo`, `Abrir Leilão`, `Trabalhar`, `Adquirir Concessão`, `Operar $10 na Bolsa Cripto`, `Solicitar Apoio Social / Declarar Falência` e `Encerrar Turno`.
   * **Sair da partida:** `Desistir da partida` fica no fim do cartão de Participantes e pede confirmação; na sala de espera, o botão é `Sair da mesa` e, na fila, `Sair da fila`.
   * **Câmera 3D:** `Girar` e `Mover` escolhem o que o arraste faz; o botão direito faz o contrário e as setas do teclado também movem.
   * **Carta da propriedade:** clicar em qualquer propriedade do tabuleiro (2D ou 3D) abre a carta dela com o proprietário, o nível, a hipoteca e o aluguel atual, em qualquer turno e também para quem só assiste. Ao parar em algo à venda, quem decide vê uma carta com aluguéis, vantagens, desvantagens e os botões `Comprar` e `Abrir leilão`. Os textos ficam em `web/src/property.ts` e seguem as regras de cada modo: ao mudar aluguel ou tarifa no motor, atualize-os.
   * **Marca do dono (3D):** barra na cor do dono, na beirada da casa, com o nome dele em cima e na lateral.
   * **Fim da partida:** na vitória coletiva, uma foice e um martelo se cruzam no centro da tela e somem encolhendo (3 s; tocar pula). Em seguida, ou direto nos outros finais, uma janela mostra um card por jogador com o patrimônio aberto em dinheiro, propriedades, benfeitorias e setores. A conta fica em `web/src/netWorth.ts` e segue `CalculateNetWorth`: ao mudar uma, mude a outra. O painel tem um botão para reabri-la.
   * **Janelas móveis:** a carta, o leilão, o resultado e a ajuda se arrastam pelo cabeçalho (`web/src/useDraggable.ts`), sem sair da tela, e reabrem onde foram deixadas.
   * **Jogador virtual:** `+ Jogador Virtual` na fila e na sala de espera; o ✕ ao lado do nome remove antes do início.
   * **Encerramento automático:** quando o servidor informa `turn_idle`, uma contagem de 5 s encerra o turno. `Esperar` ou uma janela aberta adiam até 20 s (`IdleTurnTime`), quando o servidor encerra o turno mesmo com o jogador desconectado.
   * **Celular em pé (3D):** `Girar e usar tela cheia` maximiza e trava a tela deitada. No iPhone, que não permite isso a páginas, aparece a orientação de adicionar à Tela de Início.
   * **Ajuda:** o botão `Ajuda` do cabeçalho abre uma janela com o que fazer naquele momento da partida e as perguntas comuns sobre as regras do modo em jogo, com busca. Os textos ficam em `web/src/help.ts`: ao mudar uma regra no motor, atualize-os.
4. **Participantes:** Lista clicável (foca a casa do peão no tabuleiro) com posição `[XX]`, local atual, status, caixa e patrimônio líquido.
5. **Inspetor de Propriedade / Setor:** Exibe grupo, nome original de 1904/1906, grade `Aluguel Solo | Benfeitoria | Hipoteca 50%`, progressão `Nív. 1–5` e botões `+ Construir`, `Vender`, `Hipotecar` e `Resgatar Hipoteca`.
6. **Abas `Livro-Razão` e `Crônica`:** Auditoria contábil de partidas dobradas (`[T#] ORIGEM ➔ DESTINO`) e histórico descritivo em português dos eventos da partida.
