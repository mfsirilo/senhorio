# O Jogo do Senhorio (*The Landlord's Game* — 1904/1906)

Adaptação completa em Português Brasileiro do jogo econômico original concebido por **Elizabeth Magie** (Patente US 748,626 de 1904 / Edição *Economic Game Co.* de 1906), implementada como um **Servidor de Regras Autoritativo em Go**, persistência transacional ACID e livro-razão de partidas dobradas em **PostgreSQL**, e **Tabuleiro Web Interativo** fiel à estética tipográfica de 1906.

---

## Destaques do Sistema

* **Dualidade de Regras (`GAME_MODE`):**
  * **Modo Antimonopolista / Georgista (`ANTI_MONOPOLIST`):** A renda da terra vai integralmente ao **Tesouro Público**, enquanto o proprietário retém 100% do rendimento das benfeitorias construídas. Acumulando fundos, o Tesouro estatiza **Ferrovias (`$200`)**, **Iluminação a Gás (`$100`)** e **Setores Naturais (`$300`, elevando o salário da Terra Mãe em `+$20`)**. Jogadores insolventes são acolhidos na **Casa dos Pobres** e a vitória é coletiva quando todos atingem **`$1.000`** de patrimônio líquido.
  * **Modo Monopolista (`MONOPOLIST`):** Monopólios de grupo dobram o aluguel base em favor do senhorio privado; a insolvência resulta em **falência (`BANKRUPT`)** e vence o último sobrevivente solvente.
* **4 Setores Internos de Trabalho Natural:** *Terras Madeireiras* (terra livre), *Terras Agrícolas*, *Minas de Carvão* e *Campos de Petróleo*.
* **Livro-Razão de Partidas Dobradas (`ledger_transactions`):** Toda movimentação financeira registra conta de origem (`BANK`, `PUBLIC_TREASURY`, `PLAYER`), conta de destino, valor exato em centavos/`NUMERIC(12,2)` e trilha de auditoria.
* **Concorrência Segura:** Goroutine/Actor dedicado por `match_id` em memória aliado a transações `SELECT ... FOR UPDATE` no PostgreSQL.

---

## Como Executar

### Opção 1: Docker Compose / Podman Compose (PostgreSQL + Backend Go + Web UI)

```bash
# Usando Makefile (detecta automaticamente docker compose ou podman-compose)
make up

# Ou diretamente:
podman-compose up --build -d
# ou: docker compose up --build -d
```

Acesse em seguida: **`http://localhost:8080`**

### Opção 2: Testes Automatizados do Motor de Regras

```bash
make test
```

---

## Estrutura de Diretórios

* `docs/ESPECIFICACAO_V3.md` — Especificação consolidada de produto, tabuleiro e arquitetura.
* `migrations/001_init_schema.sql` — DDL completo das 9 tabelas relacionais PostgreSQL.
* `internal/domain/board` — Catálogo imutável das 40 casas, 4 setores de trabalho e 12 cartas *Sorte ou Revés*.
* `internal/domain/ledger` — Motor contábil de partidas dobradas.
* `internal/domain/engine` — Máquina de estados de turno e estratégias `AntiMonopolistStrategy` / `MonopolistStrategy`.
* `internal/actor` — Exclusão mútua por partida e fan-out de eventos em tempo real.
* `internal/repository/postgres` & `memory` — Repositórios transacionais (`pgx/v5` e em memória).
* `internal/transport/realtime` — API REST e servidor WebSocket (`/ws/matches/{id}`).
* `web/` — Aplicação React + TypeScript + Vite com o tabuleiro editorial de 1906.
