package engine_test

import (
	"testing"

	"unmatched-go/backend/engine"
)

func newSidekickEngine(t *testing.T) *engine.Engine {
	t.Helper()
	rules, err := engine.New(sidekickCatalog())
	if err != nil {
		t.Fatalf("engine.New() error = %v", err)
	}
	return rules
}

func newSidekickMatch(t *testing.T) (*engine.Engine, engine.MatchState) {
	t.Helper()
	rules := newSidekickEngine(t)
	state, err := rules.CreateMatch(engine.CreateMatchRequest{
		MatchID:           "sidekick-match",
		BattlefieldID:     "line",
		PreserveDeckOrder: true,
		Players: []engine.MatchPlayerSetup{
			{ID: "p1", HeroID: "sorcerer"},
			{ID: "p2", HeroID: "brawler"},
		},
	})
	if err != nil {
		t.Fatalf("CreateMatch() error = %v", err)
	}
	return rules, state
}

func sidekickCatalog() engine.Catalog {
	return engine.Catalog{
		ID: "sidekick-test",
		Heroes: map[string]engine.HeroDefinition{
			"sorcerer": {
				ID:         "sorcerer",
				Name:       "Sorcerer",
				AttackType: engine.AttackTypeRanged,
				Move:       2,
				Health:     10,
				Sidekicks: []engine.SidekickDefinition{{
					ID:         "apprentice",
					Name:       "Apprentice",
					AttackType: engine.AttackTypeMelee,
					Health:     3,
				}},
			},
			"brawler": {
				ID:         "brawler",
				Name:       "Brawler",
				AttackType: engine.AttackTypeMelee,
				Move:       2,
				Health:     10,
			},
		},
		Cards: map[string]engine.CardDefinition{
			"apprentice-plan": {
				ID:              "apprentice-plan",
				Name:            "Apprentice Plan",
				Type:            engine.CardTypeScheme,
				AllowedFighters: []string{"apprentice"},
				Effects: []engine.EffectDefinition{
					{Timing: engine.EffectTimingResolve, Handler: "draw_cards", Value: 1},
				},
			},
			"apprentice-strike": {
				ID:              "apprentice-strike",
				Name:            "Apprentice Strike",
				Type:            engine.CardTypeAttack,
				AllowedFighters: []string{"apprentice"},
				Value:           3,
			},
			"sorcerer-bolt": {
				ID:              "sorcerer-bolt",
				Name:            "Sorcerer Bolt",
				Type:            engine.CardTypeAttack,
				AllowedFighters: []string{"sorcerer"},
				Value:           2,
			},
			"sorcerer-guard": {
				ID:              "sorcerer-guard",
				Name:            "Sorcerer Guard",
				Type:            engine.CardTypeDefense,
				AllowedFighters: []string{"sorcerer"},
				Value:           2,
			},
			"shared-step": {
				ID:              "shared-step",
				Name:            "Shared Step",
				Type:            engine.CardTypeVersatile,
				AllowedFighters: []string{"any"},
				Value:           1,
			},
			"sorcerer-focus": {
				ID:              "sorcerer-focus",
				Name:            "Sorcerer Focus",
				Type:            engine.CardTypeScheme,
				AllowedFighters: []string{"sorcerer"},
				Effects: []engine.EffectDefinition{
					{Timing: engine.EffectTimingResolve, Handler: "draw_cards", Value: 1},
				},
			},
			"brawler-smash": {
				ID:              "brawler-smash",
				Name:            "Brawler Smash",
				Type:            engine.CardTypeAttack,
				AllowedFighters: []string{"brawler"},
				Value:           3,
			},
			"brawler-club": {
				ID:              "brawler-club",
				Name:            "Brawler Club",
				Type:            engine.CardTypeAttack,
				AllowedFighters: []string{"brawler"},
				Value:           2,
			},
			"brawler-hide": {
				ID:              "brawler-hide",
				Name:            "Brawler Hide",
				Type:            engine.CardTypeDefense,
				AllowedFighters: []string{"brawler"},
				Value:           1,
			},
			"brawler-brace": {
				ID:              "brawler-brace",
				Name:            "Brawler Brace",
				Type:            engine.CardTypeDefense,
				AllowedFighters: []string{"brawler"},
				Value:           2,
			},
			"brawler-plan": {
				ID:              "brawler-plan",
				Name:            "Brawler Plan",
				Type:            engine.CardTypeScheme,
				AllowedFighters: []string{"brawler"},
				Effects: []engine.EffectDefinition{
					{Timing: engine.EffectTimingResolve, Handler: "draw_cards", Value: 1},
				},
			},
			"brawler-feint": {
				ID:              "brawler-feint",
				Name:            "Brawler Feint",
				Type:            engine.CardTypeVersatile,
				AllowedFighters: []string{"any"},
				Value:           1,
			},
		},
		Decks: map[string][]string{
			"sorcerer": {
				"apprentice-plan",
				"apprentice-strike",
				"sorcerer-bolt",
				"sorcerer-guard",
				"shared-step",
				"sorcerer-focus",
			},
			"brawler": {
				"brawler-smash",
				"brawler-club",
				"brawler-hide",
				"brawler-brace",
				"brawler-plan",
				"brawler-feint",
			},
		},
		Battlefields: map[string]engine.BattlefieldDefinition{
			"line": {
				ID:             "line",
				Name:           "Line",
				StartingSpaces: [2]string{"s1", "s4"},
				Spaces: map[string]engine.SpaceDefinition{
					"s1": {ID: "s1", Zones: []string{"red"}, Adjacent: []string{"s2"}},
					"s2": {ID: "s2", Zones: []string{"red"}, Adjacent: []string{"s1", "s3"}},
					"s3": {ID: "s3", Zones: []string{"red"}, Adjacent: []string{"s2", "s4"}},
					"s4": {ID: "s4", Zones: []string{"red"}, Adjacent: []string{"s3"}},
				},
			},
		},
	}
}

func TestCreateMatchPlacesSidekickAndListsSidekickScheme(t *testing.T) {
	rules, state := newSidekickMatch(t)

	player := state.Players["p1"]
	if got, want := len(player.FighterIDs), 2; got != want {
		t.Fatalf("fighter count = %d, want %d", got, want)
	}
	sidekick := state.Fighters["p1-apprentice"]
	if got, want := sidekick.CharacterID, "apprentice"; got != want {
		t.Fatalf("sidekick character id = %q, want %q", got, want)
	}
	if got, want := sidekick.Position, "s2"; got != want {
		t.Fatalf("sidekick position = %s, want %s", got, want)
	}

	options := rules.ListAvailableActions(state, "p1")
	if !hasAction(options, engine.ActionKindScheme, "p1-apprentice", "apprentice-plan", "") {
		t.Fatalf("expected a sidekick scheme option in the opening action list")
	}
}

func TestSidekickCanMoveAndAttack(t *testing.T) {
	rules, state := newSidekickMatch(t)

	var err error
	state, err = rules.SubmitAction(state, "p1", engine.PlayerAction{
		Kind: engine.ActionKindManeuver,
		Movements: []engine.FighterMovement{
			{FighterID: "p1-apprentice", Path: []string{"s3"}},
		},
	})
	if err != nil {
		t.Fatalf("maneuver error = %v", err)
	}
	state, err = rules.SubmitAction(state, "p1", engine.PlayerAction{
		Kind:            engine.ActionKindAttack,
		FighterID:       "p1-apprentice",
		CardID:          "apprentice-strike",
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
		t.Fatalf("defense error = %v", err)
	}

	if got, want := state.Fighters["p2-hero"].Health, 7; got != want {
		t.Fatalf("brawler health = %d, want %d", got, want)
	}
	if got, want := state.Turn.ActivePlayerID, "p2"; got != want {
		t.Fatalf("active player = %s, want %s", got, want)
	}
}

func TestDefeatedSidekickIsRemovedAndCannotAct(t *testing.T) {
	rules, state := newSidekickMatch(t)

	var err error
	state, err = rules.SubmitAction(state, "p1", engine.PlayerAction{Kind: engine.ActionKindManeuver})
	if err != nil {
		t.Fatalf("first maneuver error = %v", err)
	}
	state, err = rules.SubmitAction(state, "p1", engine.PlayerAction{Kind: engine.ActionKindManeuver})
	if err != nil {
		t.Fatalf("second maneuver error = %v", err)
	}
	state, err = rules.SubmitAction(state, "p2", engine.PlayerAction{
		Kind: engine.ActionKindManeuver,
		Movements: []engine.FighterMovement{
			{FighterID: "p2-hero", Path: []string{"s3"}},
		},
	})
	if err != nil {
		t.Fatalf("p2 maneuver error = %v", err)
	}
	state, err = rules.SubmitAction(state, "p2", engine.PlayerAction{
		Kind:            engine.ActionKindAttack,
		FighterID:       "p2-hero",
		CardID:          "brawler-smash",
		TargetFighterID: "p1-apprentice",
	})
	if err != nil {
		t.Fatalf("p2 attack error = %v", err)
	}
	state, err = rules.SubmitAction(state, "p1", engine.PlayerAction{
		Kind:    engine.ActionKindDefend,
		Decline: true,
	})
	if err != nil {
		t.Fatalf("p1 defense error = %v", err)
	}

	sidekick := state.Fighters["p1-apprentice"]
	if !sidekick.Defeated {
		t.Fatalf("sidekick should be defeated")
	}
	if sidekick.Position != "" {
		t.Fatalf("defeated sidekick should be removed from the battlefield")
	}
	if got, want := state.Status, engine.MatchStatusActive; got != want {
		t.Fatalf("match status = %s, want %s", got, want)
	}

	options := rules.ListAvailableActions(state, "p1")
	if hasAction(options, engine.ActionKindScheme, "p1-apprentice", "apprentice-plan", "") {
		t.Fatalf("defeated sidekick should not receive action options")
	}
	if !hasAction(options, engine.ActionKindManeuver, "", "", "") {
		t.Fatalf("hero should still be able to act after sidekick defeat")
	}
}

func hasAction(options []engine.ActionOption, kind engine.ActionKind, fighterID, cardID, targetFighterID string) bool {
	for _, option := range options {
		if option.Action.Kind != kind {
			continue
		}
		if fighterID != "" && option.Action.FighterID != fighterID {
			continue
		}
		if cardID != "" && option.Action.CardID != cardID {
			continue
		}
		if targetFighterID != "" && option.Action.TargetFighterID != targetFighterID {
			continue
		}
		return true
	}
	return false
}
