# Prompt Checklist

Current status: initial Stage 1 bootstrap only. The prompt is not complete yet.

## Implemented

- [x] Use Go 1.24.7 for the backend engine module.
- [x] Keep the current engine layer free of HTTP, WebSocket, and UI concerns.
- [x] Expose engine entry points for `CreateMatch`, `GetPublicState`, `ListAvailableActions`, and `SubmitAction`.
- [x] Keep match state serializable and self-contained enough for inspection and debugging.
- [x] Make state transitions deterministic for the current engine slice.
- [x] Produce an event log for game-changing actions in the current engine slice.
- [x] Implement a pure engine state model with players, fighters, hands, decks, discard piles, turn state, pending attack state, winner state, and event log.
- [x] Implement core 2-player turn flow for the current slice: maneuver, scheme, attack, defense choice, combat resolution, damage, defeat, cleanup discard to 7, and turn progression.
- [x] Implement exhaustion from empty-deck draws in the current slice.
- [x] Implement simultaneous hero defeat resolution in favor of the player whose turn it is.
- [x] Implement `Spidey-Sense` printed-value announcement handling for Spider-Man attacks against him.
- [x] Implement `Just Throw Something` as a start-of-turn choice for She-Hulk.
- [x] Support sidekicks as full engine participants across setup, movement, targeting, combat, defeat, and content loading.
- [x] Add a text/CLI simulator entry point under `cmd/unmatched-cli`.
- [x] Add automated tests for serialization, turn buffs, start-turn ability flow, combat interaction, cleanup discard flow, and hidden-information redaction.
- [x] Add a normalized content area under `rules/normalized` and normalize the raw Brains and Brawn character file into a machine-friendly schema.
- [x] Load official content from files instead of relying on the current hardcoded demo catalog.

## Still Needed From `prompt.md`

- [x] Run a full standard 2-player Unmatched match with official complete content, not only the current demo slice.
- [x] Normalize and verify official BOOST values, attack types, allowed fighters, and complete decklists against the official PDFs.
- [x] Resolve the current Doctor Strange raw-content mismatch where the imported deck totals 29 cards instead of the expected 30.
- [x] Implement Doctor Strange `Dark Pact` (damage_friendly_fighter handler; Wong-alive precondition; 2 tests).
- [x] Implement blind boost rules: empty-deck boost draw yields 0 value with no exhaustion damage.
- [x] Implement the rest of Spider-Man, She-Hulk, and Doctor Strange official card behaviors (all wired in normalize.go; targeted tests for web-shooters, wall-crawler, FNSM, with-great-power, omega-level-threat, nerve-cluster-strike, green-energy, double-jeopardy, jennifer-walters-esq, dark-pact).
- [ ] Implement battlefield items, including setup placement, action use, combat attachment timing, cancellation rules, and cleanup.
- [ ] Represent official battlefield item tokens and other set-specific board objects in the game state.
- [ ] Replace the demo battlefield with official battlefield data and official placement logic.
- [ ] Add a richer pending-effects / queue / required-choice model for broader card and rules coverage.
- [x] Split `engine.go` into focused files: engine_core.go, engine_combat.go, engine_effects.go, engine_helpers.go.
- [ ] Add deterministic replay support from snapshots and/or events.
- [ ] Add explicit save/load and persistence workflows.
- [ ] Expose the engine through a server-ready API boundary beyond the current in-process package API.
- [ ] Implement the session server layer.
- [ ] Implement room management, match/session creation, auth integration, timers, reconnect flows, and state synchronization.
- [ ] Implement transport adapters such as REST and WebSocket.
- [ ] Ensure the server fully owns authoritative gameplay for networked sessions.
- [ ] Add broader automated coverage requested by the prompt: effect unit tests, scenario tests, golden/replay tests, and property/fuzz tests.
- [ ] Validate all rule-sensitive behavior only against official Restoration Games rulebooks for future changes and remaining features.
- [ ] Add UI clients later on top of the authoritative server contract if that stage is requested.
