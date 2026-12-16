package realtime

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/marcos/ojogodosenhorio/internal/actor"
	"github.com/marcos/ojogodosenhorio/internal/domain/board"
	"github.com/marcos/ojogodosenhorio/internal/domain/engine"
	"github.com/marcos/ojogodosenhorio/internal/domain/ledger"
	"github.com/marcos/ojogodosenhorio/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin: func(_ *http.Request) bool {
		return true
	},
}

type Server struct {
	repo       repository.MatchRepository
	actors     *actor.Manager
	staticDir  string
	authSecret []byte
	mmMu       sync.Mutex
}

func NewServer(repo repository.MatchRepository, actors *actor.Manager, staticDir string) *Server {
	secret := os.Getenv("AUTH_SECRET")
	if secret == "" {
		// Sem chave configurada (desenvolvimento/testes): chave efêmera, as sessões caem a cada reinício.
		secret = rand.Text()
	}
	return &Server{
		repo:       repo,
		actors:     actors,
		staticDir:  staticDir,
		authSecret: []byte(secret),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/board", s.handleBoardCatalog)

	// Auth & Pre-registration (Tela 0)
	mux.HandleFunc("POST /api/auth/register", s.handleAuthRegister)
	mux.HandleFunc("POST /api/auth/login", s.handleAuthLogin)
	mux.HandleFunc("GET /api/auth/me", s.requireUser(s.handleAuthMe))

	// Lobby, Matchmaking & Invite Codes (Tela 1)
	mux.HandleFunc("GET /api/lobby/stats", s.handleLobbyStats)
	mux.HandleFunc("POST /api/matchmaking/join", s.requireUser(s.handleMatchmakingJoin))
	mux.HandleFunc("POST /api/matches/join-by-code", s.requireUser(s.handleJoinByCode))

	// Match Lifecycle & Realtime Gameplay (Tela 2 & Tela 3)
	mux.HandleFunc("GET /api/matches", s.handleListMatches)
	mux.HandleFunc("POST /api/matches", s.requireUser(s.handleCreateMatch))
	mux.HandleFunc("GET /api/matches/{id}", s.handleGetMatch)
	mux.HandleFunc("POST /api/matches/{id}/join", s.requireUser(s.handleJoinMatch))
	mux.HandleFunc("POST /api/matches/{id}/start", s.requireUser(s.handleStartMatch))
	mux.HandleFunc("POST /api/matches/{id}/bots", s.requireUser(s.handleAddBot))
	mux.HandleFunc("POST /api/matches/{id}/bots/{playerID}/remove", s.requireUser(s.handleRemoveBot))
	mux.HandleFunc("POST /api/matches/{id}/leave", s.requireUser(s.handleLeaveMatch))
	mux.HandleFunc("POST /api/matches/{id}/commands", s.requireUser(s.handlePostCommand))
	mux.HandleFunc("GET /api/matches/{id}/ledger", s.handleGetLedger)
	mux.HandleFunc("GET /api/matches/{id}/events", s.handleGetEvents)
	mux.HandleFunc("GET /ws/matches/{id}", s.handleWebSocket)

	if s.staticDir != "" {
		mux.Handle("/", s.spaHandler(s.staticDir))
	}

	return withCORS(mux)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

// ----------------------------------------------------------------------------
// Token Signing & Auth Endpoints
// ----------------------------------------------------------------------------

type tokenPayload struct {
	UserID string `json:"uid"`
	Exp    int64  `json:"exp"`
}

func (s *Server) signToken(userID string) string {
	p := tokenPayload{
		UserID: userID,
		Exp:    time.Now().Add(30 * 24 * time.Hour).Unix(),
	}
	raw, _ := json.Marshal(p)
	b64 := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, s.authSecret)
	mac.Write([]byte(b64))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return b64 + "." + sig
}

func (s *Server) verifyToken(token string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return "", fmt.Errorf("token inválido")
	}
	mac := hmac.New(sha256.New, s.authSecret)
	mac.Write([]byte(parts[0]))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(parts[1]), []byte(expectedSig)) {
		return "", fmt.Errorf("assinatura inválida")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", err
	}
	var p tokenPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", err
	}
	if time.Now().Unix() > p.Exp {
		return "", fmt.Errorf("sessão expirada")
	}
	return p.UserID, nil
}

func (s *Server) handleAuthRegister(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Handle    string `json:"handle"`
		Email     string `json:"email"`
		Password  string `json:"password"`
		PawnColor string `json:"pawn_color"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	handle := strings.TrimSpace(req.Handle)
	email := strings.TrimSpace(req.Email)
	if len(handle) < 2 {
		writeErr(w, http.StatusBadRequest, "o codinome deve ter pelo menos 2 caracteres")
		return
	}
	if !strings.Contains(email, "@") {
		writeErr(w, http.StatusBadRequest, "informe um e-mail válido")
		return
	}
	if len(req.Password) < 4 {
		writeErr(w, http.StatusBadRequest, "a senha deve ter pelo menos 4 caracteres")
		return
	}
	pawnColor := strings.TrimSpace(req.PawnColor)
	if pawnColor == "" {
		pawnColor = "#9B2F00"
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "falha ao processar credenciais")
		return
	}

	user := &repository.UserAccount{
		ID:           uuid.NewString(),
		Handle:       handle,
		Email:        email,
		PasswordHash: string(hash),
		PawnColor:    pawnColor,
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.repo.CreateUser(r.Context(), user); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"user":  user,
		"token": s.signToken(user.ID),
	})
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Identifier string `json:"identifier"`
		Password   string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	user, err := s.repo.GetUserByIdentifier(r.Context(), req.Identifier)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "codinome/e-mail ou senha incorretos")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		writeErr(w, http.StatusUnauthorized, "codinome/e-mail ou senha incorretos")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"user":  user,
		"token": s.signToken(user.ID),
	})
}

// authHandler is a handler that runs on behalf of an authenticated account.
type authHandler func(w http.ResponseWriter, r *http.Request, user *repository.UserAccount)

// requireUser rejects requests without a valid Bearer token and hands the account to next.
func (s *Server) requireUser(next authHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(strings.TrimSpace(r.Header.Get("Authorization")), "Bearer ")
		if token == "" {
			writeErr(w, http.StatusUnauthorized, "não autenticado")
			return
		}
		uid, err := s.verifyToken(token)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, err.Error())
			return
		}
		user, err := s.repo.GetUserByID(r.Context(), uid)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "usuário não encontrado")
			return
		}
		next(w, r, user)
	}
}

// writeActorErr maps ownership failures to 403 and any other rejected action to 400.
func writeActorErr(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, engine.ErrNotYourPlayer) || errors.Is(err, engine.ErrNotSeated) {
		status = http.StatusForbidden
	}
	writeErr(w, status, err.Error())
}

func (s *Server) handleAuthMe(w http.ResponseWriter, _ *http.Request, user *repository.UserAccount) {
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

// ----------------------------------------------------------------------------
// Lobby, Matchmaking & Invite Code Endpoints
// ----------------------------------------------------------------------------

func (s *Server) handleLobbyStats(w http.ResponseWriter, r *http.Request) {
	usersCount, _ := s.repo.CountUsers(r.Context())
	wsConns := s.actors.ActiveConnectionsCount()
	matches, _ := s.repo.ListMatches(r.Context())
	waitingRooms := 0
	activePlayers := 0
	for _, m := range matches {
		if m.Status == engine.StatusWaiting {
			waitingRooms++
		}
		if m.Status != engine.StatusFinished {
			activePlayers += m.PlayersCount
		}
	}
	online := wsConns
	if activePlayers > online {
		online = activePlayers
	}
	if online == 0 && usersCount > 0 {
		online = 1
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"online_operators":   online,
		"registered_players": usersCount,
		"waiting_rooms":      waitingRooms,
	})
}

func (s *Server) handleMatchmakingJoin(w http.ResponseWriter, r *http.Request, user *repository.UserAccount) {
	var req struct {
		GameMode      engine.GameMode `json:"game_mode"`
		TargetPlayers int             `json:"target_players"`
		PawnColor     string          `json:"pawn_color"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	if req.GameMode != engine.ModeAntiMonopolist && req.GameMode != engine.ModeMonopolist {
		req.GameMode = engine.ModeAntiMonopolist
	}
	if req.TargetPlayers < 2 || req.TargetPlayers > 6 {
		req.TargetPlayers = 4
	}

	s.mmMu.Lock()
	defer s.mmMu.Unlock()

	openRoom, err := s.repo.FindOpenMatchmakingRoom(r.Context(), req.GameMode)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	if openRoom == nil {
		code := engine.GenerateInviteCode("MM")
		roomName := "SALA #" + code
		match := engine.NewMatch(roomName, req.GameMode, nil)
		match.InviteCode = code
		match.IsPrivate = false
		match.MaxPlayers = req.TargetPlayers

		player, tx, err := match.AddPlayerForUser(user.ID, user.Handle, req.PawnColor)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		var initTxs []ledger.Transaction
		if tx.ID != "" {
			initTxs = append(initTxs, tx)
		}
		if err := s.repo.CreateMatch(r.Context(), match, initTxs); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"match":  match,
			"player": player,
		})
		return
	}

	// Join existing matchmaking room
	updatedMatch, player, err := s.actors.JoinMatch(r.Context(), openRoom.ID, user.ID, user.Handle, req.PawnColor)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	// Auto-start when target squad capacity is reached!
	target := updatedMatch.MaxPlayers
	if target < 2 {
		target = 4
	}
	if updatedMatch.Status == engine.StatusWaiting && len(updatedMatch.Players) >= target {
		if started, _, startErr := s.actors.StartMatch(r.Context(), updatedMatch.ID, user.ID); startErr == nil {
			updatedMatch = started
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"match":  updatedMatch,
		"player": player,
	})
}

func extractInviteToken(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if strings.Contains(trimmed, "://") || strings.Contains(trimmed, "?match=") || strings.Contains(trimmed, "?invite=") {
		if u, err := url.Parse(trimmed); err == nil {
			if m := u.Query().Get("match"); m != "" {
				return m
			}
			if inv := u.Query().Get("invite"); inv != "" {
				return inv
			}
		}
	}
	return strings.TrimPrefix(trimmed, "#")
}

func (s *Server) handleJoinByCode(w http.ResponseWriter, r *http.Request, user *repository.UserAccount) {
	var req struct {
		Code      string `json:"code"`
		PawnColor string `json:"pawn_color"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	token := extractInviteToken(req.Code)
	if token == "" {
		writeErr(w, http.StatusBadRequest, "informe um código de convite ou link válido")
		return
	}

	found, err := s.repo.GetMatchByInviteCode(r.Context(), token)
	if err != nil {
		writeErr(w, http.StatusNotFound, "sala não encontrada para o código informado")
		return
	}

	// Already a participant: just return to the table
	for _, existing := range found.Players {
		if existing.UserID == user.ID {
			writeJSON(w, http.StatusOK, map[string]any{
				"match":  found,
				"player": existing,
			})
			return
		}
	}
	if found.Status == engine.StatusWaiting {
		updated, player, joinErr := s.actors.JoinMatch(r.Context(), found.ID, user.ID, user.Handle, req.PawnColor)
		if joinErr != nil {
			writeErr(w, http.StatusBadRequest, joinErr.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"match":  updated,
			"player": player,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"match": found})
}

// ----------------------------------------------------------------------------
// Core Match & WebSocket Endpoints
// ----------------------------------------------------------------------------

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"service": "o-jogo-do-senhorio-server",
		"edition": "ia-e-rede",
		"version": "3.0.0",
	})
}

func (s *Server) handleBoardCatalog(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"nodes":         board.AllNodes(),
		"labor_sectors": board.AllLaborSectors(),
		"action_cards":  board.AllActionCards(),
		"parameters": map[string]any{
			"initial_player_balance":   board.InitialPlayerBalance.ToDollarsFloat(),
			"mother_earth_cycle_wage":  board.MotherEarthCycleWage.ToDollarsFloat(),
			"jail_bail_fee":            board.JailBailFee.ToDollarsFloat(),
			"speculation_ante":         board.SpeculationAnte.ToDollarsFloat(),
			"mortgage_rate_percent":    board.MortgageRatePercent,
			"unmortgage_interest":      board.UnmortgageInterestPercent,
			"improvement_multipliers":  board.ImprovementMultipliers,
			"collective_win_net_worth": board.CollectiveWinNetWorth.ToDollarsFloat(),
			"poorhouse_relief_aid":     board.PoorhouseReliefAid.ToDollarsFloat(),
			"mother_earth_wage_boost":  board.MotherEarthWageBoost.ToDollarsFloat(),
			"nationalize_railroads":    board.NationalizeRailroadsThreshold.ToDollarsFloat(),
			"nationalize_utilities":    board.NationalizeUtilitiesThreshold.ToDollarsFloat(),
			"nationalize_sectors":      board.NationalizeSectorsThreshold.ToDollarsFloat(),
		},
	})
}

func (s *Server) handleListMatches(w http.ResponseWriter, r *http.Request) {
	list, err := s.repo.ListMatches(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []repository.MatchSummary{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"matches": list})
}

type createMatchRequest struct {
	Name         string          `json:"name"`
	GameMode     engine.GameMode `json:"game_mode"`
	PlayerNames  []string        `json:"player_names,omitempty"`
	CreatorColor string          `json:"creator_color,omitempty"`
	InviteCode   string          `json:"invite_code,omitempty"`
	IsPrivate    bool            `json:"is_private,omitempty"`
	MaxPlayers   int             `json:"max_players,omitempty"`
	AutoStart    bool            `json:"auto_start,omitempty"`
}

func (s *Server) handleCreateMatch(w http.ResponseWriter, r *http.Request, user *repository.UserAccount) {
	var req createMatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	if req.GameMode != engine.ModeAntiMonopolist && req.GameMode != engine.ModeMonopolist {
		req.GameMode = engine.ModeAntiMonopolist
	}

	match := engine.NewMatch(req.Name, req.GameMode, nil)
	if strings.TrimSpace(req.InviteCode) != "" {
		match.InviteCode = strings.ToUpper(strings.TrimSpace(req.InviteCode))
	}
	match.IsPrivate = req.IsPrivate
	if req.MaxPlayers >= 2 && req.MaxPlayers <= 6 {
		match.MaxPlayers = req.MaxPlayers
	}

	var initTxs []ledger.Transaction
	for i, pName := range req.PlayerNames {
		trimmed := strings.TrimSpace(pName)
		if trimmed == "" {
			continue
		}
		color := ""
		if i == 0 && req.CreatorColor != "" {
			color = req.CreatorColor
		}
		_, tx, err := match.AddPlayerForUser(user.ID, trimmed, color)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if tx.ID != "" {
			initTxs = append(initTxs, tx)
		}
	}

	if err := s.repo.CreateMatch(r.Context(), match, initTxs); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	if req.AutoStart && len(match.Players) >= 2 {
		started, _, err := s.actors.StartMatch(r.Context(), match.ID, user.ID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		match = started
	}

	writeJSON(w, http.StatusCreated, map[string]any{"match": match})
}

func (s *Server) handleGetMatch(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	m, err := s.repo.GetMatch(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"match": m})
}

func (s *Server) handleJoinMatch(w http.ResponseWriter, r *http.Request, user *repository.UserAccount) {
	id := r.PathValue("id")
	var req struct {
		UserName  string `json:"user_name"`
		PawnColor string `json:"pawn_color"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.UserName) == "" {
		writeErr(w, http.StatusBadRequest, "informe user_name válido")
		return
	}
	m, player, err := s.actors.JoinMatch(r.Context(), id, user.ID, strings.TrimSpace(req.UserName), req.PawnColor)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"match":  m,
		"player": player,
	})
}

func (s *Server) handleStartMatch(w http.ResponseWriter, r *http.Request, user *repository.UserAccount) {
	id := r.PathValue("id")
	m, res, err := s.actors.StartMatch(r.Context(), id, user.ID)
	if err != nil {
		writeActorErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"match":  m,
		"events": res.Events,
	})
}

func (s *Server) handleAddBot(w http.ResponseWriter, r *http.Request, user *repository.UserAccount) {
	m, err := s.actors.AddBot(r.Context(), r.PathValue("id"), user.ID)
	if err != nil {
		writeActorErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"match": m})
}

func (s *Server) handleRemoveBot(w http.ResponseWriter, r *http.Request, user *repository.UserAccount) {
	m, err := s.actors.RemoveBot(r.Context(), r.PathValue("id"), user.ID, r.PathValue("playerID"))
	if err != nil {
		writeActorErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"match": m})
}

func (s *Server) handleLeaveMatch(w http.ResponseWriter, r *http.Request, user *repository.UserAccount) {
	m, err := s.actors.LeaveMatch(r.Context(), r.PathValue("id"), user.ID)
	if err != nil {
		writeActorErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"match": m})
}

func (s *Server) handlePostCommand(w http.ResponseWriter, r *http.Request, user *repository.UserAccount) {
	id := r.PathValue("id")
	var cmd engine.Command
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		writeErr(w, http.StatusBadRequest, "comando JSON inválido")
		return
	}
	m, res, err := s.actors.DispatchCommand(r.Context(), id, user.ID, cmd)
	if err != nil {
		writeActorErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"match":        m,
		"events":       res.Events,
		"transactions": res.Transactions,
	})
}

func (s *Server) handleGetLedger(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	txs, err := s.repo.ListLedgerTransactions(r.Context(), id, 300)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"transactions": txs})
}

func (s *Server) handleGetEvents(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	evs, err := s.repo.ListEvents(r.Context(), id, 300)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": evs})
}

func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	matchID := r.PathValue("id")
	initialMatch, err := s.repo.GetMatch(r.Context(), matchID)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}

	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("websocket upgrade failed: %v", err)
		return
	}
	defer conn.Close()

	conn.SetReadLimit(65536)
	_ = conn.SetReadDeadline(time.Now().Add(65 * time.Second))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(65 * time.Second))
		return nil
	})

	act := s.actors.GetActor(matchID)
	subCh := act.Subscribe()
	defer act.Unsubscribe(subCh)

	writeCh := make(chan any, 48)
	done := make(chan struct{})

	writeCh <- actor.BroadcastEnvelope{
		Kind:  "INITIAL_SNAPSHOT",
		Match: initialMatch,
	}

	go func() {
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case msg := <-writeCh:
				_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if err := conn.WriteJSON(msg); err != nil {
					return
				}
			case env, ok := <-subCh:
				if !ok {
					return
				}
				_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if err := conn.WriteJSON(env); err != nil {
					return
				}
			case <-ticker.C:
				_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
				if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
					return
				}
			}
		}
	}()

	// Anyone may watch; commands only work after an {"type":"AUTH","token":"..."} frame.
	// The token travels in a frame because browsers cannot set headers on a WebSocket
	// and a query string would end up in proxy logs.
	userID := ""

	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			close(done)
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(65 * time.Second))

		var probe struct {
			Type  string `json:"type"`
			Token string `json:"token"`
		}
		if err := json.Unmarshal(raw, &probe); err == nil && probe.Type == "PING" {
			select {
			case writeCh <- map[string]any{"kind": "PONG"}:
			default:
			}
			continue
		}
		if probe.Type == "AUTH" {
			uid, err := s.verifyToken(probe.Token)
			if err != nil {
				select {
				case writeCh <- map[string]any{"kind": "COMMAND_ERROR", "command": "AUTH", "error": err.Error()}:
				default:
				}
				continue
			}
			userID = uid
			continue
		}
		if userID == "" {
			select {
			case writeCh <- map[string]any{
				"kind":    "COMMAND_ERROR",
				"command": probe.Type,
				"error":   "entre na sua conta para jogar",
			}:
			default:
			}
			continue
		}

		var cmd engine.Command
		if err := json.Unmarshal(raw, &cmd); err != nil {
			select {
			case writeCh <- map[string]any{
				"kind":  "COMMAND_ERROR",
				"error": "formato de comando inválido",
			}:
			default:
			}
			continue
		}
		if _, _, err := s.actors.DispatchCommand(r.Context(), matchID, userID, cmd); err != nil {
			select {
			case writeCh <- map[string]any{
				"kind":    "COMMAND_ERROR",
				"command": cmd.Type,
				"error":   err.Error(),
			}:
			default:
			}
		}
	}
}

func (s *Server) spaHandler(staticDir string) http.Handler {
	fs := http.FileServer(http.Dir(staticDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cleanPath := filepath.Clean(r.URL.Path)
		fullPath := filepath.Join(staticDir, cleanPath)
		if info, err := os.Stat(fullPath); err == nil && !info.IsDir() {
			fs.ServeHTTP(w, r)
			return
		}
		indexFile := filepath.Join(staticDir, "index.html")
		if _, err := os.Stat(indexFile); err == nil {
			http.ServeFile(w, r, indexFile)
			return
		}
		http.NotFound(w, r)
	})
}
