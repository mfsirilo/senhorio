# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## O projeto

O Jogo do Senhorio: adaptação em pt-BR do *The Landlord's Game* (Elizabeth Magie, 1904/1906). Servidor de regras autoritativo em Go, PostgreSQL e tabuleiro web em React. Interface, mensagens de erro, descrições do livro-razão e documentação são em português; identificadores do código, em inglês.

## Comandos

O `make test` usa o Go local ou, sem ele, um container.

```bash
go test -count=1 ./...
go test -count=1 -v ./internal/domain/engine -run TestAuction_Mortgage_And_Speculation   # um único teste

# Teste de integração com PostgreSQL (banco descartável)
docker run -d --rm --name pg-teste -e POSTGRES_PASSWORD=t -p 127.0.0.1:55432:5432 postgres:17-alpine
TEST_DATABASE_URL='postgres://postgres:t@127.0.0.1:55432/postgres?sslmode=disable' go test -count=1 ./internal/repository/postgres

# Frontend: checagem de tipos + build (não há lint nem testes no web/)
cd web && npm ci && npm run build

# Desenvolvimento: backend em memória na 8080, Vite na 5173 com proxy de /api e /ws
go run ./cmd/server
cd web && npm run dev
```

- Sem `DATABASE_URL`, o servidor usa o repositório em memória (nada persiste).
- O teste de `internal/repository/postgres` é **pulado** sem `TEST_DATABASE_URL`, então um `ok` nesse pacote não prova nada sobre o SQL. Ele aplica a migration e deixa dados gravados: nunca aponte para produção.

## Ambientes

- `compose.dev.yml` (`make up`): stack completa de desenvolvimento em `localhost:18080`.
- `docker-compose.yml`: só o banco de produção, com a senha no `.env`. É o que `docker compose` usa sem `-f`.
- Deploy e infraestrutura ficam em `CLAUDE.local.md`, fora do git. **O repositório é público**: não inclua IPs, caminhos de servidor nem segredos em nada versionado.

## Arquitetura

### Caminho de um comando

Cliente (WebSocket `/ws/matches/{id}`, com fallback `POST /api/matches/{id}/commands`) → `realtime.Server` → `actor.Manager` → `MatchActor` (uma goroutine por partida, serializa tudo) → `repo.UpdateMatchAtomic` (carrega com `SELECT ... FOR UPDATE`, executa a função, salva e faz commit) → `engine.Execute` → broadcast `STATE_UPDATE` com o estado **completo** da partida e os eventos.

- Toda mutação de partida já criada passa pelo ator. Gravar direto no repositório não notifica os clientes.
- Atores e assinantes vivem na memória do processo: com mais de uma réplica, jogadores em pods diferentes não receberiam as atualizações uns dos outros.
- O motor altera `MatchState` no lugar e pode falhar no meio; quem garante a atomicidade é o repositório, que descarta o estado em caso de erro.

### Regras do jogo (`internal/domain`)

- `engine.Execute` despacha os comandos e, depois de cada um, trata dívida/insolvência, vitória e `Version`. Comandos de leilão são exceção: qualquer jogador ativo pode enviar, e `handleAuctionCommand` retorna antes desse pós-processamento.
- O que difere entre os modos fica em `RuleStrategy` (`strategy.go`): aluguel, trabalho nos setores, insolvência, fim de rodada e vitória. Alguns desvios pequenos ainda checam `GameMode` em `engine.go` (ex.: `necessityRecipient`).
- Todo dinheiro se move por `ledger.Bookkeeper.RecordTransfer`, que altera os saldos **e** gera o lançamento. Nunca some ou subtraia de `Balance` ou `FundBalance` diretamente. O saldo do jogador pode ficar negativo (dispara `DEBT_RESOLUTION`); o do Tesouro, não.
- `board.Money` é inteiro em **centavos** (`25_00` = $25). Campos `*_dollars` são espelhos para o JSON, recalculados por `SyncDerivedFields`. Exceção: `parameters` em `GET /api/board` vai em dólares.
- Posições vão de 1 a 40, e a casa 40 é a partida: sair dela não completa volta; chegar ou passar por ela paga o salário.
- Nos testes, os dados são injetados via `DiceRoller` (veja `queuedDice` em `engine_test.go`).

### Persistência

- `repository.MatchRepository` tem duas implementações, `postgres` e `memory`; mudanças na interface precisam ser feitas nas duas.
- `MatchState` é distribuído em várias tabelas. Um campo novo exige coluna na migration, `CreateMatch`, `loadMatchTx` e `saveMatchTx` no Postgres. O repositório em memória não acusa o esquecimento.
- Há um único arquivo de migration, reexecutado **a cada inicialização**. Ele precisa continuar idempotente: para bancos existentes, use `ALTER TABLE ... ADD COLUMN IF NOT EXISTS`. Fases, status, setores e tipos de ativo têm `CHECK`, então um valor novo exige recriar a constraint.

### Frontend (`web/src`)

- Sem roteador nem biblioteca de estado: `App.tsx` escolhe a tela (login, salão, sincronização, mesa) a partir da sessão e de `?match=<id>` na URL.
- `useMatchSocket` concentra o tempo real: reconexão, polling enquanto desconectado e fallback HTTP. O cliente não calcula regras; só exibe o estado recebido.
- A mesa tem dois tabuleiros intercambiáveis: `Board1906` (2D) e `Board3D` (Three.js, carregado sob demanda; padrão). A cena 3D fica fora do React, em `three/BoardScene.ts`: recebe o estado em `update()`, enfileira as animações e só desenha quando algo muda. Se há um lançamento mais novo na fila, ela pula a animação em vez de atrasar.
- Em celular, o 3D exige a tela deitada (regras `.match-3d` em `theme.css`).
- `types.ts` espelha à mão os structs Go: altere os dois lados juntos.
- Cores, fontes e espaçamentos são tokens em `tailwind.config.js` e `styles/theme.css`.

### Identidade e autorização

- Toda rota que altera estado passa por `requireUser` (token HMAC no `Authorization`). Leitura e WebSocket são abertos para quem assiste; comandos no WebSocket exigem antes um frame `{"type":"AUTH","token":...}`.
- Cada peão tem dono (`Player.UserID`). A posse é checada em `actor.Manager`, dentro da função serializada, e não no motor: o motor só recebe comandos já autorizados.
- Uma conta pode ter vários peões na mesa (jogadores locais). Por isso a checagem é por peão, não por "o jogador da conta". No frontend, `resolveActingPlayer` (`session.ts`) escolhe qual deles está em uso.
- O servidor se recusa a iniciar com `DATABASE_URL` e sem `AUTH_SECRET`. Trocar a chave derruba todas as sessões.

## Documentação

- `docs/DESCRITIVO_TELAS_E_INTERFACE.md`: telas e design. `docs/ESPECIFICACAO_V3.md`: regras, economia e catálogo.
- Os textos vigentes do jogo estão em `internal/domain/board/catalog.go`; as tabelas da seção 3 da especificação são cópia dele. O tema atual é "IA & Rede", mas identificadores internos seguem os nomes de 1906 (`SECTOR_COAL_MINES` é "Serviços de Nuvem & 5G").
