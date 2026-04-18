// AI-AGENT: Targeted tests for each new effect handler added in Phase 3.
// AI-AGENT: Coupled with: engine.go (applyEffect, applyCombatEffect, applyAfterCombatEffect).
// AI-AGENT: Uses BrainsBrawnCatalog for realistic cards and custom inline catalogs
// AI-AGENT: where live-site card values don't produce a testable corner case.
//

package engine_test

import (
	"fmt"
	"testing"

	"unmatched-go/backend/content"
	"unmatched-go/backend/engine"
)

// newBBEngine creates an engine backed by the full Brains and Brawn catalog.
func newBBEngine(t *testing.T) *engine.Engine {
	t.Helper()
	e, err := engine.New(content.BrainsBrawnCatalog())
	if err != nil {
		t.Fatalf("engine.New(BrainsBrawnCatalog) error = %v", err)
	}
	return e
}

// newBBMatch creates a deterministic match: Spider-Man (p1, s1) vs She-Hulk (p2, s3).
func newBBMatch(t *testing.T) (*engine.Engine, engine.MatchState) {
	t.Helper()
	e := newBBEngine(t)
	state, err := e.CreateMatch(engine.CreateMatchRequest{
		MatchID:           "bb-test",
		BattlefieldID:     "demo-sanctum",
		Seed:              1,
		PreserveDeckOrder: true,
		Players: []engine.MatchPlayerSetup{
			{ID: "p1", HeroID: "spider-man"},
			{ID: "p2", HeroID: "she-hulk"},
		},
	})
	if err != nil {
		t.Fatalf("CreateMatch error = %v", err)
	}
	return e, state
}

// putCardInHand moves a card that is in p's deck into their hand so tests can
// play it without simulating many draw actions.
func putCardInHand(t *testing.T, state *engine.MatchState, playerID, cardID string) {
	t.Helper()
	p := state.Players[playerID]
	for i, id := range p.Deck {
		if id == cardID {
			p.Deck = append(p.Deck[:i], p.Deck[i+1:]...)
			p.Hand = append(p.Hand, cardID)
			state.Players[playerID] = p
			return
		}
	}
	t.Fatalf("putCardInHand: card %q not found in %s's deck", cardID, playerID)
}

// --- recover_health ---

func TestRecoverHealth(t *testing.T) {
	e, state := newBBMatch(t)
	// Wound Spider-Man to 10 HP.
	f := state.Fighters["p1-hero"]
	f.Health = 10
	state.Fighters["p1-hero"] = f

	// Get FNSM into Spider-Man's hand.
	putCardInHand(t, &state, "p1", "spider-man-friendly-neighborhood-spider-man-1")

	// Play FNSM scheme; PostCombatSpaceID = s1 (Spider-Man is already there — valid same-zone).
	var err error
	state, err = e.SubmitAction(state, "p1", engine.PlayerAction{
		Kind:              engine.ActionKindScheme,
		FighterID:         "p1-hero",
		CardID:            "spider-man-friendly-neighborhood-spider-man-1",
		PostCombatSpaceID: "s1",
	})
	if err != nil {
		t.Fatalf("SubmitAction FNSM error = %v", err)
	}
	got := state.Fighters["p1-hero"].Health
	if want := 13; got != want {
		t.Errorf("Spider-Man health after FNSM = %d, want %d", got, want)
	}
}

func TestRecoverHealthCappedAtMax(t *testing.T) {
	e, state := newBBMatch(t)
	// Set HP near max so recover would exceed MaxHealth.
	f := state.Fighters["p1-hero"]
	f.Health = 14
	f.MaxHealth = 15
	state.Fighters["p1-hero"] = f

	putCardInHand(t, &state, "p1", "spider-man-friendly-neighborhood-spider-man-1")
	var err error
	state, err = e.SubmitAction(state, "p1", engine.PlayerAction{
		Kind:              engine.ActionKindScheme,
		FighterID:         "p1-hero",
		CardID:            "spider-man-friendly-neighborhood-spider-man-1",
		PostCombatSpaceID: "s1",
	})
	if err != nil {
		t.Fatalf("SubmitAction FNSM error = %v", err)
	}
	got := state.Fighters["p1-hero"].Health
	if want := 15; got != want {
		t.Errorf("Spider-Man health after capped recover = %d, want %d (max)", got, want)
	}
}

// --- place_fighter_in_zone (scheme) ---

func TestPlaceFighterInZoneScheme(t *testing.T) {
	e, state := newBBMatch(t)
	// Spider-Man starts at s1; placing at s2 is valid (same red zone).
	putCardInHand(t, &state, "p1", "spider-man-friendly-neighborhood-spider-man-1")
	var err error
	state, err = e.SubmitAction(state, "p1", engine.PlayerAction{
		Kind:              engine.ActionKindScheme,
		FighterID:         "p1-hero",
		CardID:            "spider-man-friendly-neighborhood-spider-man-1",
		PostCombatSpaceID: "s2",
	})
	if err != nil {
		t.Fatalf("SubmitAction error = %v", err)
	}
	if got, want := state.Fighters["p1-hero"].Position, "s2"; got != want {
		t.Errorf("Spider-Man position after FNSM = %s, want %s", got, want)
	}
}

// --- place_fighter_in_zone (after_combat, Wall Crawler) ---

func TestPlaceFighterInZoneAfterCombat(t *testing.T) {
	e, state := newBBMatch(t)
	// Move Spider-Man to s2 (adjacent to She-Hulk at s3) via state manipulation.
	f := state.Fighters["p1-hero"]
	f.Position = "s2"
	state.Fighters["p1-hero"] = f
	state.Turn.StartOfTurnPositions["p1-hero"] = "s2"

	putCardInHand(t, &state, "p1", "spider-man-wall-crawler-1")

	// Attack She-Hulk; PostCombatSpaceID = s1 (same red zone as s2).
	var err error
	state, err = e.SubmitAction(state, "p1", engine.PlayerAction{
		Kind:              engine.ActionKindAttack,
		FighterID:         "p1-hero",
		CardID:            "spider-man-wall-crawler-1",
		TargetFighterID:   "p2-hero",
		PostCombatSpaceID: "s1",
	})
	if err != nil {
		t.Fatalf("attack error = %v", err)
	}
	// She-Hulk declines defense.
	state, err = e.SubmitAction(state, "p2", engine.PlayerAction{
		Kind:    engine.ActionKindDefend,
		Decline: true,
	})
	if err != nil {
		t.Fatalf("defense error = %v", err)
	}
	if got, want := state.Fighters["p1-hero"].Position, "s1"; got != want {
		t.Errorf("Spider-Man position after Wall Crawler = %s, want %s", got, want)
	}
}

// --- cap_combat_damage ---
// Uses a custom catalog with an attack card of value 8 so the 2-damage cap
// is actually triggered (excess = 8 - 3 - 2 = 3 > 0).

// buildMinimalCatalog returns a catalog with enough filler cards (7 per hero)
// so the initial 5-card draw doesn't trigger exhaustion damage, plus the
// specified custom cards.
func buildMinimalCatalog(t *testing.T, spiderCards, sheCards map[string]engine.CardDefinition, spiderDeck, sheDeck []string) engine.Catalog {
	t.Helper()
	demo := content.DemoCatalog()
	cards := make(map[string]engine.CardDefinition)
	for id, c := range spiderCards {
		cards[id] = c
	}
	for id, c := range sheCards {
		cards[id] = c
	}
	// Add filler cards so each deck has ≥7 entries for the initial 5-card draw.
	for i := 1; i <= 7; i++ {
		sid := fmt.Sprintf("sp-fill-%d", i)
		cards[sid] = engine.CardDefinition{ID: sid, Name: "Filler", Type: engine.CardTypeAttack, AllowedFighters: []string{"spider-man"}, Value: 1, Boost: 1}
		shid := fmt.Sprintf("sh-fill-%d", i)
		cards[shid] = engine.CardDefinition{ID: shid, Name: "Filler", Type: engine.CardTypeAttack, AllowedFighters: []string{"she-hulk"}, Value: 1, Boost: 1}
	}
	// Custom cards go first so the initial 5-card draw places them in hand.
	fullSpiderDeck := make([]string, 0, len(spiderDeck)+7)
	fullSpiderDeck = append(fullSpiderDeck, spiderDeck...)
	for i := 1; i <= 7; i++ {
		fullSpiderDeck = append(fullSpiderDeck, fmt.Sprintf("sp-fill-%d", i))
	}
	fullSheDeck := make([]string, 0, len(sheDeck)+7)
	fullSheDeck = append(fullSheDeck, sheDeck...)
	for i := 1; i <= 7; i++ {
		fullSheDeck = append(fullSheDeck, fmt.Sprintf("sh-fill-%d", i))
	}
	return engine.Catalog{
		ID:           "minimal-test",
		Battlefields: demo.Battlefields,
		Heroes: map[string]engine.HeroDefinition{
			"spider-man": {ID: "spider-man", Name: "Spider-Man", AttackType: engine.AttackTypeMelee, Move: 3, Health: 15, Ability: "spidey_sense"},
			"she-hulk":   {ID: "she-hulk", Name: "She-Hulk", AttackType: engine.AttackTypeMelee, Move: 2, Health: 20, Ability: "just_throw_something"},
		},
		Cards: cards,
		Decks: map[string][]string{
			"spider-man": fullSpiderDeck,
			"she-hulk":   fullSheDeck,
		},
	}
}

func buildCapTestCatalog(t *testing.T) engine.Catalog {
	t.Helper()
	return buildMinimalCatalog(t,
		map[string]engine.CardDefinition{
			"web-cap": {
				ID: "web-cap", Name: "Web Cap", Type: engine.CardTypeDefense,
				AllowedFighters: []string{"spider-man"}, Value: 3, Boost: 2,
				Effects: []engine.EffectDefinition{
					{Timing: engine.EffectTimingDuringCombat, Handler: "cap_combat_damage", Value: 2},
				},
			},
		},
		map[string]engine.CardDefinition{
			"big-strike": {
				ID: "big-strike", Name: "Big Strike", Type: engine.CardTypeAttack,
				AllowedFighters: []string{"she-hulk"}, Value: 8, Boost: 1,
			},
		},
		[]string{"web-cap"},
		[]string{"big-strike"},
	)
}

func TestCapCombatDamage(t *testing.T) {
	cat := buildCapTestCatalog(t)
	e, err := engine.New(cat)
	if err != nil {
		t.Fatalf("engine.New error = %v", err)
	}
	state, err := e.CreateMatch(engine.CreateMatchRequest{
		MatchID:           "cap-test-match",
		BattlefieldID:     "demo-sanctum",
		Seed:              1,
		PreserveDeckOrder: true,
		Players: []engine.MatchPlayerSetup{
			{ID: "p1", HeroID: "spider-man"},
			{ID: "p2", HeroID: "she-hulk"},
		},
	})
	if err != nil {
		t.Fatalf("CreateMatch error = %v", err)
	}
	// Move Spider-Man to s2 (adjacent to She-Hulk at s3).
	f := state.Fighters["p1-hero"]
	f.Position = "s2"
	state.Fighters["p1-hero"] = f

	// She-Hulk attacks Spider-Man. big-strike (8) vs web-cap (3, cap=2).
	// Uncapped net = 8-3 = 5; capped to 2.
	// (Turn is p1's, so must advance to p2 first.)

	// Use p1's 2 actions to skip.
	state, err = e.SubmitAction(state, "p1", engine.PlayerAction{Kind: engine.ActionKindManeuver})
	if err != nil {
		t.Fatalf("p1 maneuver error = %v", err)
	}
	state, err = e.SubmitAction(state, "p1", engine.PlayerAction{Kind: engine.ActionKindManeuver})
	if err != nil {
		t.Fatalf("p1 second maneuver error = %v", err)
	}
	// Now p2's turn (she-hulk, start_turn stage because of just_throw_something).
	state, err = e.SubmitAction(state, "p2", engine.PlayerAction{
		Kind:    engine.ActionKindStartTurnAbility,
		Decline: true,
	})
	if err != nil {
		t.Fatalf("p2 start-turn decline error = %v", err)
	}
	// She-Hulk at s3 is adjacent to Spider-Man at s2. Attack.
	state, err = e.SubmitAction(state, "p2", engine.PlayerAction{
		Kind:            engine.ActionKindAttack,
		FighterID:       "p2-hero",
		CardID:          "big-strike",
		TargetFighterID: "p1-hero",
	})
	if err != nil {
		t.Fatalf("attack error = %v", err)
	}
	// Spider-Man defends with web-cap.
	state, err = e.SubmitAction(state, "p1", engine.PlayerAction{
		Kind:   engine.ActionKindDefend,
		CardID: "web-cap",
	})
	if err != nil {
		t.Fatalf("defense error = %v", err)
	}
	got := state.Fighters["p1-hero"].Health
	if want := 15 - 2; got != want {
		t.Errorf("Spider-Man health after capped 8-value attack = %d, want %d", got, want)
	}
}

// --- damage_to_attacker_if_won ---
// Uses an inline catalog with a defense card bearing the handler.

func buildDamageBackTestCatalog(t *testing.T) engine.Catalog {
	t.Helper()
	// counter value=5 > punch value=4: defender wins (combatDamage=0), handler fires.
	return buildMinimalCatalog(t,
		map[string]engine.CardDefinition{
			"counter": {
				ID: "counter", Name: "Counter", Type: engine.CardTypeDefense,
				AllowedFighters: []string{"spider-man"}, Value: 5, Boost: 1,
				Effects: []engine.EffectDefinition{
					{Timing: engine.EffectTimingAfterCombat, Handler: "damage_to_attacker_if_won", Value: 2},
				},
			},
		},
		map[string]engine.CardDefinition{
			"punch": {ID: "punch", Name: "Punch", Type: engine.CardTypeAttack, AllowedFighters: []string{"she-hulk"}, Value: 4, Boost: 1},
		},
		[]string{"counter"},
		[]string{"punch"},
	)
}

func TestDamageToAttackerIfWon(t *testing.T) {
	cat := buildDamageBackTestCatalog(t)
	e, err := engine.New(cat)
	if err != nil {
		t.Fatalf("engine.New error = %v", err)
	}
	state, err := e.CreateMatch(engine.CreateMatchRequest{
		MatchID:           "dmg-back-match",
		BattlefieldID:     "demo-sanctum",
		Seed:              1,
		PreserveDeckOrder: true,
		Players: []engine.MatchPlayerSetup{
			{ID: "p1", HeroID: "spider-man"},
			{ID: "p2", HeroID: "she-hulk"},
		},
	})
	if err != nil {
		t.Fatalf("CreateMatch error = %v", err)
	}
	// Move Spider-Man to s2 adjacent to She-Hulk at s3.
	f := state.Fighters["p1-hero"]
	f.Position = "s2"
	state.Fighters["p1-hero"] = f

	// Advance to She-Hulk's turn.
	state, err = e.SubmitAction(state, "p1", engine.PlayerAction{Kind: engine.ActionKindManeuver})
	if err != nil {
		t.Fatalf("p1 maneuver 1 error = %v", err)
	}
	state, err = e.SubmitAction(state, "p1", engine.PlayerAction{Kind: engine.ActionKindManeuver})
	if err != nil {
		t.Fatalf("p1 maneuver 2 error = %v", err)
	}
	state, err = e.SubmitAction(state, "p2", engine.PlayerAction{Kind: engine.ActionKindStartTurnAbility, Decline: true})
	if err != nil {
		t.Fatalf("p2 start-turn error = %v", err)
	}
	// She-Hulk attacks with punch (value 4). Spider-Man defends with counter (value 5).
	// combatDamage = max(4-5, 0) = 0. attackerWon = false.
	// damage_to_attacker_if_won fires because the defender (card player) won.
	// She-Hulk takes 2 counter damage; Spider-Man takes 0 combat damage.
	state, err = e.SubmitAction(state, "p2", engine.PlayerAction{
		Kind:            engine.ActionKindAttack,
		FighterID:       "p2-hero",
		CardID:          "punch",
		TargetFighterID: "p1-hero",
	})
	if err != nil {
		t.Fatalf("attack error = %v", err)
	}
	state, err = e.SubmitAction(state, "p1", engine.PlayerAction{
		Kind:   engine.ActionKindDefend,
		CardID: "counter",
	})
	if err != nil {
		t.Fatalf("defense error = %v", err)
	}
	// Spider-Man took 0 combat damage (5 - 4 = negative → clamped to 0).
	if got, want := state.Fighters["p1-hero"].Health, 15; got != want {
		t.Errorf("Spider-Man health = %d, want %d (no combat damage)", got, want)
	}
	// She-Hulk took 2 counter damage.
	if got, want := state.Fighters["p2-hero"].Health, 20-2; got != want {
		t.Errorf("She-Hulk health after counter = %d, want %d", got, want)
	}
}

// --- deal_damage_to_adjacent_if_won (Green Energy) ---

func TestDealDamageToAdjacentIfWon(t *testing.T) {
	e, state := newBBMatch(t)
	// Position She-Hulk at s2, Spider-Man at s1 (adjacent; s2 adj = [s1, s3, s5]).
	f1 := state.Fighters["p1-hero"]
	f1.Position = "s1"
	state.Fighters["p1-hero"] = f1
	f2 := state.Fighters["p2-hero"]
	f2.Position = "s2"
	state.Fighters["p2-hero"] = f2
	state.Turn.StartOfTurnPositions["p1-hero"] = "s1"
	state.Turn.StartOfTurnPositions["p2-hero"] = "s2"

	// Skip to p2's turn.
	var err error
	state, err = e.SubmitAction(state, "p1", engine.PlayerAction{Kind: engine.ActionKindManeuver})
	if err != nil {
		t.Fatalf("p1 maneuver error = %v", err)
	}
	state, err = e.SubmitAction(state, "p1", engine.PlayerAction{Kind: engine.ActionKindManeuver})
	if err != nil {
		t.Fatalf("p1 maneuver 2 error = %v", err)
	}
	// She-Hulk start-turn ability.
	state, err = e.SubmitAction(state, "p2", engine.PlayerAction{Kind: engine.ActionKindStartTurnAbility, Decline: true})
	if err != nil {
		t.Fatalf("start-turn error = %v", err)
	}
	// She-Hulk at s2 attacks Spider-Man at s1 (melee, adjacent).
	// Get green-energy into She-Hulk's hand.
	putCardInHand(t, &state, "p2", "she-hulk-green-energy-1")
	spiderManHPBefore := state.Fighters["p1-hero"].Health

	state, err = e.SubmitAction(state, "p2", engine.PlayerAction{
		Kind:            engine.ActionKindAttack,
		FighterID:       "p2-hero",
		CardID:          "she-hulk-green-energy-1",
		TargetFighterID: "p1-hero",
	})
	if err != nil {
		t.Fatalf("attack error = %v", err)
	}
	// Spider-Man declines defense.
	state, err = e.SubmitAction(state, "p1", engine.PlayerAction{Kind: engine.ActionKindDefend, Decline: true})
	if err != nil {
		t.Fatalf("defense error = %v", err)
	}
	// Combat damage = 4-0 = 4. Green Energy also deals 1 to each adjacent fighter.
	// Spider-Man (at s1) is adjacent to She-Hulk (at s2). Total damage to Spider-Man = 4+1 = 5.
	got := state.Fighters["p1-hero"].Health
	if want := spiderManHPBefore - 5; got != want {
		t.Errorf("Spider-Man health after Green Energy = %d, want %d (combat 4 + adjacent 1)", got, want)
	}
}
