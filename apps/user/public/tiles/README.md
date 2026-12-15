# Self-hosted PMTiles packs

The user app does not load a third-party basemap. With `VITE_PMTILES_URL` unset, `@geo/maps` paints a blank dark canvas: no tile sources, and no requests to `tile.openstreetmap.org` or any other host.

To show geography, place an OpenMapTiles-compatible `.pmtiles` archive in this directory (for example `region.pmtiles`) and set a same-origin URL. Do not commit a country or regional archive. Packs stay on the operator's host and out of git.

Production builds use Vite `base` `/app/`, so a file at `apps/user/public/tiles/region.pmtiles` is served at `/app/tiles/region.pmtiles` (not `/tiles/...`).

```bash
# Preferred for nginx /app deploy (site-absolute, same origin):
VITE_PMTILES_URL=/app/tiles/region.pmtiles

# Or relative — joined with Vite BASE_URL (/app/ in prod, / in dev):
VITE_PMTILES_URL=tiles/region.pmtiles
```

Absolute `http(s)` pack URLs are used only when they match the page origin. Any other host, including `https://tile.openstreetmap.org`, is ignored and the map stays blank.

`@geo/maps` registers the `pmtiles://` protocol and swaps the blank canvas for that pack when the URL resolves.
