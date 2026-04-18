// AI-AGENT: One-shot CLI that converts a Phase 2 scrape dump into an engine.Catalog JSON.
// AI-AGENT: Entry point: main(). Reads -from <heroes-full.json>, writes -out <catalog.json>.
// AI-AGENT: Coupled with: backend/content/normalize.go (NormalizeDump), backend/content/demo.go (battlefield source).
// AI-AGENT: Run once after a fresh scrape to regenerate backend/content/brains-brawn.json.
//

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"unmatched-go/backend/content"
)

func main() {
	fromPath := flag.String("from", "", "path to Phase 2 scrape JSON (heroes-full.json)")
	outPath := flag.String("out", "", "output catalog JSON path (e.g. backend/content/brains-brawn.json)")
	catalogID := flag.String("id", "brains-brawn", "catalog ID to write into the JSON")
	flag.Parse()

	if *fromPath == "" || *outPath == "" {
		fmt.Fprintln(os.Stderr, "normalize-catalog: -from and -out are required")
		os.Exit(1)
	}

	data, err := os.ReadFile(*fromPath)
	if err != nil {
		fatalf("read %q: %v", *fromPath, err)
	}

	// Borrow the demo battlefield until official board data is implemented.
	battlefields := content.DemoCatalog().Battlefields

	catalog, err := content.NormalizeDump(data, *catalogID, battlefields)
	if err != nil {
		fatalf("normalize: %v", err)
	}

	out, err := json.MarshalIndent(catalog, "", "  ")
	if err != nil {
		fatalf("marshal: %v", err)
	}
	if err := os.WriteFile(*outPath, out, 0o644); err != nil {
		fatalf("write %q: %v", *outPath, err)
	}
	fmt.Fprintf(os.Stderr, "wrote catalog %q (%d heroes, %d cards) to %s\n",
		*catalogID, len(catalog.Heroes), len(catalog.Cards), *outPath)
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "normalize-catalog: "+format+"\n", args...)
	os.Exit(1)
}
