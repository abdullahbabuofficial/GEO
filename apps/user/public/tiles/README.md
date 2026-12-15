# Self-hosted PMTiles packs

Place OpenMapTiles-compatible `.pmtiles` archives here (for example `region.pmtiles`).

Production builds use Vite `base` `/app/`, so packs are served at `/app/tiles/...` (not `/tiles/...`).

```bash
# Preferred for nginx /app deploy:
VITE_PMTILES_URL=/app/tiles/region.pmtiles

# Or relative — joined with Vite BASE_URL (/app/ in prod, / in dev):
VITE_PMTILES_URL=tiles/region.pmtiles
```

`@geo/maps` registers the `pmtiles://` protocol and swaps the dark basemap when the URL is set. Packs are owner-hosted and intentionally not committed.
