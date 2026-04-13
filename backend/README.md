# Backend

`backend/engine` is the pure rules layer. It owns match state, legal action discovery, action validation, state transitions, and event logging with no HTTP, WebSocket, or UI coupling.

`backend/content` holds the current starter content package. The first slice is intentionally narrow: Spider-Man vs She-Hulk on a small demo battlefield, using official card names and hero abilities from the Brains and Brawn rulebook examples to prove the engine loop before expanding to full decks and official maps.

Rules implemented in this slice are grounded in the local PDFs:

- `rules/UN-Adventures_Core-rules_EN_Light.pdf`: setup, movement, maneuver draw/exhaustion, scheme, attack legality, combat timing, hand limit, defeat, and simultaneous hero defeat.
- `rules/brains-and-brown/UM-M-BaB-Rulebook.pdf`: Spider-Man `Spidey-Sense`, She-Hulk `Just Throw Something`, and the rulebook-example cards included in the demo content.

Current non-goals:
- session server and transports
- full official decklists
- battlefield items
- Doctor Strange and blind boost
- 3-4 player formats
