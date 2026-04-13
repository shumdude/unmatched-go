package engine_test

import (
	"encoding/json"
	"testing"

	"unmatched-go/backend/content"
	"unmatched-go/backend/engine"
)

func newEngine(t *testing.T) *engine.Engine {
	t.Helper()
	rules, err := engine.New(content.DemoCatalog())
	if err != nil {
		t.Fatalf("engine.New() error = %v", err)
	}
	return rules
}

func newMatch(t *testing.T) (*engine.Engine, engine.MatchState) {
	t.Helper()
	rules := newEngine(t)
	state, err := rules.CreateMatch(engine.CreateMatchRequest{
		MatchID:           "test-match",
		BattlefieldID:     "demo-sanctum",
		PreserveDeckOrder: true,
		Players: []engine.MatchPlayerSetup{
			{ID: "p1", HeroID: "spider-man"},
			{ID: "p2", HeroID: "she-hulk"},
		},
	})
	if err != nil {
		t.Fatalf("CreateMatch() error = %v", err)
	}
	return rules, state
}

func TestCreateMatchPublicStateAndSerialization(t *testing.T) {
	rules, state := newMatch(t)

	view := rules.GetPublicState(state, "p1")
	if got, want := len(view.Players), 2; got != want {
		t.Fatalf("player count = %d, want %d", got, want)
	}
	if got, want := len(view.Players[0].Hand), 5; got != want {
		t.Fatalf("viewer hand size = %d, want %d", got, want)
	}
	if got, want := view.Players[1].HandCount, 5; got != want {
		t.Fatalf("hidden hand count = %d, want %d", got, want)
	}
	if got := len(view.Players[1].Hand); got != 0 {
		t.Fatalf("opponent hand should be hidden, got %d visible cards", got)
	}
	if _, err := json.Marshal(state); err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
}

func TestSpiderManSchemeAppliesTurnBuffs(t *testing.T) {
	rules, state := newMatch(t)

	next, err := rules.SubmitAction(state, "p1", engine.PlayerAction{
		Kind:      engine.ActionKindScheme,
		FighterID: "p1-hero",
		CardID:    "spider-with-great-power-1",
	})
	if err != nil {
		t.Fatalf("SubmitAction() error = %v", err)
	}
	if got, want := next.Turn.ActionsRemaining, 2; got != want {
		t.Fatalf("actions remaining = %d, want %d", got, want)
	}
	if got, want := next.Turn.AttackBonuses["p1-hero"], 1; got != want {
		t.Fatalf("attack bonus = %d, want %d", got, want)
	}
	if got, want := len(next.Players["p1"].Hand), 5; got != want {
		t.Fatalf("hand size = %d, want %d", got, want)
	}
}

func TestPendingAttackIsRedactedFromDefenderView(t *testing.T) {
	rules, state := newMatch(t)

	var err error
	state, err = rules.SubmitAction(state, "p1", engine.PlayerAction{
		Kind: engine.ActionKindManeuver,
		Movements: []engine.FighterMovement{
			{FighterID: "p1-hero", Path: []string{"s2"}},
		},
	})
	if err != nil {
		t.Fatalf("maneuver error = %v", err)
	}
	state, err = rules.SubmitAction(state, "p1", engine.PlayerAction{
		Kind:            engine.ActionKindAttack,
		FighterID:       "p1-hero",
		CardID:          "spider-thwip-1",
		TargetFighterID: "p2-hero",
	})
	if err != nil {
		t.Fatalf("attack error = %v", err)
	}

	view := rules.GetPublicState(state, "p2")
	if got := view.PendingAttack.AttackCardID; got != "" {
		t.Fatalf("defender should not see attack card id, got %q", got)
	}
	lastEvent := view.EventLog[len(view.EventLog)-1]
	if _, ok := lastEvent.Payload["cardId"]; ok {
		t.Fatalf("defender should not see unrevealed attack card id in event log")
	}
}

func TestNerveClusterStrikePreventsThwipMovement(t *testing.T) {
	rules, state := newMatch(t)

	var err error
	state, err = rules.SubmitAction(state, "p1", engine.PlayerAction{
		Kind: engine.ActionKindManeuver,
		Movements: []engine.FighterMovement{
			{FighterID: "p1-hero", Path: []string{"s2"}},
		},
	})
	if err != nil {
		t.Fatalf("maneuver error = %v", err)
	}
	state, err = rules.SubmitAction(state, "p1", engine.PlayerAction{
		Kind:              engine.ActionKindAttack,
		FighterID:         "p1-hero",
		CardID:            "spider-thwip-1",
		TargetFighterID:   "p2-hero",
		PostCombatSpaceID: "s1",
	})
	if err != nil {
		t.Fatalf("attack error = %v", err)
	}
	state, err = rules.SubmitAction(state, "p2", engine.PlayerAction{
		Kind:   engine.ActionKindDefend,
		CardID: "she-nerve-cluster-strike-1",
	})
	if err != nil {
		t.Fatalf("defense error = %v", err)
	}

	if got, want := state.Fighters["p1-hero"].Position, "s2"; got != want {
		t.Fatalf("Spider-Man position = %s, want %s", got, want)
	}
	if got, want := state.Fighters["p2-hero"].Health, 15; got != want {
		t.Fatalf("She-Hulk health = %d, want %d", got, want)
	}
	if got, want := state.Turn.ActivePlayerID, "p2"; got != want {
		t.Fatalf("active player = %s, want %s", got, want)
	}
	if got, want := state.Turn.Stage, engine.TurnStageStartTurn; got != want {
		t.Fatalf("turn stage = %s, want %s", got, want)
	}
}

func TestSheHulkStartTurnAbilityResolvesBeforeActions(t *testing.T) {
	rules, state := newMatch(t)

	var err error
	state, err = rules.SubmitAction(state, "p1", engine.PlayerAction{Kind: engine.ActionKindManeuver})
	if err != nil {
		t.Fatalf("first maneuver error = %v", err)
	}
	state, err = rules.SubmitAction(state, "p1", engine.PlayerAction{Kind: engine.ActionKindManeuver})
	if err != nil {
		t.Fatalf("second maneuver error = %v", err)
	}
	if got, want := state.Turn.ActivePlayerID, "p2"; got != want {
		t.Fatalf("active player = %s, want %s", got, want)
	}
	if got, want := state.Turn.Stage, engine.TurnStageStartTurn; got != want {
		t.Fatalf("stage = %s, want %s", got, want)
	}

	state, err = rules.SubmitAction(state, "p2", engine.PlayerAction{
		Kind:            engine.ActionKindStartTurnAbility,
		CardID:          "she-nerve-cluster-strike-1",
		TargetFighterID: "p1-hero",
	})
	if err != nil {
		t.Fatalf("start-turn ability error = %v", err)
	}
	if got, want := state.Fighters["p1-hero"].Health, 13; got != want {
		t.Fatalf("Spider-Man health = %d, want %d", got, want)
	}
	if got, want := state.Turn.ActionsRemaining, 2; got != want {
		t.Fatalf("actions remaining = %d, want %d", got, want)
	}
	if got, want := state.Turn.Stage, engine.TurnStageMain; got != want {
		t.Fatalf("stage = %s, want %s", got, want)
	}
}

func TestCleanupDiscardAfterDisarmingShot(t *testing.T) {
	rules, state := newMatch(t)

	var err error
	state, err = rules.SubmitAction(state, "p1", engine.PlayerAction{
		Kind: engine.ActionKindManeuver,
		Movements: []engine.FighterMovement{
			{FighterID: "p1-hero", Path: []string{"s2"}},
		},
	})
	if err != nil {
		t.Fatalf("maneuver error = %v", err)
	}
	state, err = rules.SubmitAction(state, "p1", engine.PlayerAction{
		Kind:            engine.ActionKindAttack,
		FighterID:       "p1-hero",
		CardID:          "spider-disarming-shot-1",
		TargetFighterID: "p2-hero",
	})
	if err != nil {
		t.Fatalf("attack error = %v", err)
	}
	state, err = rules.SubmitAction(state, "p2", engine.PlayerAction{
		Kind:    engine.ActionKindDefend,
		Decline: true,
	})
	if err != nil {
		t.Fatalf("decline defense error = %v", err)
	}
	if got, want := state.Turn.Stage, engine.TurnStageCleanupDiscard; got != want {
		t.Fatalf("stage = %s, want %s", got, want)
	}
	if got, want := len(state.Players["p1"].Hand), 9; got != want {
		t.Fatalf("hand size = %d, want %d", got, want)
	}

	state, err = rules.SubmitAction(state, "p1", engine.PlayerAction{
		Kind:    engine.ActionKindCleanupDiscard,
		CardIDs: []string{"spider-thwip-2", "spider-disarming-shot-2"},
	})
	if err != nil {
		t.Fatalf("cleanup discard error = %v", err)
	}
	if got, want := len(state.Players["p1"].Hand), 7; got != want {
		t.Fatalf("hand size after cleanup = %d, want %d", got, want)
	}
	if got, want := state.Turn.ActivePlayerID, "p2"; got != want {
		t.Fatalf("active player after cleanup = %s, want %s", got, want)
	}
}
