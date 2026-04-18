// AI-AGENT: Combat resolution: attack initiation, defense choice, damage, winner detection.
// AI-AGENT: Entry points: handleAttack, resolveDefenseAction, resolveCombat, applyDamage.
// AI-AGENT: Coupled with: engine_core.go (action dispatch), engine_effects.go (effect application), types.go.
// AI-AGENT: INVARIANT: resolveCombat fires after-combat effects before discarding cards.
//

package engine

import "errors"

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
