# Normalized Rules

Current conventions:

- Keep set folders aligned with the existing repo path names.
- Preserve the raw card text verbatim in a dedicated field.
- Use lowercase snake or kebab IDs for stable references.
- Set unresolved fields such as unknown `boost_value` to `null`.
- Record mismatches and missing data in `validation_notes`.

Current status:

- `brains-and-brown/characters.json` is a normalized import from the raw user-maintained JSON.
- It is not yet a fully verified official content package.
- One known mismatch is already surfaced there: the raw Doctor Strange deck import totals 29 copies, while the Brains and Brawn rulebook contents page says each hero has 30 action cards.
