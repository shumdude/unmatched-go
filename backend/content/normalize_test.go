// AI-AGENT: Tests for NormalizeDump and BrainsBrawnCatalog.
// AI-AGENT: Coupled with: normalize.go, demo.go, backend/engine/types.go.
//

package content_test

import (
	"testing"

	"unmatched-go/backend/content"
)

// TestBrainsBrawnCatalogDeckSizes asserts that the embedded full catalog has
// exactly 30 cards per hero — the official Brains and Brawn deck size.
func TestBrainsBrawnCatalogDeckSizes(t *testing.T) {
	catalog := content.BrainsBrawnCatalog()

	want := map[string]int{
		"spider-man":     30,
		"she-hulk":       30,
		"doctor-strange": 30,
	}
	for heroID, wantLen := range want {
		deck, ok := catalog.Decks[heroID]
		if !ok {
			t.Errorf("hero %q: deck not found in catalog", heroID)
			continue
		}
		if got := len(deck); got != wantLen {
			t.Errorf("hero %q: deck size = %d, want %d", heroID, got, wantLen)
		}
	}
}

// TestBrainsBrawnCatalogHeroStats verifies key hero stats against live-site
// values (https://www.unmatchedarena.com/heroes/).
func TestBrainsBrawnCatalogHeroStats(t *testing.T) {
	catalog := content.BrainsBrawnCatalog()

	cases := []struct {
		id     string
		health int
		move   int
	}{
		{"spider-man", 15, 3},
		{"she-hulk", 20, 2},
		{"doctor-strange", 14, 2},
	}
	for _, tc := range cases {
		h, ok := catalog.Heroes[tc.id]
		if !ok {
			t.Errorf("hero %q not found", tc.id)
			continue
		}
		if h.Health != tc.health {
			t.Errorf("hero %q health = %d, want %d", tc.id, h.Health, tc.health)
		}
		if h.Move != tc.move {
			t.Errorf("hero %q move = %d, want %d", tc.id, h.Move, tc.move)
		}
	}
}

// TestBrainsBrawnCatalogAllCardsHaveBoost ensures no card slipped through
// normalisation with a zero BOOST (which would indicate a parse failure).
// Cards legitimately worth 0 boost don't exist in Brains and Brawn per the
// live site, so any zero is unexpected.
func TestBrainsBrawnCatalogAllCardsHaveBoost(t *testing.T) {
	catalog := content.BrainsBrawnCatalog()
	for id, card := range catalog.Cards {
		if card.Boost == 0 {
			t.Errorf("card %q has boost=0, expected positive value", id)
		}
	}
}

// TestBrainsBrawnCatalogDeckCardsExist verifies every card ID referenced in
// a deck is present in the catalog's card map.
func TestBrainsBrawnCatalogDeckCardsExist(t *testing.T) {
	catalog := content.BrainsBrawnCatalog()
	for heroID, deck := range catalog.Decks {
		for _, cardID := range deck {
			if _, ok := catalog.Cards[cardID]; !ok {
				t.Errorf("hero %q deck references unknown card %q", heroID, cardID)
			}
		}
	}
}
