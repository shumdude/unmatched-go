// AI-AGENT: Core engine entry points, match setup, and turn-flow orchestration.
// AI-AGENT: Entry points: New, CreateMatch, GetPublicState, SubmitAction, ListAvailableActions.
// AI-AGENT: Coupled with: engine_combat.go, engine_effects.go, engine_helpers.go, types.go.
// AI-AGENT: INVARIANT: SubmitAction always clones state before mutation; errors discard the clone.
//

package engine

import (
	"errors"
	"fmt"
	"math/rand"
	"slices"
	"sort"
)

type Engine struct {
	catalog Catalog
}

func New(catalog Catalog) (*Engine, error) {
	if catalog.ID == "" {
		return nil, errors.New("catalog id is required")
	}
	if len(catalog.Heroes) == 0 || len(catalog.Cards) == 0 || len(catalog.Battlefields) == 0 {
		return nil, errors.New("catalog must include heroes, cards, and battlefields")
	}
	return &Engine{catalog: catalog}, nil
}

func (e *Engine) CreateMatch(req CreateMatchRequest) (MatchState, error) {
	if len(req.Players) != 2 {
		return MatchState{}, errors.New("exactly two players are required")
	}
	if req.MatchID == "" {
		return MatchState{}, errors.New("match id is required")
	}
	battlefield, ok := e.catalog.Battlefields[req.BattlefieldID]
	if !ok {
		return MatchState{}, fmt.Errorf("unknown battlefield %q", req.BattlefieldID)
	}
	seed := req.Seed
	if seed == 0 {
		seed = 1
	}
	state := MatchState{
		ID:           req.MatchID,
		StateVersion: 1,
		CatalogID:    e.catalog.ID,
		Status:       MatchStatusActive,
		Battlefield:  battlefield,
		PlayerOrder:  []string{req.Players[0].ID, req.Players[1].ID},
		Players:      map[string]PlayerState{},
		Fighters:     map[string]FighterState{},
		Random:       RandomState{State: uint64(seed)},
	}
	for index, setup := range req.Players {
		hero, ok := e.catalog.Heroes[setup.HeroID]
		if !ok {
			return MatchState{}, fmt.Errorf("unknown hero %q", setup.HeroID)
		}
		deck, ok := e.catalog.Decks[setup.HeroID]
		if !ok {
			return MatchState{}, fmt.Errorf("missing deck for hero %q", setup.HeroID)
		}
		deckCopy := append([]string(nil), deck...)
		if !req.PreserveDeckOrder {
			rng := rand.New(rand.NewSource(seed + int64(index+1)))
			rng.Shuffle(len(deckCopy), func(i, j int) {
				deckCopy[i], deckCopy[j] = deckCopy[j], deckCopy[i]
			})
		}
		fighterID := fmt.Sprintf("%s-hero", setup.ID)
		player := PlayerState{
			ID:            setup.ID,
			HeroID:        setup.HeroID,
			HeroFighterID: fighterID,
			Deck:          deckCopy,
			FighterIDs:    []string{fighterID},
		}
		state.Players[setup.ID] = player
		state.Fighters[fighterID] = FighterState{
			ID:          fighterID,
			PlayerID:    setup.ID,
			HeroID:      hero.ID,
			CharacterID: hero.ID,
			Name:        hero.Name,
			IsHero:      true,
			AttackType:  hero.AttackType,
			Move:        hero.Move,
			Health:      hero.Health,
			MaxHealth:   hero.Health,
			Position:    battlefield.StartingSpaces[index],
		}
		if err := e.addSidekicks(&state, setup.ID, hero, battlefield.StartingSpaces[index]); err != nil {
			return MatchState{}, err
		}
	}
	e.appendEvent(&state, "match_created", "", map[string]any{
		"battlefieldId": battlefield.ID,
		"players":       state.PlayerOrder,
	})
	for _, playerID := range state.PlayerOrder {
		e.drawCards(&state, playerID, 5, "setup", false)
	}
	e.startTurn(&state, state.PlayerOrder[0], 1)
	return state, nil
}

func (e *Engine) GetPublicState(state MatchState, viewerPlayerID string) PublicState {
	players := make([]PublicPlayerState, 0, len(state.PlayerOrder))
	for _, playerID := range state.PlayerOrder {
		player := state.Players[playerID]
		view := PublicPlayerState{
			ID:            player.ID,
			HeroID:        player.HeroID,
			HeroFighterID: player.HeroFighterID,
			DeckCount:     len(player.Deck),
			HandCount:     len(player.Hand),
			Discard:       append([]string(nil), player.Discard...),
			IsViewer:      playerID == viewerPlayerID,
		}
		if playerID == viewerPlayerID {
			view.Hand = append([]string(nil), player.Hand...)
		}
		players = append(players, view)
	}
	pending := clonePendingAttack(state.PendingAttack)
	if pending != nil && pending.AttackingPlayerID != viewerPlayerID {
		pending.AttackCardID = ""
	}
	return PublicState{
		ID:             state.ID,
		StateVersion:   state.StateVersion,
		Status:         state.Status,
		Battlefield:    state.Battlefield,
		PlayerOrder:    append([]string(nil), state.PlayerOrder...),
		Players:        players,
		Fighters:       cloneFighters(state.Fighters),
		Turn:           cloneTurnState(state.Turn),
		PendingAttack:  pending,
		WinnerPlayerID: state.WinnerPlayerID,
		EventLog:       sanitizePublicEvents(state, viewerPlayerID),
	}
}

func (e *Engine) addSidekicks(state *MatchState, playerID string, hero HeroDefinition, heroSpaceID string) error {
	if len(hero.Sidekicks) == 0 {
		return nil
	}
	player := state.Players[playerID]
	placements, err := e.sidekickSetupSpaces(*state, heroSpaceID, hero.Sidekicks)
	if err != nil {
		return err
	}
	placementIndex := 0
	for _, sidekick := range hero.Sidekicks {
		count := sidekick.Count
		if count <= 0 {
			count = 1
		}
		for copyIndex := 0; copyIndex < count; copyIndex++ {
			fighterID := fmt.Sprintf("%s-%s", playerID, sidekick.ID)
			if count > 1 {
				fighterID = fmt.Sprintf("%s-%s-%d", playerID, sidekick.ID, copyIndex+1)
			}
			state.Fighters[fighterID] = FighterState{
				ID:          fighterID,
				PlayerID:    playerID,
				HeroID:      hero.ID,
				CharacterID: sidekick.ID,
				Name:        sidekick.Name,
				IsHero:      false,
				AttackType:  sidekick.AttackType,
				Move:        hero.Move,
				Health:      sidekick.Health,
				MaxHealth:   sidekick.Health,
				Position:    placements[placementIndex],
			}
			player.FighterIDs = append(player.FighterIDs, fighterID)
			placementIndex++
		}
	}
	state.Players[playerID] = player
	return nil
}

func (e *Engine) sidekickSetupSpaces(state MatchState, heroSpaceID string, sidekicks []SidekickDefinition) ([]string, error) {
	required := 0
	for _, sidekick := range sidekicks {
		count := sidekick.Count
		if count <= 0 {
			count = 1
		}
		required += count
	}
	if required == 0 {
		return nil, nil
	}
	candidates := e.emptySpaces(state, func(spaceID string) bool {
		return spaceID != heroSpaceID && e.shareZone(state, heroSpaceID, spaceID)
	})
	if len(candidates) < required {
		fallback := e.emptySpaces(state, func(spaceID string) bool {
			return spaceID != heroSpaceID && !slices.Contains(candidates, spaceID)
		})
		candidates = append(candidates, fallback...)
	}
	if len(candidates) < required {
		return nil, fmt.Errorf("not enough open spaces to place %d sidekick(s)", required)
	}
	return candidates[:required], nil
}

func (e *Engine) emptySpaces(state MatchState, include func(spaceID string) bool) []string {
	spaceIDs := make([]string, 0, len(state.Battlefield.Spaces))
	for spaceID := range state.Battlefield.Spaces {
		spaceIDs = append(spaceIDs, spaceID)
	}
	sort.Strings(spaceIDs)
	available := make([]string, 0, len(spaceIDs))
	for _, spaceID := range spaceIDs {
		if include != nil && !include(spaceID) {
			continue
		}
		if e.fighterAtSpace(state, spaceID) != nil {
			continue
		}
		available = append(available, spaceID)
	}
	return available
}

func (e *Engine) ListAvailableActions(state MatchState, playerID string) []ActionOption {
	if state.Status == MatchStatusOver {
		return nil
	}
	if state.PendingAttack != nil {
		if state.PendingAttack.DefendingPlayerID != playerID {
			return nil
		}
		return e.listDefenseActions(state, playerID)
	}
	if state.Turn.Stage == TurnStageCleanupDiscard {
		if state.Turn.ActivePlayerID != playerID {
			return nil
		}
		discardCount := len(state.Players[playerID].Hand) - 7
		return []ActionOption{{
			Description: fmt.Sprintf("discard %d card(s) to finish the turn", discardCount),
			Action:      PlayerAction{Kind: ActionKindCleanupDiscard},
		}}
	}
	if state.Turn.ActivePlayerID != playerID {
		return nil
	}
	if state.Turn.Stage == TurnStageStartTurn {
		return e.listStartTurnActions(state, playerID)
	}
	return e.listMainActions(state, playerID)
}

func (e *Engine) SubmitAction(state MatchState, playerID string, action PlayerAction) (MatchState, error) {
	next := state.Clone()
	if next.Status == MatchStatusOver {
		return MatchState{}, errors.New("match is already over")
	}
	var err error
	switch {
	case next.PendingAttack != nil:
		err = e.resolveDefenseAction(&next, playerID, action)
	case next.Turn.Stage == TurnStageCleanupDiscard:
		err = e.handleCleanupDiscard(&next, playerID, action)
	default:
		if next.Turn.ActivePlayerID != playerID {
			return MatchState{}, errors.New("it is not this player's turn")
		}
		switch next.Turn.Stage {
		case TurnStageStartTurn:
			err = e.handleStartTurnAction(&next, playerID, action)
		case TurnStageMain:
			err = e.handleMainAction(&next, playerID, action)
		default:
			err = fmt.Errorf("unsupported turn stage %q", next.Turn.Stage)
		}
	}
	if err != nil {
		return MatchState{}, err
	}
	next.StateVersion++
	return next, nil
}

func (e *Engine) handleStartTurnAction(state *MatchState, playerID string, action PlayerAction) error {
	if action.Kind != ActionKindStartTurnAbility {
		return errors.New("start-turn ability must be resolved before normal actions")
	}
	hero := state.Fighters[state.Players[playerID].HeroFighterID]
	heroDef := e.catalog.Heroes[hero.HeroID]
	if heroDef.Ability != "just_throw_something" {
		state.Turn.Stage = TurnStageMain
		state.Turn.StartTurnResolved = true
		return nil
	}
	if action.Decline {
		state.Turn.Stage = TurnStageMain
		state.Turn.StartTurnResolved = true
		e.appendEvent(state, "start_turn_ability_declined", playerID, map[string]any{
			"fighterId": hero.ID,
			"ability":   heroDef.Ability,
		})
		return nil
	}
	card, err := e.requireCardInHand(state, playerID, action.CardID)
	if err != nil {
		return err
	}
	target, ok := state.Fighters[action.TargetFighterID]
	if !ok || target.Defeated {
		return errors.New("invalid start-turn target")
	}
	if !e.shareZone(*state, hero.Position, target.Position) {
		return errors.New("start-turn target must be in the acting hero's zone")
	}
	e.moveCardFromHandToDiscard(state, playerID, card.ID)
	e.appendEvent(state, "start_turn_ability_used", playerID, map[string]any{
		"ability":         heroDef.Ability,
		"discardedCardId": card.ID,
		"targetFighterId": target.ID,
		"damage":          card.Boost,
	})
	e.applyDamage(state, target.ID, card.Boost, "just_throw_something")
	state.Turn.Stage = TurnStageMain
	state.Turn.StartTurnResolved = true
	return nil
}

func (e *Engine) handleMainAction(state *MatchState, playerID string, action PlayerAction) error {
	switch action.Kind {
	case ActionKindManeuver:
		return e.handleManeuver(state, playerID, action)
	case ActionKindScheme:
		return e.handleScheme(state, playerID, action)
	case ActionKindAttack:
		return e.handleAttack(state, playerID, action)
	default:
		return fmt.Errorf("unsupported action %q", action.Kind)
	}
}

func (e *Engine) handleManeuver(state *MatchState, playerID string, action PlayerAction) error {
	state.Turn.ActionsRemaining--
	e.appendEvent(state, "action_committed", playerID, map[string]any{"kind": action.Kind})
	// Boost draw: empty deck yields 0 movement boost with no exhaustion penalty.
	e.drawCards(state, playerID, 1, "maneuver", true)
	if state.Status == MatchStatusOver {
		return nil
	}
	boost := 0
	if action.BoostCardID != "" {
		card, err := e.requireCardInHand(state, playerID, action.BoostCardID)
		if err != nil {
			return err
		}
		e.moveCardFromHandToDiscard(state, playerID, card.ID)
		boost = card.Boost
		e.appendEvent(state, "movement_boosted", playerID, map[string]any{
			"cardId":     card.ID,
			"boostValue": card.Boost,
		})
	}
	seen := map[string]bool{}
	for _, movement := range action.Movements {
		if seen[movement.FighterID] {
			return errors.New("fighter movement specified more than once")
		}
		seen[movement.FighterID] = true
		fighter, ok := state.Fighters[movement.FighterID]
		if !ok || fighter.Defeated || fighter.PlayerID != playerID {
			return errors.New("invalid fighter for movement")
		}
		if state.Turn.CannotLeave[fighter.ID] && len(movement.Path) > 0 {
			return fmt.Errorf("%s cannot leave its space this turn", fighter.Name)
		}
		maxMovement := fighter.Move + boost
		if len(movement.Path) > maxMovement {
			return fmt.Errorf("%s cannot move %d spaces with max movement %d", fighter.Name, len(movement.Path), maxMovement)
		}
		current := fighter.Position
		for stepIndex, destination := range movement.Path {
			if _, ok := state.Battlefield.Spaces[destination]; !ok {
				return fmt.Errorf("unknown space %q", destination)
			}
			if !e.areAdjacent(*state, current, destination) {
				return fmt.Errorf("%s cannot move from %s to non-adjacent space %s", fighter.Name, current, destination)
			}
			occupant := e.fighterAtSpace(*state, destination)
			isFinalStep := stepIndex == len(movement.Path)-1
			if occupant != nil {
				if occupant.PlayerID != playerID {
					return fmt.Errorf("%s cannot move through opposing fighter %s", fighter.Name, occupant.Name)
				}
				if isFinalStep {
					return fmt.Errorf("%s cannot end movement in occupied space %s", fighter.Name, destination)
				}
			}
			current = destination
		}
		if current != fighter.Position {
			fighter.Position = current
			state.Fighters[fighter.ID] = fighter
			e.appendEvent(state, "fighter_moved", playerID, map[string]any{
				"fighterId": fighter.ID,
				"spaceId":   current,
			})
		}
	}
	e.completeAction(state)
	return nil
}

func (e *Engine) handleScheme(state *MatchState, playerID string, action PlayerAction) error {
	// Pre-validate effect preconditions before any state mutation so a failed
	// check does not consume the action or remove the card from hand.
	if card, ok := e.catalog.Cards[action.CardID]; ok {
		for _, eff := range card.Effects {
			if eff.Handler == "damage_friendly_fighter" && eff.FighterID != "" {
				if !e.hasFriendlyFighterAlive(*state, playerID, eff.FighterID) {
					return fmt.Errorf("cannot play %s: %s is not available", card.Name, eff.FighterID)
				}
			}
		}
	}

	state.Turn.ActionsRemaining--
	e.appendEvent(state, "action_committed", playerID, map[string]any{"kind": action.Kind})
	card, err := e.requireCardInHand(state, playerID, action.CardID)
	if err != nil {
		return err
	}
	if card.Type != CardTypeScheme {
		return errors.New("selected card is not a scheme")
	}
	fighter, ok := state.Fighters[action.FighterID]
	if !ok || fighter.Defeated || fighter.PlayerID != playerID {
		return errors.New("invalid fighter for scheme")
	}
	if !e.cardAllowedForFighter(card, fighter) {
		return errors.New("scheme card cannot be played by that fighter")
	}
	e.removeCardFromHand(state, playerID, card.ID)
	e.appendEvent(state, "scheme_played", playerID, map[string]any{
		"fighterId": fighter.ID,
		"cardId":    card.ID,
	})
	for _, effect := range card.Effects {
		if effect.Timing != EffectTimingResolve {
			continue
		}
		if err := e.applyEffect(state, effect, playerID, fighter.ID, action.PostCombatSpaceID); err != nil {
			return err
		}
	}
	e.addCardToDiscard(state, playerID, card.ID)
	e.appendEvent(state, "card_discarded", playerID, map[string]any{"cardId": card.ID})
	e.completeAction(state)
	return nil
}

func (e *Engine) completeAction(state *MatchState) {
	if state.Status == MatchStatusOver {
		return
	}
	if state.Turn.ActionsRemaining > 0 {
		state.Turn.Stage = TurnStageMain
		return
	}
	activePlayer := state.Players[state.Turn.ActivePlayerID]
	if len(activePlayer.Hand) > 7 {
		state.Turn.Stage = TurnStageCleanupDiscard
		return
	}
	e.endTurn(state)
}

func (e *Engine) handleCleanupDiscard(state *MatchState, playerID string, action PlayerAction) error {
	if playerID != state.Turn.ActivePlayerID {
		return errors.New("only the active player can discard down to hand limit")
	}
	if action.Kind != ActionKindCleanupDiscard {
		return errors.New("cleanup discard is required")
	}
	discardCount := len(state.Players[playerID].Hand) - 7
	if discardCount <= 0 {
		e.endTurn(state)
		return nil
	}
	if len(action.CardIDs) != discardCount {
		return fmt.Errorf("must discard exactly %d card(s)", discardCount)
	}
	for _, cardID := range action.CardIDs {
		if _, err := e.requireCardInHand(state, playerID, cardID); err != nil {
			return err
		}
	}
	for _, cardID := range action.CardIDs {
		e.moveCardFromHandToDiscard(state, playerID, cardID)
		e.appendEvent(state, "card_discarded", playerID, map[string]any{"cardId": cardID})
	}
	e.endTurn(state)
	return nil
}

func (e *Engine) endTurn(state *MatchState) {
	endingPlayer := state.Turn.ActivePlayerID
	e.appendEvent(state, "turn_ended", endingPlayer, map[string]any{"turn": state.Turn.Number})
	nextPlayer := e.otherPlayerID(*state, endingPlayer)
	e.startTurn(state, nextPlayer, state.Turn.Number+1)
}

func (e *Engine) startTurn(state *MatchState, playerID string, turnNumber int) {
	positions := map[string]string{}
	for fighterID, fighter := range state.Fighters {
		positions[fighterID] = fighter.Position
	}
	state.Turn = TurnState{
		Number:               turnNumber,
		ActivePlayerID:       playerID,
		ActionsRemaining:     2,
		Stage:                TurnStageMain,
		StartOfTurnPositions: positions,
		StartTurnResolved:    false,
		AttackBonuses:        map[string]int{},
		CannotLeave:          map[string]bool{},
	}
	hero := state.Fighters[state.Players[playerID].HeroFighterID]
	if e.catalog.Heroes[hero.HeroID].Ability == "just_throw_something" {
		state.Turn.Stage = TurnStageStartTurn
	}
	e.appendEvent(state, "turn_started", playerID, map[string]any{"turn": turnNumber})
}

func (e *Engine) listStartTurnActions(state MatchState, playerID string) []ActionOption {
	player := state.Players[playerID]
	hero := state.Fighters[player.HeroFighterID]
	targets := e.fightersInZone(state, hero.Position)
	options := []ActionOption{{
		Description: "decline the start-turn ability",
		Action: PlayerAction{
			Kind:    ActionKindStartTurnAbility,
			Decline: true,
		},
	}}
	for _, cardID := range player.Hand {
		card := e.catalog.Cards[cardID]
		for _, target := range targets {
			options = append(options, ActionOption{
				Description: fmt.Sprintf("discard %s to damage %s for %d", card.Name, target.Name, card.Boost),
				Action: PlayerAction{
					Kind:            ActionKindStartTurnAbility,
					CardID:          cardID,
					TargetFighterID: target.ID,
				},
			})
		}
	}
	return options
}

func (e *Engine) listMainActions(state MatchState, playerID string) []ActionOption {
	player := state.Players[playerID]
	options := []ActionOption{{
		Description: "take a maneuver action",
		Action:      PlayerAction{Kind: ActionKindManeuver},
	}}
	activeFighters := e.liveFightersForPlayer(state, playerID)
	targets := e.liveOpposingFighters(state, playerID)
	for _, cardID := range player.Hand {
		card := e.catalog.Cards[cardID]
		switch card.Type {
		case CardTypeScheme:
			for _, fighter := range activeFighters {
				if !e.cardAllowedForFighter(card, fighter) {
					continue
				}
				options = append(options, ActionOption{
					Description: fmt.Sprintf("play scheme %s with %s", card.Name, fighter.Name),
					Action: PlayerAction{
						Kind:      ActionKindScheme,
						FighterID: fighter.ID,
						CardID:    cardID,
					},
				})
			}
		case CardTypeAttack, CardTypeVersatile:
			for _, attacker := range activeFighters {
				if !e.cardAllowedForFighter(card, attacker) {
					continue
				}
				for _, fighter := range targets {
					if !e.isValidTarget(state, attacker, fighter) {
						continue
					}
					options = append(options, ActionOption{
						Description: fmt.Sprintf("attack %s with %s using %s", fighter.Name, card.Name, attacker.Name),
						Action: PlayerAction{
							Kind:            ActionKindAttack,
							FighterID:       attacker.ID,
							CardID:          cardID,
							TargetFighterID: fighter.ID,
						},
					})
				}
			}
		}
	}
	return options
}

func (e *Engine) listDefenseActions(state MatchState, playerID string) []ActionOption {
	player := state.Players[playerID]
	options := []ActionOption{{
		Description: "decline to play a defense card",
		Action: PlayerAction{
			Kind:    ActionKindDefend,
			Decline: true,
		},
	}}
	defender := state.Fighters[state.PendingAttack.DefenderFighterID]
	for _, cardID := range player.Hand {
		card := e.catalog.Cards[cardID]
		if card.Type != CardTypeDefense && card.Type != CardTypeVersatile {
			continue
		}
		if !e.cardAllowedForFighter(card, defender) {
			continue
		}
		options = append(options, ActionOption{
			Description: fmt.Sprintf("defend with %s", card.Name),
			Action: PlayerAction{
				Kind:   ActionKindDefend,
				CardID: cardID,
			},
		})
	}
	return options
}
