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
		e.drawCards(&state, playerID, 5, "setup")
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
	e.drawCards(state, playerID, 1, "maneuver")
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

func (e *Engine) handleAttack(state *MatchState, playerID string, action PlayerAction) error {
	state.Turn.ActionsRemaining--
	e.appendEvent(state, "action_committed", playerID, map[string]any{"kind": action.Kind})
	attacker, ok := state.Fighters[action.FighterID]
	if !ok || attacker.Defeated || attacker.PlayerID != playerID {
		return errors.New("invalid attacking fighter")
	}
	defender, ok := state.Fighters[action.TargetFighterID]
	if !ok || defender.Defeated || defender.PlayerID == playerID {
		return errors.New("invalid defending fighter")
	}
	card, err := e.requireCardInHand(state, playerID, action.CardID)
	if err != nil {
		return err
	}
	if card.Type != CardTypeAttack && card.Type != CardTypeVersatile {
		return errors.New("selected card cannot be used to attack")
	}
	if !e.cardAllowedForFighter(card, attacker) {
		return errors.New("attack card cannot be used by that fighter")
	}
	if !e.isValidTarget(*state, attacker, defender) {
		return errors.New("target is not legal for this attack")
	}
	e.removeCardFromHand(state, playerID, card.ID)
	pending := &PendingAttack{
		AttackingPlayerID: playerID,
		DefendingPlayerID: defender.PlayerID,
		AttackerFighterID: attacker.ID,
		DefenderFighterID: defender.ID,
		AttackCardID:      card.ID,
		PostCombatSpaceID: action.PostCombatSpaceID,
	}
	if defender.HeroID == "spider-man" && defender.IsHero {
		pending.AnnouncedValue = card.Value
		e.appendEvent(state, "attack_value_announced", playerID, map[string]any{
			"targetFighterId": defender.ID,
			"value":           card.Value,
		})
	}
	state.PendingAttack = pending
	state.Turn.Stage = TurnStageAwaitDefense
	e.appendEvent(state, "attack_declared", playerID, map[string]any{
		"attackerFighterId": attacker.ID,
		"defenderFighterId": defender.ID,
		"cardId":            card.ID,
	})
	return nil
}

func (e *Engine) resolveDefenseAction(state *MatchState, playerID string, action PlayerAction) error {
	if state.PendingAttack == nil {
		return errors.New("no attack is awaiting defense")
	}
	if playerID != state.PendingAttack.DefendingPlayerID {
		return errors.New("only the defending player can respond")
	}
	if action.Kind != ActionKindDefend {
		return errors.New("defending player must resolve the defense choice")
	}
	defenseCardID := ""
	if !action.Decline && action.CardID != "" {
		card, err := e.requireCardInHand(state, playerID, action.CardID)
		if err != nil {
			return err
		}
		if card.Type != CardTypeDefense && card.Type != CardTypeVersatile {
			return errors.New("selected card cannot be used to defend")
		}
		defender := state.Fighters[state.PendingAttack.DefenderFighterID]
		if !e.cardAllowedForFighter(card, defender) {
			return errors.New("defense card cannot be used by that fighter")
		}
		e.removeCardFromHand(state, playerID, card.ID)
		defenseCardID = card.ID
	}
	if defenseCardID == "" {
		e.appendEvent(state, "defense_declined", playerID, nil)
	} else {
		e.appendEvent(state, "defense_chosen", playerID, map[string]any{"cardId": defenseCardID})
	}
	pending := *state.PendingAttack
	state.PendingAttack = nil
	if err := e.resolveCombat(state, pending, defenseCardID); err != nil {
		return err
	}
	if state.Status == MatchStatusActive {
		e.completeAction(state)
	}
	return nil
}

func (e *Engine) resolveCombat(state *MatchState, pending PendingAttack, defenseCardID string) error {
	attacker := state.Fighters[pending.AttackerFighterID]
	defender := state.Fighters[pending.DefenderFighterID]
	attackCard := e.catalog.Cards[pending.AttackCardID]
	var defenseCard CardDefinition
	if defenseCardID != "" {
		defenseCard = e.catalog.Cards[defenseCardID]
	}
	attackValue := attackCard.Value + state.Turn.AttackBonuses[attacker.ID]
	defenseValue := 0
	if defenseCardID != "" {
		defenseValue = defenseCard.Value
	}
	e.appendEvent(state, "combat_cards_revealed", pending.AttackingPlayerID, map[string]any{
		"attackCardId":  attackCard.ID,
		"defenseCardId": defenseCardID,
	})
	for _, effect := range defenseCard.Effects {
		if effect.Timing != EffectTimingImmediately {
			continue
		}
		if err := e.applyCombatEffect(state, effect, defender.ID, attacker.ID, &attackValue, &defenseValue, pending); err != nil {
			return err
		}
	}
	for _, effect := range attackCard.Effects {
		if effect.Timing != EffectTimingImmediately {
			continue
		}
		if err := e.applyCombatEffect(state, effect, attacker.ID, defender.ID, &attackValue, &defenseValue, pending); err != nil {
			return err
		}
	}
	for _, effect := range defenseCard.Effects {
		if effect.Timing != EffectTimingDuringCombat {
			continue
		}
		if err := e.applyCombatEffect(state, effect, defender.ID, attacker.ID, &attackValue, &defenseValue, pending); err != nil {
			return err
		}
	}
	for _, effect := range attackCard.Effects {
		if effect.Timing != EffectTimingDuringCombat {
			continue
		}
		if err := e.applyCombatEffect(state, effect, attacker.ID, defender.ID, &attackValue, &defenseValue, pending); err != nil {
			return err
		}
	}
	combatDamage := attackValue - defenseValue
	if combatDamage < 0 {
		combatDamage = 0
	}
	if combatDamage > 0 {
		e.applyDamage(state, defender.ID, combatDamage, "combat")
	}
	attackerWon := combatDamage > 0
	e.appendEvent(state, "combat_resolved", pending.AttackingPlayerID, map[string]any{
		"attackerId":   attacker.ID,
		"defenderId":   defender.ID,
		"attackValue":  attackValue,
		"defenseValue": defenseValue,
		"combatDamage": combatDamage,
		"attackerWon":  attackerWon,
	})
	if state.Status == MatchStatusActive {
		for _, effect := range defenseCard.Effects {
			if effect.Timing != EffectTimingAfterCombat {
				continue
			}
			if err := e.applyAfterCombatEffect(state, effect, defender.ID, attacker.ID, combatDamage, false, pending); err != nil {
				return err
			}
		}
		for _, effect := range attackCard.Effects {
			if effect.Timing != EffectTimingAfterCombat {
				continue
			}
			if err := e.applyAfterCombatEffect(state, effect, attacker.ID, defender.ID, combatDamage, attackerWon, pending); err != nil {
				return err
			}
		}
	}
	e.addCardToDiscard(state, pending.AttackingPlayerID, attackCard.ID)
	e.appendEvent(state, "card_discarded", pending.AttackingPlayerID, map[string]any{"cardId": attackCard.ID})
	if defenseCardID != "" {
		e.addCardToDiscard(state, pending.DefendingPlayerID, defenseCard.ID)
		e.appendEvent(state, "card_discarded", pending.DefendingPlayerID, map[string]any{"cardId": defenseCard.ID})
	}
	return nil
}

// applyEffect handles resolve-timing effects (scheme cards).
// targetSpaceID carries the player's chosen destination for place_fighter_in_zone
// effects; it comes from PlayerAction.PostCombatSpaceID on the scheme action.
func (e *Engine) applyEffect(state *MatchState, effect EffectDefinition, actingPlayerID, actingFighterID, targetSpaceID string) error {
	switch effect.Handler {
	case "attack_bonus_this_turn":
		state.Turn.AttackBonuses[actingFighterID] += effect.Value
		e.appendEvent(state, "attack_bonus_applied", actingPlayerID, map[string]any{
			"fighterId": actingFighterID,
			"value":     effect.Value,
		})
	case "draw_cards":
		e.drawCards(state, actingPlayerID, effect.Value, effect.Handler)
	case "gain_actions":
		state.Turn.ActionsRemaining += effect.Value
		e.appendEvent(state, "actions_gained", actingPlayerID, map[string]any{"value": effect.Value})
	case "recover_health":
		fighter := state.Fighters[actingFighterID]
		healed := min(effect.Value, fighter.MaxHealth-fighter.Health)
		if healed > 0 {
			fighter.Health += healed
			state.Fighters[actingFighterID] = fighter
			e.appendEvent(state, "health_recovered", actingPlayerID, map[string]any{
				"fighterId": actingFighterID,
				"amount":    healed,
			})
		}
	case "place_fighter_in_zone":
		if targetSpaceID == "" {
			return nil // player did not supply a destination; treat as no-op
		}
		if err := e.placeFighterInZone(state, actingFighterID, actingPlayerID, targetSpaceID); err != nil {
			return err
		}
	case "damage_to_attacker_if_won":
		// Generic handler: deal effect.Value damage to the acting fighter's
		// current opponent. Used by cards with "after combat: if you won,
		// deal X damage". Guarded by attackerWon in the after-combat path;
		// calling this here (resolve) is a programming error.
		return fmt.Errorf("damage_to_attacker_if_won is an after-combat handler, not a resolve handler")
	default:
		return fmt.Errorf("unsupported resolve effect handler %q", effect.Handler)
	}
	return nil
}

func (e *Engine) applyCombatEffect(state *MatchState, effect EffectDefinition, actingFighterID, opposingFighterID string, attackValue, defenseValue *int, pending PendingAttack) error {
	actingFighter := state.Fighters[actingFighterID]
	switch effect.Handler {
	case "cannot_leave_if_adjacent":
		opposing := state.Fighters[opposingFighterID]
		if e.areAdjacent(*state, actingFighter.Position, opposing.Position) {
			state.Turn.CannotLeave[opposing.ID] = true
			e.appendEvent(state, "movement_restricted", actingFighter.PlayerID, map[string]any{
				"fighterId": opposing.ID,
				"reason":    effect.Handler,
			})
		}
	case "value_if_started_elsewhere":
		startSpace := state.Turn.StartOfTurnPositions[actingFighterID]
		if startSpace != "" && startSpace != actingFighter.Position {
			if pending.AttackerFighterID == actingFighterID {
				*attackValue = effect.Value
			} else {
				*defenseValue = effect.Value
			}
			e.appendEvent(state, "card_value_replaced", actingFighter.PlayerID, map[string]any{
				"fighterId": actingFighterID,
				"value":     effect.Value,
			})
		}
	case "cap_combat_damage":
		// During combat: the acting fighter cannot take more than effect.Value
		// combat damage. Implemented as a defender-side ceiling on the damage
		// margin; only applies when the acting fighter is the defender.
		if pending.DefenderFighterID == actingFighterID {
			excess := *attackValue - *defenseValue - effect.Value
			if excess > 0 {
				*defenseValue += excess
				e.appendEvent(state, "combat_damage_capped", actingFighter.PlayerID, map[string]any{
					"fighterId": actingFighterID,
					"cap":       effect.Value,
				})
			}
		}
	case "cancel_effects_if_adjacent":
		// Immediately: if acting fighter is adjacent to opposing fighter,
		// clear all non-combat effects from the opposing card. Implemented
		// as a no-op at the engine level until a full effect-queue model is
		// in place; left here so the handler name is recognised.
	default:
		return fmt.Errorf("unsupported combat effect handler %q", effect.Handler)
	}
	return nil
}

func (e *Engine) applyAfterCombatEffect(state *MatchState, effect EffectDefinition, actingFighterID, opposingFighterID string, combatDamage int, attackerWon bool, pending PendingAttack) error {
	actingFighter := state.Fighters[actingFighterID]
	switch effect.Handler {
	case "draw_cards_equal_combat_damage":
		e.drawCards(state, actingFighter.PlayerID, combatDamage, effect.Handler)
	case "discard_random_if_damage_threshold":
		if combatDamage >= effect.Threshold {
			e.discardRandomCards(state, state.Fighters[opposingFighterID].PlayerID, effect.Value)
		}
	case "move_in_zone_if_won":
		if !attackerWon || pending.PostCombatSpaceID == "" {
			return nil
		}
		if state.Turn.CannotLeave[actingFighterID] && pending.PostCombatSpaceID != actingFighter.Position {
			e.appendEvent(state, "movement_prevented", actingFighter.PlayerID, map[string]any{
				"fighterId": actingFighterID,
				"reason":    "cannot_leave",
			})
			return nil
		}
		if _, ok := state.Battlefield.Spaces[pending.PostCombatSpaceID]; !ok {
			return fmt.Errorf("unknown post-combat destination %q", pending.PostCombatSpaceID)
		}
		if !e.shareZone(*state, actingFighter.Position, pending.PostCombatSpaceID) {
			return errors.New("post-combat destination must be in the fighter's zone")
		}
		occupant := e.fighterAtSpace(*state, pending.PostCombatSpaceID)
		if occupant != nil && occupant.ID != actingFighterID {
			return errors.New("post-combat destination is occupied")
		}
		actingFighter.Position = pending.PostCombatSpaceID
		state.Fighters[actingFighterID] = actingFighter
		e.appendEvent(state, "fighter_placed", actingFighter.PlayerID, map[string]any{
			"fighterId": actingFighterID,
			"spaceId":   pending.PostCombatSpaceID,
		})
	case "place_fighter_in_zone":
		// After combat: place the acting fighter in any space in their zone.
		// No win condition — always fires when PostCombatSpaceID is supplied.
		if pending.PostCombatSpaceID == "" {
			return nil
		}
		if state.Turn.CannotLeave[actingFighterID] && pending.PostCombatSpaceID != actingFighter.Position {
			e.appendEvent(state, "movement_prevented", actingFighter.PlayerID, map[string]any{
				"fighterId": actingFighterID,
				"reason":    "cannot_leave",
			})
			return nil
		}
		if err := e.placeFighterInZone(state, actingFighterID, actingFighter.PlayerID, pending.PostCombatSpaceID); err != nil {
			return err
		}
	case "damage_to_attacker_if_won":
		// After combat: if the card player won the exchange, deal effect.Value
		// damage to the opposing fighter.
		//   Attack card:  fires when attackerWon == true  (attacker dealt damage)
		//   Defense card: fires when attackerWon == false (defender blocked all damage)
		cardPlayerIsAttacker := pending.AttackerFighterID == actingFighterID
		cardPlayerWon := cardPlayerIsAttacker == attackerWon
		if !cardPlayerWon {
			return nil
		}
		e.applyDamage(state, opposingFighterID, effect.Value, "damage_to_attacker_if_won")
	case "deal_damage_to_adjacent_if_won":
		// After combat: if won, deal 1 damage to each fighter adjacent to
		// the acting fighter (source: Green Energy).
		if !attackerWon {
			return nil
		}
		for _, f := range e.orderedFighters(*state) {
			if f.ID == actingFighterID || f.Defeated {
				continue
			}
			if e.areAdjacent(*state, actingFighter.Position, f.Position) {
				e.applyDamage(state, f.ID, 1, "deal_damage_to_adjacent_if_won")
				if state.Status == MatchStatusOver {
					return nil
				}
			}
		}
	default:
		return fmt.Errorf("unsupported after-combat effect handler %q", effect.Handler)
	}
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

func (e *Engine) requireCardInHand(state *MatchState, playerID, cardID string) (CardDefinition, error) {
	player := state.Players[playerID]
	if !slices.Contains(player.Hand, cardID) {
		return CardDefinition{}, fmt.Errorf("card %q is not in hand", cardID)
	}
	card, ok := e.catalog.Cards[cardID]
	if !ok {
		return CardDefinition{}, fmt.Errorf("unknown card %q", cardID)
	}
	return card, nil
}

func (e *Engine) removeCardFromHand(state *MatchState, playerID, cardID string) {
	player := state.Players[playerID]
	for index, current := range player.Hand {
		if current != cardID {
			continue
		}
		player.Hand = append(player.Hand[:index], player.Hand[index+1:]...)
		state.Players[playerID] = player
		return
	}
}

func (e *Engine) addCardToDiscard(state *MatchState, playerID, cardID string) {
	player := state.Players[playerID]
	player.Discard = append(player.Discard, cardID)
	state.Players[playerID] = player
}

func (e *Engine) moveCardFromHandToDiscard(state *MatchState, playerID, cardID string) {
	e.removeCardFromHand(state, playerID, cardID)
	e.addCardToDiscard(state, playerID, cardID)
}

func (e *Engine) drawCards(state *MatchState, playerID string, count int, reason string) {
	for draw := 0; draw < count; draw++ {
		player := state.Players[playerID]
		if len(player.Deck) == 0 {
			e.appendEvent(state, "exhaustion_triggered", playerID, map[string]any{"reason": reason})
			for _, fighterID := range player.FighterIDs {
				if state.Fighters[fighterID].Defeated {
					continue
				}
				e.applyDamage(state, fighterID, 2, "exhaustion")
			}
			if state.Status == MatchStatusOver {
				return
			}
			continue
		}
		cardID := player.Deck[0]
		player.Deck = player.Deck[1:]
		player.Hand = append(player.Hand, cardID)
		state.Players[playerID] = player
		e.appendEvent(state, "card_drawn", playerID, map[string]any{
			"cardId": cardID,
			"reason": reason,
		})
	}
}

func (e *Engine) discardRandomCards(state *MatchState, playerID string, count int) {
	player := state.Players[playerID]
	for i := 0; i < count && len(player.Hand) > 0; i++ {
		index := e.nextRandomIndex(state, len(player.Hand))
		cardID := player.Hand[index]
		player.Hand = append(player.Hand[:index], player.Hand[index+1:]...)
		player.Discard = append(player.Discard, cardID)
		e.appendEvent(state, "random_card_discarded", playerID, map[string]any{"cardId": cardID})
	}
	state.Players[playerID] = player
}

func (e *Engine) nextRandomIndex(state *MatchState, limit int) int {
	if state.Random.State == 0 {
		state.Random.State = 1
	}
	state.Random.State = state.Random.State*6364136223846793005 + 1442695040888963407
	return int((state.Random.State >> 1) % uint64(limit))
}

func (e *Engine) cardAllowedForFighter(card CardDefinition, fighter FighterState) bool {
	if len(card.AllowedFighters) == 0 {
		return false
	}
	return slices.Contains(card.AllowedFighters, "any") || slices.Contains(card.AllowedFighters, fighter.CharacterID)
}

func (e *Engine) isValidTarget(state MatchState, attacker, defender FighterState) bool {
	if attacker.AttackType == AttackTypeMelee {
		return e.areAdjacent(state, attacker.Position, defender.Position)
	}
	return e.areAdjacent(state, attacker.Position, defender.Position) || e.shareZone(state, attacker.Position, defender.Position)
}

func (e *Engine) areAdjacent(state MatchState, from, to string) bool {
	space, ok := state.Battlefield.Spaces[from]
	if !ok {
		return false
	}
	return slices.Contains(space.Adjacent, to)
}

func (e *Engine) shareZone(state MatchState, left, right string) bool {
	leftSpace, leftOK := state.Battlefield.Spaces[left]
	rightSpace, rightOK := state.Battlefield.Spaces[right]
	if !leftOK || !rightOK {
		return false
	}
	for _, zone := range leftSpace.Zones {
		if slices.Contains(rightSpace.Zones, zone) {
			return true
		}
	}
	return false
}

func (e *Engine) fightersInZone(state MatchState, origin string) []FighterState {
	fighters := make([]FighterState, 0, len(state.Fighters))
	for _, fighter := range e.orderedFighters(state) {
		if fighter.Defeated {
			continue
		}
		if e.shareZone(state, origin, fighter.Position) {
			fighters = append(fighters, fighter)
		}
	}
	return fighters
}

func (e *Engine) liveFightersForPlayer(state MatchState, playerID string) []FighterState {
	fighters := make([]FighterState, 0, len(state.Players[playerID].FighterIDs))
	for _, fighterID := range state.Players[playerID].FighterIDs {
		fighter := state.Fighters[fighterID]
		if fighter.Defeated {
			continue
		}
		fighters = append(fighters, fighter)
	}
	return fighters
}

func (e *Engine) liveOpposingFighters(state MatchState, playerID string) []FighterState {
	fighters := make([]FighterState, 0, len(state.Fighters))
	for _, candidatePlayerID := range state.PlayerOrder {
		if candidatePlayerID == playerID {
			continue
		}
		fighters = append(fighters, e.liveFightersForPlayer(state, candidatePlayerID)...)
	}
	return fighters
}

func (e *Engine) orderedFighters(state MatchState) []FighterState {
	fighters := make([]FighterState, 0, len(state.Fighters))
	for _, playerID := range state.PlayerOrder {
		player := state.Players[playerID]
		for _, fighterID := range player.FighterIDs {
			fighters = append(fighters, state.Fighters[fighterID])
		}
	}
	return fighters
}

func (e *Engine) fighterAtSpace(state MatchState, spaceID string) *FighterState {
	for _, fighter := range state.Fighters {
		if fighter.Defeated {
			continue
		}
		if fighter.Position == spaceID {
			copy := fighter
			return &copy
		}
	}
	return nil
}

// placeFighterInZone moves a fighter to spaceID after validating that the
// target space is in the same zone as the fighter's current position and is
// not occupied by another fighter.
func (e *Engine) placeFighterInZone(state *MatchState, fighterID, playerID, spaceID string) error {
	if _, ok := state.Battlefield.Spaces[spaceID]; !ok {
		return fmt.Errorf("place_fighter_in_zone: unknown space %q", spaceID)
	}
	fighter := state.Fighters[fighterID]
	if !e.shareZone(*state, fighter.Position, spaceID) {
		return fmt.Errorf("place_fighter_in_zone: space %q is not in the fighter's zone", spaceID)
	}
	occupant := e.fighterAtSpace(*state, spaceID)
	if occupant != nil && occupant.ID != fighterID {
		return fmt.Errorf("place_fighter_in_zone: space %q is occupied", spaceID)
	}
	fighter.Position = spaceID
	state.Fighters[fighterID] = fighter
	e.appendEvent(state, "fighter_placed", playerID, map[string]any{
		"fighterId": fighterID,
		"spaceId":   spaceID,
	})
	return nil
}

func (e *Engine) applyDamage(state *MatchState, fighterID string, amount int, reason string) {
	fighter := state.Fighters[fighterID]
	if fighter.Defeated || amount <= 0 {
		return
	}
	fighter.Health -= amount
	if fighter.Health < 0 {
		fighter.Health = 0
	}
	state.Fighters[fighterID] = fighter
	e.appendEvent(state, "damage_dealt", fighter.PlayerID, map[string]any{
		"fighterId": fighterID,
		"amount":    amount,
		"reason":    reason,
	})
	if fighter.Health > 0 {
		return
	}
	fighter.Defeated = true
	fighter.Position = ""
	state.Fighters[fighterID] = fighter
	e.appendEvent(state, "fighter_defeated", fighter.PlayerID, map[string]any{"fighterId": fighterID})
	e.evaluateWinner(state)
}

func (e *Engine) evaluateWinner(state *MatchState) {
	if state.Status == MatchStatusOver {
		return
	}
	heroOne := state.Fighters[state.Players[state.PlayerOrder[0]].HeroFighterID]
	heroTwo := state.Fighters[state.Players[state.PlayerOrder[1]].HeroFighterID]
	switch {
	case heroOne.Defeated && heroTwo.Defeated:
		state.Status = MatchStatusOver
		state.WinnerPlayerID = state.Turn.ActivePlayerID
	case heroOne.Defeated:
		state.Status = MatchStatusOver
		state.WinnerPlayerID = heroTwo.PlayerID
	case heroTwo.Defeated:
		state.Status = MatchStatusOver
		state.WinnerPlayerID = heroOne.PlayerID
	default:
		return
	}
	e.appendEvent(state, "match_ended", state.WinnerPlayerID, map[string]any{
		"winnerPlayerId": state.WinnerPlayerID,
	})
}

func (e *Engine) otherPlayerID(state MatchState, playerID string) string {
	for _, candidate := range state.PlayerOrder {
		if candidate != playerID {
			return candidate
		}
	}
	return ""
}

func (e *Engine) appendEvent(state *MatchState, eventType, playerID string, payload map[string]any) {
	state.EventLog = append(state.EventLog, Event{
		Index:    len(state.EventLog) + 1,
		Type:     eventType,
		PlayerID: playerID,
		Payload:  payload,
	})
}

func cloneFighters(source map[string]FighterState) map[string]FighterState {
	result := make(map[string]FighterState, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func cloneTurnState(source TurnState) TurnState {
	result := source
	result.StartOfTurnPositions = make(map[string]string, len(source.StartOfTurnPositions))
	for key, value := range source.StartOfTurnPositions {
		result.StartOfTurnPositions[key] = value
	}
	result.AttackBonuses = make(map[string]int, len(source.AttackBonuses))
	for key, value := range source.AttackBonuses {
		result.AttackBonuses[key] = value
	}
	result.CannotLeave = make(map[string]bool, len(source.CannotLeave))
	for key, value := range source.CannotLeave {
		result.CannotLeave[key] = value
	}
	return result
}

func clonePendingAttack(source *PendingAttack) *PendingAttack {
	if source == nil {
		return nil
	}
	copy := *source
	return &copy
}

func sanitizePublicEvents(state MatchState, viewerPlayerID string) []Event {
	events := make([]Event, 0, len(state.EventLog))
	for _, event := range state.EventLog {
		copyEvent := event
		if event.Payload != nil {
			copyEvent.Payload = make(map[string]any, len(event.Payload))
			for key, value := range event.Payload {
				copyEvent.Payload[key] = value
			}
		}
		if state.PendingAttack != nil && state.PendingAttack.AttackingPlayerID != viewerPlayerID && event.Type == "attack_declared" {
			delete(copyEvent.Payload, "cardId")
		}
		events = append(events, copyEvent)
	}
	return events
}
