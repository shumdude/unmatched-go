// AI-AGENT: Normalizer that converts a Phase 2 scraper JSON dump into an engine.Catalog.
// AI-AGENT: Entry point: NormalizeDump(data, catalogID, battlefields).
// AI-AGENT: Coupled with: cmd/scrape-heroes/main.go (input shape), backend/engine/types.go (output).
// AI-AGENT: INVARIANT: boost must be present on every card; a missing boost is a hard error.
// AI-AGENT: DO-NOT-EDIT effect-mapping section without validating card text against live site.
//

package content

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"unmatched-go/backend/engine"
)

// AI-AGENT: SECTION scrape-types
// Local mirror of the Phase 2 scraper output shape. Kept here to avoid an
// import cycle; keep in sync with cmd/scrape-heroes/main.go heroDetail.

type scrapeDump struct {
	Heroes []scrapeHero `json:"heroes"`
}

type scrapeHero struct {
	Slug        string           `json:"slug"`
	Name        string           `json:"name"`
	Health      string           `json:"health"`
	Move        string           `json:"move"`
	AttackType  string           `json:"attackType"`
	AbilityText string           `json:"abilityText"`
	Sidekicks   []scrapeSidekick `json:"sidekicks"`
	Cards       []scrapeCard     `json:"cards"`
}

type scrapeSidekick struct {
	Name       string `json:"name"`
	Health     string `json:"health"`
	AttackType string `json:"attackType"`
}

type scrapeCard struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	Value  string `json:"value"`
	Banner string `json:"banner"`
	Boost  string `json:"boost"`
	Copies string `json:"copies"`
}

// AI-AGENT: END scrape-types

// NormalizeDump converts a Phase 2 scraper JSON dump to an engine.Catalog.
// catalogID is the catalog's identifier string.
// battlefields is passed in so the caller controls which battlefield data
// the catalog includes (typically copied from the demo catalog until
// official battlefields are implemented).
//
// Fails with a descriptive error if any card is missing BOOST, has an
// unrecognized banner, or an unparseable numeric field.
func NormalizeDump(data []byte, catalogID string, battlefields map[string]engine.BattlefieldDefinition) (engine.Catalog, error) {
	var dump scrapeDump
	if err := json.Unmarshal(data, &dump); err != nil {
		return engine.Catalog{}, fmt.Errorf("unmarshal scrape dump: %w", err)
	}

	catalog := engine.Catalog{
		ID:           catalogID,
		Heroes:       make(map[string]engine.HeroDefinition),
		Cards:        make(map[string]engine.CardDefinition),
		Decks:        make(map[string][]string),
		Battlefields: battlefields,
	}

	for _, h := range dump.Heroes {
		heroID := slugToHeroID(h.Slug)

		health, err := strconv.Atoi(h.Health)
		if err != nil {
			return engine.Catalog{}, fmt.Errorf("hero %q: invalid health %q", heroID, h.Health)
		}
		move, err := strconv.Atoi(h.Move)
		if err != nil {
			return engine.Catalog{}, fmt.Errorf("hero %q: invalid move %q", heroID, h.Move)
		}
		at := engine.AttackType(strings.ToLower(h.AttackType))
		if at != engine.AttackTypeMelee && at != engine.AttackTypeRanged {
			return engine.Catalog{}, fmt.Errorf("hero %q: unknown attackType %q", heroID, h.AttackType)
		}

		hero := engine.HeroDefinition{
			ID:         heroID,
			Name:       heroDisplayName(heroID, h.Name),
			AttackType: at,
			Move:       move,
			Health:     health,
			Ability:    heroAbilityToken(heroID),
		}

		for _, sk := range h.Sidekicks {
			skID := cardSlug(sk.Name)
			skHealth, err := strconv.Atoi(sk.Health)
			if err != nil {
				return engine.Catalog{}, fmt.Errorf("hero %q sidekick %q: invalid health %q", heroID, sk.Name, sk.Health)
			}
			skAT := engine.AttackType(strings.ToLower(sk.AttackType))
			if skAT != engine.AttackTypeMelee && skAT != engine.AttackTypeRanged {
				return engine.Catalog{}, fmt.Errorf("hero %q sidekick %q: unknown attackType %q", heroID, sk.Name, sk.AttackType)
			}
			hero.Sidekicks = append(hero.Sidekicks, engine.SidekickDefinition{
				ID:         skID,
				Name:       titleCase(sk.Name),
				AttackType: skAT,
				Health:     skHealth,
				Count:      1,
			})
		}

		catalog.Heroes[heroID] = hero

		var deck []string
		for _, card := range h.Cards {
			copies, err := parseCopies(card.Copies)
			if err != nil {
				return engine.Catalog{}, fmt.Errorf("hero %q card %q: %w", heroID, card.Name, err)
			}
			boost, err := parseBoost(card.Boost, card.Name, heroID)
			if err != nil {
				return engine.Catalog{}, err
			}
			ct, err := cardTypeToEngine(card.Type)
			if err != nil {
				return engine.Catalog{}, fmt.Errorf("hero %q card %q: %w", heroID, card.Name, err)
			}
			value := 0
			if card.Value != "" {
				v, err := strconv.Atoi(card.Value)
				if err != nil {
					return engine.Catalog{}, fmt.Errorf("hero %q card %q: invalid value %q", heroID, card.Name, card.Value)
				}
				value = v
			}
			allowed, err := bannerToAllowedFighters(card.Banner)
			if err != nil {
				return engine.Catalog{}, fmt.Errorf("hero %q card %q: %w", heroID, card.Name, err)
			}

			slug := cardSlug(card.Name)
			effects := cardEffects(heroID, slug)

			for i := 1; i <= copies; i++ {
				cardID := fmt.Sprintf("%s-%s-%d", heroID, slug, i)
				catalog.Cards[cardID] = engine.CardDefinition{
					ID:              cardID,
					Name:            titleCase(card.Name),
					Type:            ct,
					AllowedFighters: allowed,
					Value:           value,
					Boost:           boost,
					Effects:         effects,
				}
				deck = append(deck, cardID)
			}
		}
		catalog.Decks[heroID] = deck
	}

	return catalog, nil
}

// AI-AGENT: SECTION helpers

func slugToHeroID(slug string) string {
	switch slug {
	case "spiderman":
		return "spider-man"
	default:
		return slug
	}
}

func heroDisplayName(heroID, scraped string) string {
	switch heroID {
	case "spider-man":
		return "Spider-Man"
	default:
		return scraped
	}
}

func heroAbilityToken(heroID string) string {
	switch heroID {
	case "spider-man":
		return "spidey_sense"
	case "she-hulk":
		return "just_throw_something"
	default:
		return ""
	}
}

func bannerToAllowedFighters(banner string) ([]string, error) {
	switch strings.ToUpper(strings.TrimSpace(banner)) {
	case "SPIDERMAN":
		return []string{"spider-man"}, nil
	case "SHE-HULK":
		return []string{"she-hulk"}, nil
	case "DOCTOR STRANGE":
		return []string{"doctor-strange"}, nil
	case "WONG":
		return []string{"wong"}, nil
	case "ANY", "":
		return []string{"any"}, nil
	default:
		return nil, fmt.Errorf("unknown banner %q", banner)
	}
}

func cardTypeToEngine(t string) (engine.CardType, error) {
	switch strings.ToLower(t) {
	case "attack":
		return engine.CardTypeAttack, nil
	case "defense":
		return engine.CardTypeDefense, nil
	case "versatile":
		return engine.CardTypeVersatile, nil
	case "scheme":
		return engine.CardTypeScheme, nil
	default:
		return "", fmt.Errorf("unknown card type %q", t)
	}
}

func parseCopies(s string) (int, error) {
	s = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "x")
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("invalid copies %q", s)
	}
	return n, nil
}

func parseBoost(s, cardName, heroID string) (int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("hero %q card %q: BOOST value is empty — check live site or scraper", heroID, cardName)
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("hero %q card %q: invalid BOOST %q", heroID, cardName, s)
	}
	return n, nil
}

// cardSlug converts an uppercase card name to a lowercase hyphenated slug
// suitable for stable card IDs.
func cardSlug(name string) string {
	var b strings.Builder
	prevHyphen := false
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			prevHyphen = false
		} else if (r == ' ' || r == '-') && !prevHyphen {
			b.WriteRune('-')
			prevHyphen = true
		}
		// drop punctuation and other chars
	}
	return strings.Trim(b.String(), "-")
}

// titleCase converts an uppercase card/sidekick name to display title case,
// capitalising after spaces and hyphens.
func titleCase(s string) string {
	lower := strings.ToLower(s)
	var b strings.Builder
	capNext := true
	for _, r := range lower {
		if capNext && unicode.IsLetter(r) {
			b.WriteRune(unicode.ToUpper(r))
			capNext = false
		} else {
			b.WriteRune(r)
		}
		if r == ' ' || r == '-' {
			capNext = true
		}
	}
	return b.String()
}

// AI-AGENT: END helpers

// AI-AGENT: SECTION effect-mapping
// cardEffects returns the EffectDefinition slice for the card identified by
// heroID + card slug. The mapping is keyed against the live-site card text at
// https://www.unmatchedarena.com/heroes/ — do NOT change without re-checking
// the live site first.
//
// Cards whose behaviour requires a pending-effects queue, player choice, or
// a condition not yet modelled (e.g. blind boost, value thresholds on opponent
// cards) return nil, which the engine treats as vanilla (value only).
func cardEffects(heroID, slug string) []engine.EffectDefinition {
	key := heroID + "/" + slug
	switch key {

	// Spider-Man
	case "spider-man/disarming-shot":
		// After combat: Draw cards equal to damage dealt to opposing fighter.
		return []engine.EffectDefinition{
			{Timing: engine.EffectTimingAfterCombat, Handler: "draw_cards_equal_combat_damage"},
		}
	case "spider-man/momentous-shift":
		// During combat: If fighter started elsewhere, value is 5.
		return []engine.EffectDefinition{
			{Timing: engine.EffectTimingDuringCombat, Handler: "value_if_started_elsewhere", Value: 5},
		}
	case "spider-man/wall-crawler":
		// After combat: Place Spider-Man in any space in his zone.
		return []engine.EffectDefinition{
			{Timing: engine.EffectTimingAfterCombat, Handler: "place_fighter_in_zone"},
		}
	case "spider-man/web-shooters":
		// During combat: Spider-Man cannot take more than 2 combat damage.
		return []engine.EffectDefinition{
			{Timing: engine.EffectTimingDuringCombat, Handler: "cap_combat_damage", Value: 2},
		}
	case "spider-man/friendly-neighborhood-spider-man":
		// Recover 3 Health. Place Spider-Man in any space in his zone.
		return []engine.EffectDefinition{
			{Timing: engine.EffectTimingResolve, Handler: "recover_health", Value: 3},
			{Timing: engine.EffectTimingResolve, Handler: "place_fighter_in_zone"},
		}
	case "spider-man/with-great-power":
		// All attacks +1 this turn. Draw 1 card. Gain 1 action.
		return []engine.EffectDefinition{
			{Timing: engine.EffectTimingResolve, Handler: "attack_bonus_this_turn", Value: 1},
			{Timing: engine.EffectTimingResolve, Handler: "draw_cards", Value: 1},
			{Timing: engine.EffectTimingResolve, Handler: "gain_actions", Value: 1},
		}

	// Doctor Strange
	case "doctor-strange/dark-pact":
		// Scheme: deal 2 damage to Wong (friendly sidekick), then draw 3 cards.
		return []engine.EffectDefinition{
			{Timing: engine.EffectTimingResolve, Handler: "damage_friendly_fighter", Value: 2, FighterID: "wong"},
			{Timing: engine.EffectTimingResolve, Handler: "draw_cards", Value: 3},
		}

	// She-Hulk
	case "she-hulk/omega-level-threat":
		// After combat: If ≥2 combat damage, opponent discards 2 random cards.
		return []engine.EffectDefinition{
			{Timing: engine.EffectTimingAfterCombat, Handler: "discard_random_if_damage_threshold", Value: 2, Threshold: 2},
		}
	case "she-hulk/nerve-cluster-strike":
		// Immediately: If adjacent, opposing fighter may not leave this turn.
		return []engine.EffectDefinition{
			{Timing: engine.EffectTimingImmediately, Handler: "cannot_leave_if_adjacent"},
		}
	case "she-hulk/green-energy":
		// After combat: If won, deal 1 damage to each fighter adjacent to She-Hulk.
		return []engine.EffectDefinition{
			{Timing: engine.EffectTimingAfterCombat, Handler: "deal_damage_to_adjacent_if_won"},
		}
	case "she-hulk/double-jeopardy":
		// Draw 2 cards and recover 2 health.
		return []engine.EffectDefinition{
			{Timing: engine.EffectTimingResolve, Handler: "draw_cards", Value: 2},
			{Timing: engine.EffectTimingResolve, Handler: "recover_health", Value: 2},
		}
	case "she-hulk/jennifer-walters-esq":
		// Place She-Hulk in a starting space. Draw 1 card. Gain 1 action.
		// Note: place_fighter_in_zone validates shareZone; starting-space
		// restriction is not yet enforced (tracked in checkbox.md).
		return []engine.EffectDefinition{
			{Timing: engine.EffectTimingResolve, Handler: "place_fighter_in_zone"},
			{Timing: engine.EffectTimingResolve, Handler: "draw_cards", Value: 1},
			{Timing: engine.EffectTimingResolve, Handler: "gain_actions", Value: 1},
		}

	default:
		return nil
	}
}

// AI-AGENT: END effect-mapping
