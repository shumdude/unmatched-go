// AI-AGENT: Pure utility and state-manipulation helpers shared by all engine files.
// AI-AGENT: No single entry point — all functions are package-private helpers.
// AI-AGENT: Coupled with: engine_core.go, engine_combat.go, engine_effects.go, types.go.
// AI-AGENT: INVARIANT: drawCards boost=true skips exhaustion on empty deck; boost=false applies it.
//

package engine

import (
	"fmt"
	"slices"
)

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

// drawCards draws count cards into playerID's hand. When boost is true an
// empty deck yields 0 value for that slot with no exhaustion and no event;
// this matches the official rule that boosting from an empty deck costs
// nothing. When boost is false an empty deck triggers exhaustion (2 damage
// to each surviving fighter) as usual.
func (e *Engine) drawCards(state *MatchState, playerID string, count int, reason string, boost bool) {
	for draw := 0; draw < count; draw++ {
		player := state.Players[playerID]
		if len(player.Deck) == 0 {
			if boost {
				continue // empty deck on boost draw: 0 value, no penalty
			}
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

// hasFriendlyFighterAlive reports whether playerID has a live fighter with the
// given characterID. Used to pre-validate effects like damage_friendly_fighter.
func (e *Engine) hasFriendlyFighterAlive(state MatchState, playerID, characterID string) bool {
	for _, f := range e.orderedFighters(state) {
		if f.PlayerID == playerID && f.CharacterID == characterID && !f.Defeated {
			return true
		}
	}
	return false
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
