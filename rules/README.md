# Rules

`rules/raw` keeps source artifacts as they were collected.

`rules/normalized` is for machine-friendly transforms that are safer to load from code. A normalized file may add stable IDs, split hero and sidekick data, and surface validation notes, but it must not invent missing official values.
