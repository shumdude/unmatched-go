// AI-AGENT: Effect handlers for all three timing phases: resolve, combat, after-combat.
// AI-AGENT: Entry points: applyEffect, applyCombatEffect, applyAfterCombatEffect.
// AI-AGENT: Coupled with: engine_core.go (scheme), engine_combat.go (resolveCombat), types.go.
// AI-AGENT: DO-NOT-EDIT handler names without updating backend/content/normalize.go cardEffects().
//

package engine

import (
	"errors"
	"fmt"
)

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
		e.drawCards(state, actingPlayerID, effect.Value, effect.Handler, false)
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
	case "damage_friendly_fighter":
		// Find the named friendly fighter by CharacterID and deal effect.Value damage.
		// Used by Dark Pact: deal 2 damage to Wong (own sidekick) for card draw.
		for _, f := range e.orderedFighters(*state) {
			if f.PlayerID == actingPlayerID && f.CharacterID == effect.FighterID && !f.Defeated {
				e.applyDamage(state, f.ID, effect.Value, effect.Handler)
				break
			}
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
		e.drawCards(state, actingFighter.PlayerID, combatDamage, effect.Handler, false)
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
