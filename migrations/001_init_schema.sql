-- =============================================================================
-- O Jogo do Senhorio (The Landlord's Game - 1904/1906)
-- Schema Relacional PostgreSQL (v3.0)
-- =============================================================================

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- 1. Partidas (matches)
CREATE TABLE IF NOT EXISTS matches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(120) NOT NULL DEFAULT 'Mesa de Jogo',
    game_mode VARCHAR(32) NOT NULL CHECK (game_mode IN ('ANTI_MONOPOLIST', 'MONOPOLIST')),
    status VARCHAR(32) NOT NULL DEFAULT 'WAITING' CHECK (status IN ('WAITING', 'IN_PROGRESS', 'FINISHED')),
    turn_phase VARCHAR(32) NOT NULL DEFAULT 'AWAITING_ROLL' CHECK (turn_phase IN (
        'AWAITING_ROLL',
        'RESOLVING_MOVEMENT',
        'AWAITING_DECISION',
        'AUCTION_IN_PROGRESS',
        'DEBT_RESOLUTION',
        'MANAGEMENT_PHASE',
        'END_OF_ROUND_HOOKS',
        'GAME_OVER'
    )),
    current_turn INTEGER NOT NULL DEFAULT 1 CHECK (current_turn >= 1),
    current_player_order INTEGER NOT NULL DEFAULT 1 CHECK (current_player_order >= 1),
    mother_earth_wage NUMERIC(12,2) NOT NULL DEFAULT 100.00 CHECK (mother_earth_wage >= 0),
    pending_asset_target VARCHAR(64) NULL,
    worked_this_turn BOOLEAN NOT NULL DEFAULT FALSE,
    speculated_this_turn BOOLEAN NOT NULL DEFAULT FALSE,
    rolled_doubles_extra BOOLEAN NOT NULL DEFAULT FALSE,
    deck_order JSONB NOT NULL DEFAULT '[]'::jsonb,
    deck_cursor INTEGER NOT NULL DEFAULT 0,
    winner_summary TEXT NULL,
    invite_code VARCHAR(32) NULL,
    is_private BOOLEAN NOT NULL DEFAULT FALSE,
    max_players INTEGER NOT NULL DEFAULT 4,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Migração incremental segura para bancos já existentes
ALTER TABLE matches ADD COLUMN IF NOT EXISTS invite_code VARCHAR(32) NULL;
ALTER TABLE matches ADD COLUMN IF NOT EXISTS is_private BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE matches ADD COLUMN IF NOT EXISTS max_players INTEGER NOT NULL DEFAULT 4;
CREATE UNIQUE INDEX IF NOT EXISTS idx_matches_invite_code ON matches(invite_code) WHERE invite_code IS NOT NULL;

-- 0. Contas de Jogadores / Pré-cadastro (users)
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    handle VARCHAR(60) NOT NULL,
    email VARCHAR(160) NOT NULL,
    password_hash TEXT NOT NULL,
    pawn_color VARCHAR(16) NOT NULL DEFAULT '#9B2F00',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_handle_lower ON users (LOWER(handle));
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email_lower ON users (LOWER(email));

-- 2. Tesouro Público (public_treasuries)
CREATE TABLE IF NOT EXISTS public_treasuries (
    match_id UUID PRIMARY KEY REFERENCES matches(id) ON DELETE CASCADE,
    fund_balance NUMERIC(12,2) NOT NULL DEFAULT 0.00 CHECK (fund_balance >= 0),
    railroads_nationalized BOOLEAN NOT NULL DEFAULT FALSE,
    utilities_nationalized BOOLEAN NOT NULL DEFAULT FALSE,
    sectors_nationalized BOOLEAN NOT NULL DEFAULT FALSE,
    total_dividends_paid NUMERIC(12,2) NOT NULL DEFAULT 0.00 CHECK (total_dividends_paid >= 0)
);

-- 3. Jogadores na Partida (match_players)
CREATE TABLE IF NOT EXISTS match_players (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    match_id UUID NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    user_name VARCHAR(80) NOT NULL,
    color VARCHAR(16) NOT NULL DEFAULT '#8B261D',
    turn_order INTEGER NOT NULL CHECK (turn_order >= 1),
    balance NUMERIC(12,2) NOT NULL DEFAULT 100.00,
    position INTEGER NOT NULL DEFAULT 40 CHECK (position BETWEEN 1 AND 40),
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'IN_JAIL', 'IN_POORHOUSE', 'BANKRUPT', 'RESIGNED')),
    jail_turns INTEGER NOT NULL DEFAULT 0 CHECK (jail_turns >= 0),
    consecutive_doubles INTEGER NOT NULL DEFAULT 0 CHECK (consecutive_doubles >= 0),
    skip_next_turn BOOLEAN NOT NULL DEFAULT FALSE,
    UNIQUE (match_id, turn_order)
);

-- Bancos criados antes da desistência têm a restrição sem 'RESIGNED'
ALTER TABLE match_players DROP CONSTRAINT IF EXISTS match_players_status_check;
ALTER TABLE match_players ADD CONSTRAINT match_players_status_check
    CHECK (status IN ('ACTIVE', 'IN_JAIL', 'IN_POORHOUSE', 'BANKRUPT', 'RESIGNED'));

-- Conta que controla o peão (NULL apenas em partidas anteriores a esta coluna)
ALTER TABLE match_players ADD COLUMN IF NOT EXISTS user_id UUID NULL REFERENCES users(id) ON DELETE SET NULL;

-- Jogador virtual: não tem conta e é movido pelo servidor
ALTER TABLE match_players ADD COLUMN IF NOT EXISTS is_bot BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS idx_match_players_match ON match_players(match_id);

-- 4. Ativos Perimetrais do Tabuleiro (match_assets)
CREATE TABLE IF NOT EXISTS match_assets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    match_id UUID NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    board_index INTEGER NOT NULL CHECK (board_index BETWEEN 1 AND 40),
    asset_type VARCHAR(32) NOT NULL CHECK (asset_type IN ('LAND_LOT', 'RAILROAD', 'UTILITY', 'SPECULATION')),
    owner_player_id UUID NULL REFERENCES match_players(id) ON DELETE SET NULL,
    improvements_count INTEGER NOT NULL DEFAULT 0 CHECK (improvements_count BETWEEN 0 AND 5),
    is_mortgaged BOOLEAN NOT NULL DEFAULT FALSE,
    is_publicly_owned BOOLEAN NOT NULL DEFAULT FALSE,
    UNIQUE (match_id, board_index)
);

CREATE INDEX IF NOT EXISTS idx_match_assets_match ON match_assets(match_id);

-- 5. Setores Internos de Trabalho (match_labor_sectors)
CREATE TABLE IF NOT EXISTS match_labor_sectors (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    match_id UUID NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    sector_id VARCHAR(32) NOT NULL CHECK (sector_id IN (
        'SECTOR_TIMBERLAND',
        'SECTOR_FARMLANDS',
        'SECTOR_COAL_MINES',
        'SECTOR_OIL_FIELDS'
    )),
    owner_player_id UUID NULL REFERENCES match_players(id) ON DELETE SET NULL,
    is_nationalized BOOLEAN NOT NULL DEFAULT FALSE,
    total_workers_served INTEGER NOT NULL DEFAULT 0 CHECK (total_workers_served >= 0),
    UNIQUE (match_id, sector_id)
);

CREATE INDEX IF NOT EXISTS idx_match_sectors_match ON match_labor_sectors(match_id);

-- 6. Inventário de Jogadores (player_inventory)
CREATE TABLE IF NOT EXISTS player_inventory (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    player_id UUID NOT NULL REFERENCES match_players(id) ON DELETE CASCADE,
    item_type VARCHAR(64) NOT NULL,
    acquired_at_turn INTEGER NOT NULL DEFAULT 1
);

CREATE INDEX IF NOT EXISTS idx_player_inventory_player ON player_inventory(player_id);

-- 7. Leilões Ativos (active_auctions)
-- Nota: asset_id referencia match_assets(id) ou setor comprável via target_key
CREATE TABLE IF NOT EXISTS active_auctions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    match_id UUID NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    asset_id UUID NULL REFERENCES match_assets(id) ON DELETE CASCADE,
    sector_ref VARCHAR(32) NULL,
    highest_bid NUMERIC(12,2) NOT NULL DEFAULT 0.00 CHECK (highest_bid >= 0),
    highest_bidder_id UUID NULL REFERENCES match_players(id) ON DELETE SET NULL,
    passed_player_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    expires_at TIMESTAMPTZ NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'CLOSED', 'CANCELLED'))
);

CREATE INDEX IF NOT EXISTS idx_active_auctions_match ON active_auctions(match_id, status);

-- 8. Livro-Razão de Partidas Dobradas (ledger_transactions)
CREATE TABLE IF NOT EXISTS ledger_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    match_id UUID NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    turn_number INTEGER NOT NULL,
    source_type VARCHAR(32) NOT NULL CHECK (source_type IN ('BANK', 'PUBLIC_TREASURY', 'PLAYER')),
    source_id VARCHAR(64) NOT NULL,
    dest_type VARCHAR(32) NOT NULL CHECK (dest_type IN ('BANK', 'PUBLIC_TREASURY', 'PLAYER')),
    dest_id VARCHAR(64) NOT NULL,
    amount NUMERIC(12,2) NOT NULL CHECK (amount >= 0),
    tx_type VARCHAR(64) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ledger_match_turn ON ledger_transactions(match_id, turn_number, created_at);

-- 9. Log Sequencial de Eventos de Partida (match_events_log)
CREATE TABLE IF NOT EXISTS match_events_log (
    sequence_id BIGSERIAL PRIMARY KEY,
    match_id UUID NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    event_type VARCHAR(64) NOT NULL,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_events_match_seq ON match_events_log(match_id, sequence_id);
