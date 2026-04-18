// AI-AGENT: End-to-end scenario test that drives a full match to completion
// AI-AGENT: using the official Brains and Brawn catalog (BrainsBrawnCatalog).
// AI-AGENT: PreserveDeckOrder=true makes the initial hands deterministic:
// AI-AGENT:   Spider-Man hand[0..4]: swinging-kick-1,2,3 / disarming-shot-1,2
// AI-AGENT:   She-Hulk  hand[0..4]: omega-level-threat-1,2 / sensational-1,2,3
// AI-AGENT: Scenario: Spider-Man moves adjacent then attacks; She-Hulk attacks
// AI-AGENT: twice per turn with attack cards. Spider-Man falls on turn 4.
// AI-AGENT: Health ledger:
// AI-AGENT:   Spider-Man: 15 → 11 → 7 → 7 → 3 → 0   (She-Hulk wins)
// AI-AGENT:   She-Hulk:   20 → 14 → 14 → 8 → 2 → 2
//

package engine_test

import (
	"testing"

	"unmatched-go/backend/content"
	"unmatched-go/backend/engine"
)

func TestBrainsBrawnFullMatch(t *testing.T) {
	e, err := engine.New(content.BrainsBrawnCatalog())
	if err != nil {
		t.Fatalf("engine.New error = %v", err)
	}
	state, err := e.CreateMatch(engine.CreateMatchRequest{
		MatchID:           "full-match",
		BattlefieldID:     "demo-sanctum",
		Seed:              1,
		PreserveDeckOrder: true,
		Players: []engine.MatchPlayerSetup{
			{ID: "p1", HeroID: "spider-man"}, // starts at s1
			{ID: "p2", HeroID: "she-hulk"},   // starts at s3
		},
	})
	if err != nil {
		t.Fatalf("CreateMatch error = %v", err)
	}

	submit := func(playerID string, action engine.PlayerAction) {
		t.Helper()
		next, submitErr := e.SubmitAction(state, playerID, action)
		if submitErr != nil {
			t.Fatalf("SubmitAction(%s %s) error = %v", playerID, action.Kind, submitErr)
		}
		state = next
	}

	requireStatus := func(want engine.MatchStatus) {
		t.Helper()
		if state.Status != want {
			t.Fatalf("expected match status %q, got %q (turn %d)", want, state.Status, state.Turn.Number)
		}
	}

	checkHP := func(fighterID string, want int) {
		t.Helper()
		if got := state.Fighters[fighterID].Health; got != want {
			t.Errorf("fighter %s HP = %d, want %d", fighterID, got, want)
		}
	}

	// ── Turn 1: Spider-Man ──────────────────────────────────────────────────
	// Action 1: Maneuver — draw 1 card, move s1 → s2 (now adjacent to She-Hulk at s3).
	submit("p1", engine.PlayerAction{
		Kind: engine.ActionKindManeuver,
		Movements: []engine.FighterMovement{
			{FighterID: "p1-hero", Path: []string{"s2"}},
		},
	})
	requireStatus(engine.MatchStatusActive)

	// Action 2: Attack She-Hulk with Swinging Kick (value 6).
	submit("p1", engine.PlayerAction{
		Kind:            engine.ActionKindAttack,
		FighterID:       "p1-hero",
		CardID:          "spider-man-swinging-kick-1",
		TargetFighterID: "p2-hero",
	})
	requireStatus(engine.MatchStatusActive)
	// She-Hulk: no defense/versatile cards in hand — must decline.
	submit("p2", engine.PlayerAction{Kind: engine.ActionKindDefend, Decline: true})
	requireStatus(engine.MatchStatusActive)
	checkHP("p2-hero", 14) // 20 - 6

	// ── Turn 2: She-Hulk ────────────────────────────────────────────────────
	// Start-of-turn: decline Just Throw Something.
	submit("p2", engine.PlayerAction{Kind: engine.ActionKindStartTurnAbility, Decline: true})
	requireStatus(engine.MatchStatusActive)

	// Action 1: Sensational (value 4). Spider-Man declines (only attack cards in hand).
	submit("p2", engine.PlayerAction{
		Kind:            engine.ActionKindAttack,
		FighterID:       "p2-hero",
		CardID:          "she-hulk-sensational-1",
		TargetFighterID: "p1-hero",
	})
	requireStatus(engine.MatchStatusActive)
	submit("p1", engine.PlayerAction{Kind: engine.ActionKindDefend, Decline: true})
	requireStatus(engine.MatchStatusActive)
	checkHP("p1-hero", 11) // 15 - 4

	// Action 2: Sensational (value 4). Spider-Man declines.
	submit("p2", engine.PlayerAction{
		Kind:            engine.ActionKindAttack,
		FighterID:       "p2-hero",
		CardID:          "she-hulk-sensational-2",
		TargetFighterID: "p1-hero",
	})
	requireStatus(engine.MatchStatusActive)
	submit("p1", engine.PlayerAction{Kind: engine.ActionKindDefend, Decline: true})
	requireStatus(engine.MatchStatusActive)
	checkHP("p1-hero", 7) // 11 - 4

	// ── Turn 3: Spider-Man ──────────────────────────────────────────────────
	// Action 1: Swinging Kick (value 6). She-Hulk declines.
	submit("p1", engine.PlayerAction{
		Kind:            engine.ActionKindAttack,
		FighterID:       "p1-hero",
		CardID:          "spider-man-swinging-kick-2",
		TargetFighterID: "p2-hero",
	})
	requireStatus(engine.MatchStatusActive)
	submit("p2", engine.PlayerAction{Kind: engine.ActionKindDefend, Decline: true})
	requireStatus(engine.MatchStatusActive)
	checkHP("p2-hero", 8) // 14 - 6

	// Action 2: Swinging Kick (value 6). She-Hulk declines.
	submit("p1", engine.PlayerAction{
		Kind:            engine.ActionKindAttack,
		FighterID:       "p1-hero",
		CardID:          "spider-man-swinging-kick-3",
		TargetFighterID: "p2-hero",
	})
	requireStatus(engine.MatchStatusActive)
	submit("p2", engine.PlayerAction{Kind: engine.ActionKindDefend, Decline: true})
	requireStatus(engine.MatchStatusActive)
	checkHP("p2-hero", 2) // 8 - 6

	// ── Turn 4: She-Hulk ────────────────────────────────────────────────────
	// Start-of-turn: decline.
	submit("p2", engine.PlayerAction{Kind: engine.ActionKindStartTurnAbility, Decline: true})
	requireStatus(engine.MatchStatusActive)

	// Action 1: Sensational (value 4). Spider-Man declines.
	submit("p2", engine.PlayerAction{
		Kind:            engine.ActionKindAttack,
		FighterID:       "p2-hero",
		CardID:          "she-hulk-sensational-3",
		TargetFighterID: "p1-hero",
	})
	requireStatus(engine.MatchStatusActive)
	submit("p1", engine.PlayerAction{Kind: engine.ActionKindDefend, Decline: true})
	requireStatus(engine.MatchStatusActive)
	checkHP("p1-hero", 3) // 7 - 4

	// Action 2: Omega-Level Threat (value 5). Spider-Man declines. Lethal.
	submit("p2", engine.PlayerAction{
		Kind:            engine.ActionKindAttack,
		FighterID:       "p2-hero",
		CardID:          "she-hulk-omega-level-threat-1",
		TargetFighterID: "p1-hero",
	})
	// Spider-Man cannot defend (only attack cards remain in hand).
	submit("p1", engine.PlayerAction{Kind: engine.ActionKindDefend, Decline: true})

	// ── Verify outcome ───────────────────────────────────────────────────────
	requireStatus(engine.MatchStatusOver)
	if got, want := state.WinnerPlayerID, "p2"; got != want {
		t.Errorf("winner = %q, want %q", got, want)
	}
	if hp := state.Fighters["p1-hero"].Health; hp != 0 {
		t.Errorf("Spider-Man HP at end = %d, want 0", hp)
	}
}
