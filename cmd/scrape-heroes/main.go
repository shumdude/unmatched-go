// AI-AGENT: Scraper CLI that walks unmatchedarena.com and dumps hero metadata to JSON.
// AI-AGENT: Entry point: main(). Two modes: -mode=list (phase 1, index page) and
// AI-AGENT:                   -mode=details (phase 2, per-hero pages).
// AI-AGENT: Site is a client-rendered SPA, so a headless browser is required - plain
// AI-AGENT: net/http will hit an empty skeleton. Do not replace rod with goquery.
// AI-AGENT: Coupled with: consumers of list/detail JSON (downstream catalog normalizers
// AI-AGENT:               under backend/content/).
// AI-AGENT: DO-NOT-EDIT: the hero list selector lives in listPageScript and the detail
// AI-AGENT:               selectors live in detailPageScript; changing them breaks
// AI-AGENT:               downstream normalization. Validate against the real site first.
//
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

// AI-AGENT: SECTION output-model
// heroListing is the raw row we collect from the /heroes index page.
// It stays minimal on purpose - deeper per-hero fields belong to Phase 2.
type heroListing struct {
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	Artist string `json:"artist"`
	Set    string `json:"set"`
}

type listDump struct {
	Source    string        `json:"source"`
	ScrapedAt time.Time     `json:"scrapedAt"`
	Count     int           `json:"count"`
	Heroes    []heroListing `json:"heroes"`
}

// heroDetail is the Phase 2 payload: per-hero page data including the full
// deck. Values stay raw (uppercase names, string numbers) - casing and type
// coercion are a downstream transform so the dump remains faithful to the
// source.
type heroDetail struct {
	Slug        string       `json:"slug"`
	URL         string       `json:"url"`
	Name        string       `json:"name"`
	Health      string       `json:"health"`
	Move        string       `json:"move"`
	AttackType  string       `json:"attackType"`
	AbilityText string       `json:"abilityText"`
	DeckTotal   string       `json:"deckTotal"`
	Sidekicks   []sidekick   `json:"sidekicks,omitempty"`
	Cards       []heroCard   `json:"cards"`
	Warnings    []string     `json:"warnings,omitempty"`
}

type sidekick struct {
	Name       string `json:"name"`
	Health     string `json:"health"`
	AttackType string `json:"attackType,omitempty"`
}

type heroCard struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Value    string `json:"value"`
	Banner   string `json:"banner"`
	Boost    string `json:"boost"`
	Copies   string `json:"copies"`
	Text     string `json:"text"`
}

type detailsDump struct {
	Source    string        `json:"source"`
	ScrapedAt time.Time     `json:"scrapedAt"`
	Count     int           `json:"count"`
	Heroes    []heroDetail  `json:"heroes"`
	Errors    []detailError `json:"errors,omitempty"`
}

type detailError struct {
	Slug    string `json:"slug"`
	Message string `json:"message"`
}

// AI-AGENT: END output-model

// AI-AGENT: SECTION list-extractor
// listPageScript walks the DOM once, in document order, keeping the current set
// heading (<h3>) as state. Every <a href="/heroes/..."> it meets becomes one
// listing tagged with that set. Order matters, so we do this in one pass
// instead of querying sets and links separately.
const listPageScript = `
() => {
  const main = document.querySelector('main');
  if (!main) return { error: 'main not found' };

  const out = [];
  let currentSet = '';

  const walker = document.createTreeWalker(main, NodeFilter.SHOW_ELEMENT, null);
  while (walker.nextNode()) {
    const el = walker.currentNode;
    if (el.tagName === 'H3') {
      currentSet = (el.innerText || '').trim();
      continue;
    }
    if (el.tagName === 'A') {
      const href = el.getAttribute('href') || '';
      if (!href.startsWith('/heroes/')) continue;
      const slug = href.replace(/^\/heroes\//, '').trim();
      if (!slug) continue;

      const text = (el.innerText || '').trim();
      // Typical block: "WYATT EARP\nArt inspired by The Brave Union".
      const lines = text.split('\n').map(s => s.trim()).filter(Boolean);
      const name = lines[0] || '';
      let artist = '';
      const artLine = lines.find(l => /^art inspired by/i.test(l));
      if (artLine) artist = artLine.replace(/^art inspired by/i, '').trim();

      out.push({ slug, name, artist, set: currentSet });
    }
  }
  return JSON.stringify({ heroes: out });
}
`

// AI-AGENT: END list-extractor

// AI-AGENT: SECTION detail-extractor
// detailPageScript extracts the hero page in a single DOM pass. We key off the
// stable card container selector (`div.aspect-[63/88]`) because card classes
// are Tailwind utilities that may shift otherwise; the 63:88 aspect is a real
// Unmatched card ratio and is unlikely to be renamed.
//
// The hero header uses label words (START HEALTH, MOVE, SPECIAL ABILITY) which
// we anchor to by the neighbouring text. Attack type (melee/ranged) is only
// present as an <img alt="Melee|Ranged"> - there is no plain text label.
//
// INVARIANT: warnings are returned instead of throwing, so a partially broken
// page still yields data for the good fields. Downstream code should treat an
// empty field + a warning as "site shape changed, re-probe".
const detailPageScript = `
() => {
  const main = document.querySelector('main');
  if (!main) return JSON.stringify({ error: 'main not found' });
  const warnings = [];

  const lines = main.innerText.split('\n').map(s => s.trim()).filter(Boolean);
  const name = lines[0] || '';
  // "<name>" then first number is hero health.
  const health = (lines[1] && /^\d+$/.test(lines[1])) ? lines[1] : '';
  if (!health) warnings.push('hero health not found at position 1');

  const moveIdx = lines.indexOf('MOVE');
  const move = moveIdx > 0 ? lines[moveIdx - 1] : '';
  if (!move) warnings.push('MOVE label not found');

  const abilityIdx = lines.indexOf('SPECIAL ABILITY');
  const abilityText = abilityIdx >= 0 ? (lines[abilityIdx + 1] || '') : '';
  if (!abilityText) warnings.push('SPECIAL ABILITY text not found');

  // Attack type: the first hero-header <img alt="Melee|Ranged"> is the hero's
  // attack type. Later ones belong to sidekicks or inline art.
  const mrImgs = Array.from(main.querySelectorAll('img[alt]'))
    .map(img => img.getAttribute('alt'))
    .filter(a => /^(Melee|Ranged)$/i.test(a));
  const attackType = mrImgs[0] || '';
  if (!attackType) warnings.push('hero attack type icon (Melee/Ranged) not found');

  // Sidekick detection: some heroes (e.g. Doctor Strange + Wong) render a
  // secondary stat block before SPECIAL ABILITY. We detect any "START HEALTH:"
  // label (with colon) which marks a sidekick entry.
  const sidekicks = [];
  for (let i = 0; i < lines.length; i++) {
    if (lines[i] === 'START HEALTH:') {
      const skName = i > 0 ? lines[i - 1] : '';
      const skHealth = (lines[i + 1] && /^\d+$/.test(lines[i + 1])) ? lines[i + 1] : '';
      sidekicks.push({ name: skName, health: skHealth });
    }
  }
  // Attach sidekick attack types from remaining Melee/Ranged alts (one per
  // sidekick, in order). Only record when there are enough icons to match.
  if (sidekicks.length > 0 && mrImgs.length >= 1 + sidekicks.length) {
    for (let i = 0; i < sidekicks.length; i++) {
      sidekicks[i].attackType = mrImgs[1 + i] || '';
    }
  }

  const deckMatch = main.innerText.match(/(\d+)\s+Cards/);
  const deckTotal = deckMatch ? deckMatch[1] : '';

  const cardEls = main.querySelectorAll('div.aspect-\\[63\\/88\\]');
  const cards = [];
  for (const card of cardEls) {
    const typeImg = card.querySelector('img[alt]');
    const cardType = typeImg ? typeImg.getAttribute('alt') : '';
    // The value span lives as a sibling of the type icon, inside the same
    // colored badge. Schemes have no printed value so the span is absent or
    // non-numeric; we keep the raw string and let downstream code coerce.
    let value = '';
    if (typeImg && typeImg.parentElement) {
      const vSpan = typeImg.parentElement.querySelector('span');
      if (vSpan) value = vSpan.textContent.trim();
      if (!/^\d+$/.test(value)) value = '';
    }
    const h3 = card.querySelector('h3');
    const cardName = h3 ? h3.textContent.trim() : '';
    const pEl = card.querySelector('p');
    const text = pEl ? pEl.textContent.trim() : '';

    const bottom = card.querySelector('div.border-t');
    let boost = '', banner = '', copies = '';
    if (bottom) {
      const spans = Array.from(bottom.querySelectorAll('span'));
      const boostSpan = spans.find(s => /BOOST/.test(s.textContent));
      if (boostSpan) boost = boostSpan.textContent.replace(/BOOST\s*/i, '').trim();
      const copiesSpan = spans.find(s => /^x\d+$/i.test(s.textContent.trim()));
      if (copiesSpan) copies = copiesSpan.textContent.trim();
      const bannerSpan = spans.find(s => !/BOOST/.test(s.textContent) && !/^x\d+$/i.test(s.textContent.trim()));
      if (bannerSpan) {
        // Banner wraps the copy count in a nested span; take the leading text
        // node only so we don't glue "SPIDERMAN x3" together.
        const leading = bannerSpan.childNodes[0] && bannerSpan.childNodes[0].nodeValue;
        banner = (leading ? leading : bannerSpan.textContent.replace(/x\d+\s*$/, '')).trim();
      }
    }

    cards.push({
      name: cardName,
      type: cardType,
      value,
      banner,
      boost,
      copies,
      text,
    });
  }
  if (cards.length === 0) warnings.push('no card containers found - selector may have changed');

  return JSON.stringify({
    name, health, move, attackType, abilityText,
    deckTotal, sidekicks, cards, warnings,
  });
}
`

// AI-AGENT: END detail-extractor

// AI-AGENT: SECTION cli-entry
func main() {
	mode := flag.String("mode", "list", "scrape mode: list (phase 1, hero index) or details (phase 2, per-hero pages)")
	outPath := flag.String("out", "", "output file path; empty means stdout")
	listURL := flag.String("url", "https://www.unmatchedarena.com/heroes", "list page URL (mode=list)")
	baseURL := flag.String("base", "https://www.unmatchedarena.com", "base URL used to build /heroes/<slug> in mode=details")
	slugsArg := flag.String("slugs", "", "comma-separated hero slugs (mode=details); e.g. spiderman,she-hulk")
	fromFile := flag.String("from", "", "path to a phase 1 JSON dump whose heroes[].slug entries will be scraped (mode=details)")
	showBrowser := flag.Bool("show", false, "show the browser window (debug)")
	timeout := flag.Duration("timeout", 60*time.Second, "overall scrape timeout")
	perPage := flag.Duration("per-page", 20*time.Second, "per-page timeout inside details mode")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	switch *mode {
	case "list":
		heroes, err := runList(ctx, *listURL, *showBrowser)
		if err != nil {
			fail(err)
		}
		doc := listDump{
			Source:    *listURL,
			ScrapedAt: time.Now().UTC(),
			Count:     len(heroes),
			Heroes:    heroes,
		}
		emit(*outPath, doc, fmt.Sprintf("wrote %d heroes to", len(heroes)))
	case "details":
		slugs, err := resolveSlugs(*slugsArg, *fromFile)
		if err != nil {
			fail(err)
		}
		if len(slugs) == 0 {
			fail(errors.New("mode=details requires -slugs or -from"))
		}
		details, errs, err := runDetails(ctx, *baseURL, slugs, *showBrowser, *perPage)
		if err != nil {
			fail(err)
		}
		doc := detailsDump{
			Source:    *baseURL + "/heroes/<slug>",
			ScrapedAt: time.Now().UTC(),
			Count:     len(details),
			Heroes:    details,
			Errors:    errs,
		}
		emit(*outPath, doc, fmt.Sprintf("wrote %d hero details (%d errors) to", len(details), len(errs)))
	default:
		fail(fmt.Errorf("unknown -mode %q (want list or details)", *mode))
	}
}

// AI-AGENT: END cli-entry

func emit(outPath string, doc any, okMsg string) {
	payload, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		fail(err)
	}
	if outPath == "" {
		fmt.Println(string(payload))
		return
	}
	if err := os.WriteFile(outPath, payload, 0o644); err != nil {
		fail(err)
	}
	fmt.Fprintf(os.Stderr, "%s %s\n", okMsg, outPath)
}

// resolveSlugs merges -slugs and -from into a deduplicated ordered list. The
// phase 1 file shape is the same one this tool emits in mode=list.
func resolveSlugs(inline, filePath string) ([]string, error) {
	seen := map[string]bool{}
	var slugs []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		slugs = append(slugs, s)
	}
	for s := range strings.SplitSeq(inline, ",") {
		add(s)
	}
	if filePath != "" {
		payload, err := os.ReadFile(filePath)
		if err != nil {
			return nil, fmt.Errorf("read -from %q: %w", filePath, err)
		}
		var doc listDump
		if err := json.Unmarshal(payload, &doc); err != nil {
			return nil, fmt.Errorf("decode -from %q: %w", filePath, err)
		}
		for _, h := range doc.Heroes {
			add(h.Slug)
		}
	}
	return slugs, nil
}

// AI-AGENT: SECTION rod-driver
// browserSession boots headless Chromium with the workarounds required on this
// project's Windows hosts, and hands back a connected browser plus a cleanup
// function the caller must defer.
// AI-AGENT: INVARIANT the ctx deadline must cancel the browser cleanly -
// AI-AGENT: Browser.Context(ctx) propagates timeouts so pages abort.
func browserSession(ctx context.Context, showBrowser bool) (*rod.Browser, func(), error) {
	// AI-AGENT: Leakless(false) is required on Windows - the leakless.exe
	// helper is flagged by Defender as "potentially unwanted software".
	// Trade-off: if this process is killed abnormally, Chromium may linger.
	l := launcher.New().Headless(!showBrowser).Leakless(false)
	// AI-AGENT: Prefer a system Chrome/Edge when available. The auto-downloaded
	// Chromium failed with a side-by-side config error on this Windows host,
	// so reusing an installed browser is more reliable.
	if bin, ok := launcher.LookPath(); ok {
		l = l.Bin(bin)
	}
	controlURL, err := l.Launch()
	if err != nil {
		return nil, nil, fmt.Errorf("launch browser: %w", err)
	}
	browser := rod.New().ControlURL(controlURL).Context(ctx)
	if err := browser.Connect(); err != nil {
		l.Cleanup()
		return nil, nil, fmt.Errorf("connect browser: %w", err)
	}
	cleanup := func() {
		browser.MustClose()
		l.Cleanup()
	}
	return browser, cleanup, nil
}

func runList(ctx context.Context, url string, showBrowser bool) ([]heroListing, error) {
	browser, cleanup, err := browserSession(ctx, showBrowser)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	page, err := browser.Page(proto.TargetCreateTarget{URL: url})
	if err != nil {
		return nil, fmt.Errorf("open page: %w", err)
	}
	if err := page.WaitLoad(); err != nil {
		return nil, fmt.Errorf("wait load: %w", err)
	}
	// Wait until at least one hero link is rendered - the SPA hydrates after load.
	if err := page.Timeout(20 * time.Second).
		WaitElementsMoreThan(`a[href^="/heroes/"]`, 0); err != nil {
		return nil, fmt.Errorf("wait hero links: %w", err)
	}
	res, err := page.Eval(listPageScript)
	if err != nil {
		return nil, fmt.Errorf("eval list script: %w", err)
	}
	var parsed struct {
		Error  string        `json:"error"`
		Heroes []heroListing `json:"heroes"`
	}
	if err := json.Unmarshal([]byte(res.Value.Str()), &parsed); err != nil {
		return nil, fmt.Errorf("decode script result: %w", err)
	}
	if parsed.Error != "" {
		return nil, fmt.Errorf("list script: %s", parsed.Error)
	}
	return parsed.Heroes, nil
}

// runDetails walks the given slugs sequentially so we do not hammer the site.
// One browser, one page, reused across slugs. Errors on individual slugs are
// captured and returned; a single slug failing does not abort the whole run.
func runDetails(ctx context.Context, baseURL string, slugs []string, showBrowser bool, perPage time.Duration) ([]heroDetail, []detailError, error) {
	browser, cleanup, err := browserSession(ctx, showBrowser)
	if err != nil {
		return nil, nil, err
	}
	defer cleanup()

	var out []heroDetail
	var errs []detailError
	for _, slug := range slugs {
		url := strings.TrimRight(baseURL, "/") + "/heroes/" + slug
		detail, err := scrapeDetail(browser, slug, url, perPage)
		if err != nil {
			errs = append(errs, detailError{Slug: slug, Message: err.Error()})
			fmt.Fprintf(os.Stderr, "scrape %s: %v\n", slug, err)
			continue
		}
		out = append(out, detail)
	}
	return out, errs, nil
}

func scrapeDetail(browser *rod.Browser, slug, url string, perPage time.Duration) (heroDetail, error) {
	page, err := browser.Page(proto.TargetCreateTarget{URL: url})
	if err != nil {
		return heroDetail{}, fmt.Errorf("open page: %w", err)
	}
	defer page.Close()

	if err := page.WaitLoad(); err != nil {
		return heroDetail{}, fmt.Errorf("wait load: %w", err)
	}
	// Gate on either the hero header ("START HEALTH") or the 404 body.
	// A proper detail page surfaces START HEALTH once SPA hydration is done.
	if err := page.Timeout(perPage).WaitElementsMoreThan(`main`, 0); err != nil {
		return heroDetail{}, fmt.Errorf("wait main: %w", err)
	}
	// The label "START HEALTH" marks a real hero page; when it is missing
	// and "Hero Not Found" is in main, the slug is wrong.
	if _, err := page.Timeout(perPage).ElementR(`main`, "START HEALTH"); err != nil {
		body, _ := page.Eval(`() => document.querySelector('main') ? document.querySelector('main').innerText.slice(0, 200) : ''`)
		return heroDetail{}, fmt.Errorf("no START HEALTH found (body prefix: %q)", body.Value.Str())
	}

	res, err := page.Eval(detailPageScript)
	if err != nil {
		return heroDetail{}, fmt.Errorf("eval detail script: %w", err)
	}
	var parsed struct {
		Error       string     `json:"error"`
		Name        string     `json:"name"`
		Health      string     `json:"health"`
		Move        string     `json:"move"`
		AttackType  string     `json:"attackType"`
		AbilityText string     `json:"abilityText"`
		DeckTotal   string     `json:"deckTotal"`
		Sidekicks   []sidekick `json:"sidekicks"`
		Cards       []heroCard `json:"cards"`
		Warnings    []string   `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(res.Value.Str()), &parsed); err != nil {
		return heroDetail{}, fmt.Errorf("decode detail script: %w", err)
	}
	if parsed.Error != "" {
		return heroDetail{}, fmt.Errorf("detail script: %s", parsed.Error)
	}
	return heroDetail{
		Slug:        slug,
		URL:         url,
		Name:        parsed.Name,
		Health:      parsed.Health,
		Move:        parsed.Move,
		AttackType:  parsed.AttackType,
		AbilityText: parsed.AbilityText,
		DeckTotal:   parsed.DeckTotal,
		Sidekicks:   parsed.Sidekicks,
		Cards:       parsed.Cards,
		Warnings:    parsed.Warnings,
	}, nil
}

// AI-AGENT: END rod-driver

func fail(err error) {
	fmt.Fprintln(os.Stderr, "scrape-heroes:", err)
	os.Exit(1)
}
