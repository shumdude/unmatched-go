package content

import "unmatched-go/backend/engine"

func DemoCatalog() engine.Catalog {
	return engine.Catalog{
		ID: "brains-brawn-demo",
		Heroes: map[string]engine.HeroDefinition{
			"spider-man": {
				ID:         "spider-man",
				Name:       "Spider-Man",
				AttackType: engine.AttackTypeMelee,
				Move:       3,
				Health:     14,
				Ability:    "spidey_sense",
			},
			"she-hulk": {
				ID:         "she-hulk",
				Name:       "She-Hulk",
				AttackType: engine.AttackTypeMelee,
				Move:       2,
				Health:     16,
				Ability:    "just_throw_something",
			},
		},
		Cards: map[string]engine.CardDefinition{
			"spider-thwip-1":             spiderAttack("spider-thwip-1", "Thwip!", 4, 1, "move_in_zone_if_won"),
			"spider-thwip-2":             spiderAttack("spider-thwip-2", "Thwip!", 4, 1, "move_in_zone_if_won"),
			"spider-thwip-3":             spiderAttack("spider-thwip-3", "Thwip!", 4, 1, "move_in_zone_if_won"),
			"spider-disarming-shot-1":    spiderAttack("spider-disarming-shot-1", "Disarming Shot", 4, 3, "draw_cards_equal_combat_damage"),
			"spider-disarming-shot-2":    spiderAttack("spider-disarming-shot-2", "Disarming Shot", 4, 3, "draw_cards_equal_combat_damage"),
			"spider-disarming-shot-3":    spiderAttack("spider-disarming-shot-3", "Disarming Shot", 4, 3, "draw_cards_equal_combat_damage"),
			"spider-with-great-power-1":  spiderWithGreatPower("spider-with-great-power-1"),
			"spider-with-great-power-2":  spiderWithGreatPower("spider-with-great-power-2"),
			"spider-momentous-shift-1":   spiderMomentous("spider-momentous-shift-1"),
			"spider-momentous-shift-2":   spiderMomentous("spider-momentous-shift-2"),
			"spider-momentous-shift-3":   spiderMomentous("spider-momentous-shift-3"),
			"spider-momentous-shift-4":   spiderMomentous("spider-momentous-shift-4"),
			"she-nerve-cluster-strike-1": sheNerve("she-nerve-cluster-strike-1"),
			"she-nerve-cluster-strike-2": sheNerve("she-nerve-cluster-strike-2"),
			"she-nerve-cluster-strike-3": sheNerve("she-nerve-cluster-strike-3"),
			"she-nerve-cluster-strike-4": sheNerve("she-nerve-cluster-strike-4"),
			"she-omega-level-threat-1":   sheOmega("she-omega-level-threat-1"),
			"she-omega-level-threat-2":   sheOmega("she-omega-level-threat-2"),
			"she-omega-level-threat-3":   sheOmega("she-omega-level-threat-3"),
			"she-omega-level-threat-4":   sheOmega("she-omega-level-threat-4"),
			"she-omega-level-threat-5":   sheOmega("she-omega-level-threat-5"),
			"she-omega-level-threat-6":   sheOmega("she-omega-level-threat-6"),
		},
		Decks: map[string][]string{
			"spider-man": {
				"spider-thwip-1",
				"spider-disarming-shot-1",
				"spider-with-great-power-1",
				"spider-momentous-shift-1",
				"spider-thwip-2",
				"spider-disarming-shot-2",
				"spider-with-great-power-2",
				"spider-momentous-shift-2",
				"spider-thwip-3",
				"spider-disarming-shot-3",
				"spider-momentous-shift-3",
				"spider-momentous-shift-4",
			},
			"she-hulk": {
				"she-nerve-cluster-strike-1",
				"she-omega-level-threat-1",
				"she-nerve-cluster-strike-2",
				"she-omega-level-threat-2",
				"she-nerve-cluster-strike-3",
				"she-omega-level-threat-3",
				"she-nerve-cluster-strike-4",
				"she-omega-level-threat-4",
				"she-omega-level-threat-5",
				"she-omega-level-threat-6",
				"she-omega-level-threat-1",
				"she-omega-level-threat-2",
			},
		},
		Battlefields: map[string]engine.BattlefieldDefinition{
			"demo-sanctum": {
				ID:             "demo-sanctum",
				Name:           "Demo Sanctum",
				StartingSpaces: [2]string{"s1", "s3"},
				Spaces: map[string]engine.SpaceDefinition{
					"s1": {ID: "s1", Zones: []string{"red"}, Adjacent: []string{"s2"}},
					"s2": {ID: "s2", Zones: []string{"red"}, Adjacent: []string{"s1", "s3", "s5"}},
					"s3": {ID: "s3", Zones: []string{"red"}, Adjacent: []string{"s2", "s4"}},
					"s4": {ID: "s4", Zones: []string{"blue"}, Adjacent: []string{"s3", "s5"}},
					"s5": {ID: "s5", Zones: []string{"blue"}, Adjacent: []string{"s2", "s4", "s6"}},
					"s6": {ID: "s6", Zones: []string{"blue"}, Adjacent: []string{"s5"}},
				},
			},
		},
	}
}

func spiderAttack(id, name string, value, boost int, handler string) engine.CardDefinition {
	return engine.CardDefinition{
		ID:              id,
		Name:            name,
		Type:            engine.CardTypeAttack,
		AllowedFighters: []string{"spider-man"},
		Value:           value,
		Boost:           boost,
		Effects: []engine.EffectDefinition{
			{Timing: engine.EffectTimingAfterCombat, Handler: handler},
		},
	}
}

func spiderWithGreatPower(id string) engine.CardDefinition {
	return engine.CardDefinition{
		ID:              id,
		Name:            "With Great Power",
		Type:            engine.CardTypeScheme,
		AllowedFighters: []string{"spider-man"},
		Boost:           3,
		Effects: []engine.EffectDefinition{
			{Timing: engine.EffectTimingResolve, Handler: "attack_bonus_this_turn", Value: 1},
			{Timing: engine.EffectTimingResolve, Handler: "draw_cards", Value: 1},
			{Timing: engine.EffectTimingResolve, Handler: "gain_actions", Value: 1},
		},
	}
}

func spiderMomentous(id string) engine.CardDefinition {
	return engine.CardDefinition{
		ID:              id,
		Name:            "Momentous Shift",
		Type:            engine.CardTypeVersatile,
		AllowedFighters: []string{"spider-man"},
		Value:           3,
		Boost:           2,
		Effects: []engine.EffectDefinition{
			{Timing: engine.EffectTimingDuringCombat, Handler: "value_if_started_elsewhere", Value: 5},
		},
	}
}

func sheNerve(id string) engine.CardDefinition {
	return engine.CardDefinition{
		ID:              id,
		Name:            "Nerve Cluster Strike",
		Type:            engine.CardTypeDefense,
		AllowedFighters: []string{"she-hulk"},
		Value:           3,
		Boost:           1,
		Effects: []engine.EffectDefinition{
			{Timing: engine.EffectTimingImmediately, Handler: "cannot_leave_if_adjacent"},
		},
	}
}

func sheOmega(id string) engine.CardDefinition {
	return engine.CardDefinition{
		ID:              id,
		Name:            "Omega-Level Threat",
		Type:            engine.CardTypeAttack,
		AllowedFighters: []string{"she-hulk"},
		Value:           5,
		Boost:           2,
		Effects: []engine.EffectDefinition{
			{Timing: engine.EffectTimingAfterCombat, Handler: "discard_random_if_damage_threshold", Threshold: 2, Value: 2},
		},
	}
}
