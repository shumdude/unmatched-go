package content_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"unmatched-go/backend/content"
	"unmatched-go/backend/engine"
)

// TestLoadCatalogMatchesEmbeddedDemo is the round-trip proof that file-based
// loading and the embedded demo catalog are the same content. If this ever
// diverges, the demo JSON and the generator drifted apart.
func TestLoadCatalogMatchesEmbeddedDemo(t *testing.T) {
	path := filepath.Join("brains-brawn-demo.json")
	fromDisk, err := content.LoadCatalog(path)
	if err != nil {
		t.Fatalf("LoadCatalog(%q) error = %v", path, err)
	}
	embedded := content.DemoCatalog()
	if !reflect.DeepEqual(fromDisk, embedded) {
		t.Fatalf("file-loaded catalog differs from embedded demo catalog")
	}
}

func TestLoadCatalogRejectsMissingPieces(t *testing.T) {
	cases := map[string]engine.Catalog{
		"missing id":           {Heroes: map[string]engine.HeroDefinition{"h": {}}, Cards: map[string]engine.CardDefinition{"c": {}}, Battlefields: map[string]engine.BattlefieldDefinition{"b": {}}},
		"missing heroes":       {ID: "x", Cards: map[string]engine.CardDefinition{"c": {}}, Battlefields: map[string]engine.BattlefieldDefinition{"b": {}}},
		"missing cards":        {ID: "x", Heroes: map[string]engine.HeroDefinition{"h": {}}, Battlefields: map[string]engine.BattlefieldDefinition{"b": {}}},
		"missing battlefields": {ID: "x", Heroes: map[string]engine.HeroDefinition{"h": {}}, Cards: map[string]engine.CardDefinition{"c": {}}},
	}
	for name, catalog := range cases {
		t.Run(name, func(t *testing.T) {
			payload, err := json.Marshal(catalog)
			if err != nil {
				t.Fatalf("marshal fixture: %v", err)
			}
			path := filepath.Join(t.TempDir(), "catalog.json")
			if err := os.WriteFile(path, payload, 0o644); err != nil {
				t.Fatalf("write fixture: %v", err)
			}
			if _, err := content.LoadCatalog(path); err == nil {
				t.Fatalf("LoadCatalog() accepted invalid catalog %q", name)
			}
		})
	}
}

func TestLoadCatalogRejectsUnknownDeckReferences(t *testing.T) {
	catalog := engine.Catalog{
		ID:           "x",
		Heroes:       map[string]engine.HeroDefinition{"h": {ID: "h"}},
		Cards:        map[string]engine.CardDefinition{"c": {ID: "c"}},
		Battlefields: map[string]engine.BattlefieldDefinition{"b": {ID: "b"}},
		Decks:        map[string][]string{"h": {"missing-card"}},
	}
	payload, err := json.Marshal(catalog)
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	path := filepath.Join(t.TempDir(), "catalog.json")
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	if _, err := content.LoadCatalog(path); err == nil {
		t.Fatalf("LoadCatalog() accepted deck referencing unknown card")
	}
}
