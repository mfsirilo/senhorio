package realtime_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/marcos/ojogodosenhorio/internal/actor"
	"github.com/marcos/ojogodosenhorio/internal/domain/engine"
	"github.com/marcos/ojogodosenhorio/internal/repository/memory"
	"github.com/marcos/ojogodosenhorio/internal/transport/realtime"
)

// registerUser creates an account and returns its session token.
func registerUser(t *testing.T, baseURL, handle string) string {
	t.Helper()
	var out struct {
		Token string `json:"token"`
	}
	status := postJSON(t, baseURL+"/api/auth/register", "", map[string]any{
		"handle": handle, "email": handle + "@example.org", "password": "senha-teste",
	}, &out)
	if status != http.StatusCreated || out.Token == "" {
		t.Fatalf("register %s: status=%d", handle, status)
	}
	return out.Token
}

// postJSON posts body with an optional session token, decodes the response into out and returns the status.
func postJSON(t *testing.T, url, token string, body any, out any) int {
	t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", url, bytes.NewReader(raw))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	defer resp.Body.Close()
	if out != nil {
		_ = json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

func wsAuth(t *testing.T, c *websocket.Conn, token string) {
	t.Helper()
	if err := c.WriteJSON(map[string]string{"type": "AUTH", "token": token}); err != nil {
		t.Fatalf("ws auth: %v", err)
	}
}

func TestHTTPAndWebSocketRealtimeFlow(t *testing.T) {
	store := memory.NewStore()
	eng := engine.NewEngine(nil)
	mgr := actor.NewManager(store, eng)
	srv := realtime.NewServer(store, mgr, "")

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Create match with 2 players and auto_start
	token := registerUser(t, ts.URL, "Dona_da_Mesa")
	createBody := map[string]any{
		"name":         "Partida Realtime WS",
		"game_mode":    "ANTI_MONOPOLIST",
		"player_names": []string{"Lizzie", "George"},
		"auto_start":   true,
	}
	var createOut struct {
		Match engine.MatchState `json:"match"`
	}
	if status := postJSON(t, ts.URL+"/api/matches", token, createBody, &createOut); status != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d", status)
	}
	matchID := createOut.Match.ID
	p1ID := createOut.Match.Players[0].ID

	// 2. Connect WebSocket
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/matches/" + matchID
	wsConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	defer wsConn.Close()

	// Read INITIAL_SNAPSHOT
	_ = wsConn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var initEnv actor.BroadcastEnvelope
	if err := wsConn.ReadJSON(&initEnv); err != nil {
		t.Fatalf("read initial snapshot: %v", err)
	}
	if initEnv.Kind != "INITIAL_SNAPSHOT" || initEnv.Match.ID != matchID {
		t.Fatalf("unexpected initial snapshot: %+v", initEnv)
	}

	// 3. Send CMD_ROLL_DICE over WebSocket
	wsAuth(t, wsConn, token)
	if err := wsConn.WriteJSON(engine.Command{
		Type:     engine.CmdRollDice,
		PlayerID: p1ID,
	}); err != nil {
		t.Fatalf("write CMD_ROLL_DICE: %v", err)
	}

	_ = wsConn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var updateEnv actor.BroadcastEnvelope
	if err := wsConn.ReadJSON(&updateEnv); err != nil {
		t.Fatalf("read STATE_UPDATE: %v", err)
	}
	if updateEnv.Kind != "STATE_UPDATE" || len(updateEnv.Events) == 0 {
		t.Fatalf("expected STATE_UPDATE with events, got %+v", updateEnv)
	}
	if updateEnv.Events[0].Type != engine.EvtDiceRolled {
		t.Fatalf("expected first event EVT_DICE_ROLLED, got %s", updateEnv.Events[0].Type)
	}
}

func TestMultiBrowserBroadcastAndReconnect(t *testing.T) {
	store := memory.NewStore()
	eng := engine.NewEngine(nil)
	mgr := actor.NewManager(store, eng)
	srv := realtime.NewServer(store, mgr, "")

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	token := registerUser(t, ts.URL, "Dona_da_Mesa")
	createBody := map[string]any{
		"name":         "Multi-Browser Sync",
		"game_mode":    "ANTI_MONOPOLIST",
		"player_names": []string{"Elizabeth", "Henry", "Josué"},
		"auto_start":   true,
	}
	var out struct {
		Match engine.MatchState `json:"match"`
	}
	if status := postJSON(t, ts.URL+"/api/matches", token, createBody, &out); status != http.StatusCreated {
		t.Fatalf("create match: %d", status)
	}
	matchID := out.Match.ID
	p1ID := out.Match.Players[0].ID

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/matches/" + matchID

	// Connect 3 simultaneous browser tabs
	var tabs []*websocket.Conn
	for i := 0; i < 3; i++ {
		c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("tab %d dial: %v", i, err)
		}
		defer c.Close()
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		var snap actor.BroadcastEnvelope
		if err := c.ReadJSON(&snap); err != nil || snap.Kind != "INITIAL_SNAPSHOT" {
			t.Fatalf("tab %d initial snapshot failed: %v", i, err)
		}
		tabs = append(tabs, c)
	}

	// Tab 0 sends CMD_ROLL_DICE -> ALL 3 tabs must receive STATE_UPDATE in real time!
	wsAuth(t, tabs[0], token)
	if err := tabs[0].WriteJSON(engine.Command{Type: engine.CmdRollDice, PlayerID: p1ID}); err != nil {
		t.Fatalf("tab 0 write: %v", err)
	}

	var latestVersion int64
	for i, c := range tabs {
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		var upd actor.BroadcastEnvelope
		if err := c.ReadJSON(&upd); err != nil {
			t.Fatalf("tab %d did not receive real-time broadcast: %v", i, err)
		}
		if upd.Kind != "STATE_UPDATE" || upd.Match == nil {
			t.Fatalf("tab %d unexpected payload: %+v", i, upd)
		}
		latestVersion = upd.Match.Version
	}

	// Simulate Tab 2 disconnecting and reconnecting -> must get latest version immediately!
	_ = tabs[2].Close()
	reconn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("reconnect dial: %v", err)
	}
	defer reconn.Close()
	_ = reconn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var reconnSnap actor.BroadcastEnvelope
	if err := reconn.ReadJSON(&reconnSnap); err != nil {
		t.Fatalf("reconnect snapshot: %v", err)
	}
	if reconnSnap.Match.Version != latestVersion {
		t.Fatalf("reconnected tab got stale version %d, want %d", reconnSnap.Match.Version, latestVersion)
	}
}

func TestAuth_Matchmaking_And_InviteCode(t *testing.T) {
	store := memory.NewStore()
	eng := engine.NewEngine(nil)
	mgr := actor.NewManager(store, eng)
	srv := realtime.NewServer(store, mgr, "")

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Pre-register Ada_Lovelace
	regBody, _ := json.Marshal(map[string]any{
		"handle":     "Ada_Lovelace",
		"email":      "ada@opencommons.org",
		"password":   "analitico1843",
		"pawn_color": "#9B2F00",
	})
	regResp, err := http.Post(ts.URL+"/api/auth/register", "application/json", bytes.NewReader(regBody))
	if err != nil || regResp.StatusCode != http.StatusCreated {
		t.Fatalf("register failed: status=%v err=%v", regResp.StatusCode, err)
	}
	var authOut struct {
		Token string `json:"token"`
		User  struct {
			Handle string `json:"handle"`
		} `json:"user"`
	}
	_ = json.NewDecoder(regResp.Body).Decode(&authOut)
	regResp.Body.Close()
	if authOut.Token == "" || authOut.User.Handle != "Ada_Lovelace" {
		t.Fatalf("unexpected auth response: %+v", authOut)
	}

	// 2. Verify /api/auth/me
	meReq, _ := http.NewRequest("GET", ts.URL+"/api/auth/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+authOut.Token)
	meResp, err := http.DefaultClient.Do(meReq)
	if err != nil || meResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/auth/me failed: %v", err)
	}
	meResp.Body.Close()

	alan := registerUser(t, ts.URL, "Alan_Turing")
	grace := registerUser(t, ts.URL, "Grace_Hopper")

	type matchOut struct {
		Match engine.MatchState `json:"match"`
	}

	// 3. Matchmaking queue with target_players=2 -> 1st creates WAITING, 2nd joins & auto-starts!
	queue := map[string]any{"game_mode": "ANTI_MONOPOLIST", "target_players": 2}
	var mm1, mm2 matchOut
	postJSON(t, ts.URL+"/api/matchmaking/join", authOut.Token, queue, &mm1)
	if mm1.Match.Status != engine.StatusWaiting || len(mm1.Match.Players) != 1 {
		t.Fatalf("expected 1 player WAITING in matchmaking, got %+v", mm1.Match)
	}
	postJSON(t, ts.URL+"/api/matchmaking/join", alan, queue, &mm2)
	if mm2.Match.ID != mm1.Match.ID || mm2.Match.Status != engine.StatusInProgress {
		t.Fatalf("expected same matchmaking room to auto-start on 2nd player, got %+v", mm2.Match)
	}
	if mm2.Match.Players[1].UserName != "Alan_Turing" {
		t.Fatalf("seat must use the account handle, got %q", mm2.Match.Players[1].UserName)
	}

	// 4. Private room by Invite Code
	postJSON(t, ts.URL+"/api/matches", authOut.Token, map[string]any{
		"name":         "Squad Lab IA",
		"game_mode":    "MONOPOLIST",
		"invite_code":  "SENHORIO-AI-9482",
		"is_private":   true,
		"player_names": []string{"Ada_Lovelace"},
	}, nil)
	var jc matchOut
	status := postJSON(t, ts.URL+"/api/matches/join-by-code", grace, map[string]any{"code": "SENHORIO-AI-9482"}, &jc)
	if status != http.StatusOK || len(jc.Match.Players) != 2 {
		t.Fatalf("join-by-code: status=%d players=%d", status, len(jc.Match.Players))
	}
}

func TestOnlySeatOwnerCanPlay(t *testing.T) {
	store := memory.NewStore()
	mgr := actor.NewManager(store, engine.NewEngine(nil))
	ts := httptest.NewServer(realtime.NewServer(store, mgr, "").Handler())
	defer ts.Close()

	ada := registerUser(t, ts.URL, "Ada")
	bob := registerUser(t, ts.URL, "Bob")
	eve := registerUser(t, ts.URL, "Eve")

	var out struct {
		Match engine.MatchState `json:"match"`
	}
	create := map[string]any{"name": "Mesa", "game_mode": "ANTI_MONOPOLIST", "player_names": []string{"Ada", "Convidada"}}
	if got := postJSON(t, ts.URL+"/api/matches", "", create, nil); got != http.StatusUnauthorized {
		t.Fatalf("create without session: got %d, want 401", got)
	}
	postJSON(t, ts.URL+"/api/matches", ada, create, &out)
	base := ts.URL + "/api/matches/" + out.Match.ID
	adaSeat, guestSeat := out.Match.Players[0].ID, out.Match.Players[1].ID

	// The name of a seat is not enough to take it over
	if got := postJSON(t, base+"/join", eve, map[string]any{"user_name": "ada"}, nil); got != http.StatusBadRequest {
		t.Fatalf("join with someone else's name: got %d, want 400", got)
	}
	if got := postJSON(t, base+"/start", eve, nil, nil); got != http.StatusForbidden {
		t.Fatalf("outsider start: got %d, want 403", got)
	}
	postJSON(t, base+"/join", bob, map[string]any{"user_name": "Bob"}, nil)
	if got := postJSON(t, base+"/start", bob, nil, nil); got != http.StatusOK {
		t.Fatalf("participant start: got %d, want 200", got)
	}

	roll := engine.Command{Type: engine.CmdRollDice, PlayerID: adaSeat}
	for name, tc := range map[string]struct {
		token string
		want  int
	}{
		"sem sessão":         {"", http.StatusUnauthorized},
		"token forjado":      {ada + "x", http.StatusUnauthorized},
		"outro participante": {bob, http.StatusForbidden},
		"quem só assiste":    {eve, http.StatusForbidden},
	} {
		if got := postJSON(t, base+"/commands", tc.token, roll, nil); got != tc.want {
			t.Errorf("%s: got %d, want %d", name, got, tc.want)
		}
	}

	// Same rule over WebSocket
	c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(ts.URL, "http")+"/ws/matches/"+out.Match.ID, nil)
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	defer c.Close()
	expectKind := func(want string) {
		t.Helper()
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		var env struct {
			Kind  string `json:"kind"`
			Error string `json:"error"`
		}
		if err := c.ReadJSON(&env); err != nil || env.Kind != want {
			t.Fatalf("got kind=%q error=%q err=%v, want %s", env.Kind, env.Error, err, want)
		}
	}
	expectKind("INITIAL_SNAPSHOT")
	_ = c.WriteJSON(roll)
	expectKind("COMMAND_ERROR")
	wsAuth(t, c, bob)
	_ = c.WriteJSON(roll)
	expectKind("COMMAND_ERROR")
	wsAuth(t, c, ada)
	_ = c.WriteJSON(roll)
	expectKind("STATE_UPDATE")

	// The local guest belongs to Ada: ownership passes, the turn rule is what blocks her (400, not 403)
	guestRoll := engine.Command{Type: engine.CmdEndTurn, PlayerID: guestSeat}
	if got := postJSON(t, base+"/commands", ada, guestRoll, nil); got != http.StatusBadRequest {
		t.Fatalf("local guest command: got %d, want 400", got)
	}
}

func TestLeaveAndResign(t *testing.T) {
	store := memory.NewStore()
	srv := realtime.NewServer(store, actor.NewManager(store, engine.NewEngine(nil)), "")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	ada, bob, eve := registerUser(t, ts.URL, "Ada"), registerUser(t, ts.URL, "Bob"), registerUser(t, ts.URL, "Eve")
	type matchOut struct {
		Match  engine.MatchState `json:"match"`
		Player engine.Player     `json:"player"`
	}
	queue := func(token string) (out matchOut) {
		t.Helper()
		if got := postJSON(t, ts.URL+"/api/matchmaking/join", token, map[string]any{"game_mode": "MONOPOLIST"}, &out); got != http.StatusOK {
			t.Fatalf("queue: %d", got)
		}
		return out
	}

	// Everybody leaves: the room closes and the next search opens another one
	first := queue(ada).Match.ID
	if got := postJSON(t, ts.URL+"/api/matches/"+first+"/leave", eve, nil, nil); got != http.StatusForbidden {
		t.Fatalf("outsider leave: got %d, want 403", got)
	}
	if got := postJSON(t, ts.URL+"/api/matches/"+first+"/leave", ada, nil, nil); got != http.StatusOK {
		t.Fatalf("leave: %d", got)
	}
	adaSeat := queue(ada)
	if adaSeat.Match.ID == first {
		t.Fatal("matchmaking reused a closed room")
	}
	bobSeat := queue(bob)
	base := ts.URL + "/api/matches/" + adaSeat.Match.ID
	if got := postJSON(t, base+"/start", ada, nil, nil); got != http.StatusOK {
		t.Fatalf("start: %d", got)
	}

	if got := postJSON(t, base+"/leave", bob, nil, nil); got != http.StatusBadRequest {
		t.Fatalf("leave after start: got %d, want 400", got)
	}
	resign := engine.Command{Type: engine.CmdResign, PlayerID: bobSeat.Player.ID}
	if got := postJSON(t, base+"/commands", ada, resign, nil); got != http.StatusForbidden {
		t.Fatalf("resigning for someone else: got %d, want 403", got)
	}
	var out matchOut
	if got := postJSON(t, base+"/commands", bob, resign, &out); got != http.StatusOK || out.Match.Status != engine.StatusFinished {
		t.Fatalf("resign: got %d status %s", got, out.Match.Status)
	}
}

func TestVirtualPlayerPlaysOnTheServer(t *testing.T) {
	store := memory.NewStore()
	mgr := actor.NewManager(store, engine.NewEngine(nil))
	mgr.BotDelay = func(engine.TransitionResult) time.Duration { return time.Millisecond }
	ts := httptest.NewServer(realtime.NewServer(store, mgr, "").Handler())
	defer ts.Close()

	ada, eve := registerUser(t, ts.URL, "Ada"), registerUser(t, ts.URL, "Eve")
	var out struct {
		Match engine.MatchState `json:"match"`
	}
	postJSON(t, ts.URL+"/api/matches", ada, map[string]any{"name": "Solo", "game_mode": "ANTI_MONOPOLIST", "player_names": []string{"Ada"}}, &out)
	base := ts.URL + "/api/matches/" + out.Match.ID
	if got := postJSON(t, base+"/bots", eve, nil, nil); got != http.StatusForbidden {
		t.Fatalf("outsider adding a bot: got %d, want 403", got)
	}
	for range 2 {
		if got := postJSON(t, base+"/bots", ada, nil, &out); got != http.StatusOK {
			t.Fatalf("add bot: %d", got)
		}
	}
	if got := postJSON(t, base+"/bots/"+out.Match.Players[2].ID+"/remove", ada, nil, nil); got != http.StatusOK {
		t.Fatalf("remove bot: %d", got)
	}
	postJSON(t, base+"/start", ada, nil, nil)
	adaID, botID := out.Match.Players[0].ID, out.Match.Players[1].ID
	if got := postJSON(t, base+"/commands", ada, engine.Command{Type: engine.CmdRollDice, PlayerID: botID}, nil); got != http.StatusForbidden {
		t.Fatalf("playing for the bot: got %d, want 403", got)
	}

	// Ada joga pelas mesmas regras até a rodada 4; nas vezes do jogador virtual o servidor age sozinho
	eng := engine.NewEngine(nil)
	deadline := time.Now().Add(10 * time.Second)
	for {
		m, err := store.GetMatch(t.Context(), out.Match.ID)
		if err != nil || time.Now().After(deadline) {
			t.Fatalf("match got stuck: err=%v %+v", err, m)
		}
		if m.Status == engine.StatusFinished || m.CurrentTurn >= 4 {
			return
		}
		adaActs := m.CurrentPlayer().ID == adaID
		if auc := m.ActiveAuction; auc != nil {
			adaActs = engine.BotToAct(m) == nil
		}
		if adaActs {
			cmd := eng.BotCommand(m, m.FindPlayer(adaID))
			postJSON(t, base+"/commands", ada, cmd, nil)
		} else {
			time.Sleep(time.Millisecond)
		}
	}
}

func TestAuctionClosesWithoutAnswers(t *testing.T) {
	store := memory.NewStore()
	eng := engine.NewEngine(nil)
	mgr := actor.NewManager(store, eng)
	m := engine.NewMatch("Leilão", engine.ModeMonopolist, nil)
	for _, name := range []string{"Ada", "Bob"} {
		if _, _, err := m.AddPlayer(name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := eng.StartMatch(m); err != nil {
		t.Fatal(err)
	}
	m.TurnPhase, m.PendingAssetIndex = engine.PhaseAwaitingDecision, 8
	if _, err := eng.Execute(m, engine.Command{Type: engine.CmdDeclineAsset, PlayerID: m.CurrentPlayer().ID}); err != nil {
		t.Fatal(err)
	}
	m.ActiveAuction.ExpiresAt = time.Now().Add(100 * time.Millisecond)
	if err := store.CreateMatch(t.Context(), m, nil); err != nil {
		t.Fatal(err)
	}

	updates := mgr.GetActor(m.ID).Subscribe()
	select {
	case env := <-updates:
		if env.Match.ActiveAuction != nil || env.Match.TurnPhase != engine.PhaseManagement {
			t.Fatalf("auction still open: %s", env.Match.TurnPhase)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the server did not close the auction")
	}
}

func TestIdleTurnEndsWithoutThePlayer(t *testing.T) {
	store := memory.NewStore()
	eng := engine.NewEngine(nil)
	mgr := actor.NewManager(store, eng)
	mgr.IdleTurnTime = 50 * time.Millisecond
	m := engine.NewMatch("Parado", engine.ModeMonopolist, nil)
	for _, name := range []string{"Ada", "Bob"} {
		if _, _, err := m.AddPlayer(name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := eng.StartMatch(m); err != nil {
		t.Fatal(err)
	}
	m.TurnPhase, m.WorkedThisTurn = engine.PhaseManagement, true
	m.CurrentPlayer().Balance = 0
	if err := store.CreateMatch(t.Context(), m, nil); err != nil {
		t.Fatal(err)
	}

	updates := mgr.GetActor(m.ID).Subscribe()
	select {
	case env := <-updates:
		if env.Match.CurrentPlayer().UserName != "Bob" || env.Match.TurnPhase != engine.PhaseAwaitingRoll {
			t.Fatalf("turn should be Bob's: %s %s", env.Match.CurrentPlayer().UserName, env.Match.TurnPhase)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the server did not end the idle turn")
	}
	// A vez nova espera os dados: não há o que encerrar
	select {
	case env := <-updates:
		t.Fatalf("a turn waiting for the dice was touched: %s", env.Match.TurnPhase)
	case <-time.After(200 * time.Millisecond):
	}
}
