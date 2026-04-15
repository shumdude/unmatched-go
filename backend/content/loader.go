package content

import (
	"encoding/json"
	"fmt"
	"os"

	"unmatched-go/backend/engine"
)

// LoadCatalog reads a catalog JSON document from disk.
//
// The expected on-disk shape matches engine.Catalog's JSON tags: an object
// with "id", "heroes", "cards", "decks", and "battlefields" keys. This
// loader is the file-based path meant to replace hardcoded Go literals for
// official content packs.
func LoadCatalog(path string) (engine.Catalog, error) {
	payload, err := os.ReadFile(path)
	if err != nil {
		return engine.Catalog{}, fmt.Errorf("read catalog %q: %w", path, err)
	}
	catalog, err := DecodeCatalog(payload)
	if err != nil {
		return engine.Catalog{}, fmt.Errorf("decode catalog %q: %w", path, err)
	}
	return catalog, nil
}

// DecodeCatalog turns a JSON payload into an engine.Catalog and runs the
// minimum integrity checks the engine would otherwise discover lazily during
// match creation.
func DecodeCatalog(payload []byte) (engine.Catalog, error) {
	var catalog engine.Catalog
	if err := json.Unmarshal(payload, &catalog); err != nil {
		return engine.Catalog{}, err
	}
	if catalog.ID == "" {
		return engine.Catalog{}, fmt.Errorf("catalog id is required")
	}
	if len(catalog.Heroes) == 0 {
		return engine.Catalog{}, fmt.Errorf("catalog %q has no heroes", catalog.ID)
	}
	if len(catalog.Cards) == 0 {
		return engine.Catalog{}, fmt.Errorf("catalog %q has no cards", catalog.ID)
	}
	if len(catalog.Battlefields) == 0 {
		return engine.Catalog{}, fmt.Errorf("catalog %q has no battlefields", catalog.ID)
	}
	for heroID, deck := range catalog.Decks {
		if _, ok := catalog.Heroes[heroID]; !ok {
			return engine.Catalog{}, fmt.Errorf("deck references unknown hero %q", heroID)
		}
		for _, cardID := range deck {
			if _, ok := catalog.Cards[cardID]; !ok {
				return engine.Catalog{}, fmt.Errorf("deck for %q references unknown card %q", heroID, cardID)
			}
		}
	}
	return catalog, nil
}
