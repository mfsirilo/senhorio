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

func TestHTTPAndWebSocketRealtimeFlow(t *testing.T) {
	store := memory.NewStore()
	eng := engine.NewEngine(nil)
	mgr := actor.NewManager(store, eng)
	srv := realtime.NewServer(store, mgr, "")

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Create match with 2 players and auto_start
	createBody, _ := json.Marshal(map[string]any{
		"name":         "Partida Realtime WS",
		"game_mode":    "ANTI_MONOPOLIST",
		"player_names": []string{"Lizzie", "George"},
		"auto_start":   true,
	})
	resp, err := http.Post(ts.URL+"/api/matches", "application/json", bytes.NewReader(createBody))
	if err != nil {
		t.Fatalf("POST /api/matches failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d", resp.StatusCode)
	}

	var createOut struct {
		Match engine.MatchState `json:"match"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&createOut); err != nil {
		t.Fatalf("decode match: %v", err)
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

	createBody, _ := json.Marshal(map[string]any{
		"name":         "Multi-Browser Sync",
		"game_mode":    "ANTI_MONOPOLIST",
		"player_names": []string{"Elizabeth", "Henry", "Josué"},
		"auto_start":   true,
	})
	resp, err := http.Post(ts.URL+"/api/matches", "application/json", bytes.NewReader(createBody))
	if err != nil {
		t.Fatalf("create match: %v", err)
	}
	defer resp.Body.Close()

	var out struct {
		Match engine.MatchState `json:"match"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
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

	// 3. Matchmaking queue with target_players=2 -> 1st creates WAITING, 2nd joins & auto-starts!
	mm1, _ := json.Marshal(map[string]any{
		"game_mode":      "ANTI_MONOPOLIST",
		"target_players": 2,
		"user_name":      "Ada_Lovelace",
		"pawn_color":     "#9B2F00",
	})
	r1, _ := http.Post(ts.URL+"/api/matchmaking/join", "application/json", bytes.NewReader(mm1))
	var mmOut1 struct {
		Match engine.MatchState `json:"match"`
	}
	_ = json.NewDecoder(r1.Body).Decode(&mmOut1)
	r1.Body.Close()
	if mmOut1.Match.Status != engine.StatusWaiting || len(mmOut1.Match.Players) != 1 {
		t.Fatalf("expected 1 player WAITING in matchmaking, got %+v", mmOut1.Match)
	}

	mm2, _ := json.Marshal(map[string]any{
		"game_mode":      "ANTI_MONOPOLIST",
		"target_players": 2,
		"user_name":      "Alan_Turing",
		"pawn_color":     "#0051AF",
	})
	r2, _ := http.Post(ts.URL+"/api/matchmaking/join", "application/json", bytes.NewReader(mm2))
	var mmOut2 struct {
		Match engine.MatchState `json:"match"`
	}
	_ = json.NewDecoder(r2.Body).Decode(&mmOut2)
	r2.Body.Close()
	if mmOut2.Match.ID != mmOut1.Match.ID || mmOut2.Match.Status != engine.StatusInProgress {
		t.Fatalf("expected same matchmaking room to auto-start on 2nd player, got %+v", mmOut2.Match)
	}

	// 4. Private room by Invite Code
	privReq, _ := json.Marshal(map[string]any{
		"name":         "Squad Lab IA",
		"game_mode":    "MONOPOLIST",
		"invite_code":  "SENHORIO-AI-9482",
		"is_private":   true,
		"player_names": []string{"Ada_Lovelace"},
	})
	pResp, _ := http.Post(ts.URL+"/api/matches", "application/json", bytes.NewReader(privReq))
	pResp.Body.Close()

	joinCodeReq, _ := json.Marshal(map[string]any{
		"code":       "SENHORIO-AI-9482",
		"user_name":  "Grace_Hopper",
		"pawn_color": "#006A61",
	})
	jcResp, err := http.Post(ts.URL+"/api/matches/join-by-code", "application/json", bytes.NewReader(joinCodeReq))
	if err != nil || jcResp.StatusCode != http.StatusOK {
		t.Fatalf("join-by-code failed: status=%v err=%v", jcResp.StatusCode, err)
	}
	var jcOut struct {
		Match engine.MatchState `json:"match"`
	}
	_ = json.NewDecoder(jcResp.Body).Decode(&jcOut)
	jcResp.Body.Close()
	if len(jcOut.Match.Players) != 2 {
		t.Fatalf("expected 2 players in private invite room, got %d", len(jcOut.Match.Players))
	}
}


