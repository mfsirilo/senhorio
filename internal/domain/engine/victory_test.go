package engine_test

import (
	"testing"

	"github.com/marcos/ojogodosenhorio/internal/domain/board"
	"github.com/marcos/ojogodosenhorio/internal/domain/engine"
)

// Um patrimônio negativo no meio da mesa não pode fazer os jogadores anteriores serem esquecidos.
func TestCollectiveVictory_NeedsEveryone(t *testing.T) {
	for _, tc := range []struct {
		name   string
		worths [3]board.Money
		want   bool
	}{
		{"negativo antes do último", [3]board.Money{300_00, -925_00, 3185_00}, false},
		{"negativo no primeiro", [3]board.Money{-1_00, 2000_00, 2000_00}, false},
		{"negativo no último", [3]board.Money{2000_00, 2000_00, -1_00}, false},
		{"um abaixo da meta", [3]board.Money{2000_00, 999_99, 2000_00}, false},
		{"todos na meta", [3]board.Money{1000_00, 2000_00, 1000_00}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, m, p := setupThreePlayerMatch(t, engine.ModeAntiMonopolist, nil)
			for i := range p {
				p[i].Balance = tc.worths[i]
			}
			if won, summary, _ := engine.StrategyForMode(m.GameMode).CheckVictory(m); won != tc.want {
				t.Errorf("won = %v, want %v (%s)", won, tc.want, summary)
			}
		})
	}
}
