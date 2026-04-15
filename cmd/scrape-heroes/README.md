# scrape-heroes

CLI scraper for https://www.unmatchedarena.com. Dumps hero index or per-hero
detail pages as JSON.

The site is a client-rendered SPA with no public API, so this tool drives a
real Chromium via [go-rod/rod](https://github.com/go-rod/rod) and pulls data
out of the hydrated DOM.

## Modes

```
scrape-heroes -mode list                                           # phase 1
scrape-heroes -mode details -slugs spiderman,she-hulk              # phase 2
scrape-heroes -mode details -from heroes.json -out heroes-full.json# phase 2 bulk
```

### `-mode list` (default, phase 1)

Walks `/heroes` and emits `slug | name | artist | set` for all heroes.

### `-mode details` (phase 2)

Opens `/heroes/<slug>` for each requested slug and extracts: hero name,
start health, move, attack type (melee/ranged), ability text, deck total,
sidekick block (if any), and the full deck with printed value, card type,
banner/owner, BOOST value, copy count, and effect text.

Slugs are supplied via `-slugs` (comma-separated) or `-from <phase1 JSON>`
(reads every `heroes[].slug`). You can mix both.

## Flags

- `-mode` - `list` or `details` (default `list`).
- `-out` - output path; empty prints to stdout.
- `-url` - override the list page URL (mode=list; default: upstream /heroes).
- `-base` - base URL for `/heroes/<slug>` (mode=details; default:
  `https://www.unmatchedarena.com`).
- `-slugs` - comma-separated slugs for mode=details.
- `-from` - path to a phase 1 dump whose slugs get replayed in mode=details.
- `-show` - show the browser window (debug).
- `-timeout` - overall deadline (default 60s).
- `-per-page` - per-page deadline inside mode=details (default 20s).

## Output shape

### Phase 1

```json
{
  "source": "https://www.unmatchedarena.com/heroes",
  "scrapedAt": "2026-04-15T08:57:41Z",
  "count": 74,
  "heroes": [
    {
      "slug": "bruce-lee",
      "name": "BRUCE LEE",
      "artist": "Oliver Barrett",
      "set": "BRUCE LEE VS MUHAMMAD ALI"
    }
  ]
}
```

Names and set titles come out uppercase - that is what the site ships. Casing
normalization is intentionally left to a downstream transform so the raw dump
stays faithful to the source.

### Phase 2

```json
{
  "source": "https://www.unmatchedarena.com/heroes/<slug>",
  "scrapedAt": "2026-04-15T09:11:02Z",
  "count": 1,
  "heroes": [
    {
      "slug": "spiderman",
      "url": "https://www.unmatchedarena.com/heroes/spiderman",
      "name": "Spiderman",
      "health": "15",
      "move": "3",
      "attackType": "Melee",
      "abilityText": "When an oppnent attacks Spider-Man, ...",
      "deckTotal": "30",
      "cards": [
        {
          "name": "SWINGING KICK",
          "type": "Attack",
          "value": "6",
          "banner": "SPIDERMAN",
          "boost": "2",
          "copies": "x3",
          "text": "AFTER COMBAT: You may move the opposing fighter ..."
        }
      ]
    }
  ]
}
```

Heroes with sidekicks (e.g. Doctor Strange + Wong) also emit a `sidekicks`
array with each sidekick's name, health, and attack type.

All fields are strings - numeric coercion (and name casing normalization) is
a downstream concern. Typos on the source site (e.g. "oppnent") are preserved
on purpose so the dump stays faithful.

If the scraper cannot find a header label (START HEALTH, MOVE, SPECIAL
ABILITY, card containers), it still emits the partial hero and adds a string
to `warnings`. Treat an empty field + a warning as a signal that the site's
DOM changed and the selectors need re-probing.

## Platform notes

First run on a clean machine will try to download Chromium into
`%APPDATA%\rod\browser`. Two Windows-specific quirks handled in code:

- `launcher.Leakless(false)` - Defender flags rod's `leakless.exe` helper.
- `launcher.LookPath()` - prefers an installed Chrome/Edge/Brave if present,
  because the auto-downloaded Chromium can fail with a side-by-side config
  error on some Windows hosts.

If neither a system browser nor the downloaded Chromium works, install Chrome
or Edge and rerun.

## Scope

- Phase 1 (done): list page. Emits `slug | name | artist | set`.
- Phase 2 (done): per-hero detail pages. Emits hero stats, ability,
  sidekick block, and full 30-card deck with BOOST and copy count.
- Phase 3 (not done): normalize detail dumps into the engine's
  `engine.Catalog` schema under `backend/content/`. Boost/value/attack-type
  coercion and name casing live there, not here.

## Output is gitignored

`heroes.json` at repo root and `cmd/scrape-heroes/out/` are ignored - scraped
data is a build artifact, not source. Commit a curated catalog under
`backend/content/` instead.
