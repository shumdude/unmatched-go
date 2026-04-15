package content

import (
	_ "embed"
	"fmt"

	"unmatched-go/backend/engine"
)

// demoCatalogJSON holds the JSON form of the playable Brains and Brawn demo
// slice. The file is embedded so the binary is self-contained, but the JSON
// remains the source of truth for the demo content.
//
//go:embed brains-brawn-demo.json
var demoCatalogJSON []byte

// DemoCatalog returns the engine catalog that backs the CLI and tests.
//
// The catalog is decoded from the embedded JSON at
// backend/content/brains-brawn-demo.json. Edit that file to change demo
// content; there is no longer a Go-literal fallback for it.
func DemoCatalog() engine.Catalog {
	catalog, err := DecodeCatalog(demoCatalogJSON)
	if err != nil {
		// The JSON ships with the binary, so a parse failure means the demo
		// file was corrupted at build time. Panic so tests and the CLI fail
		// loudly instead of silently returning a partial catalog.
		panic(fmt.Errorf("decode embedded demo catalog: %w", err))
	}
	return catalog
}
