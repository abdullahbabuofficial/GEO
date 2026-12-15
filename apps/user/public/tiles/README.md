# Self-hosted PMTiles packs

Place OpenMapTiles-compatible `.pmtiles` archives here (for example `region.pmtiles`) and set:

```bash
VITE_PMTILES_URL=/tiles/region.pmtiles
```

`@geo/maps` registers the `pmtiles://` protocol and swaps the dark basemap to the pack when the URL is set. Packs are owner-hosted and intentionally not committed — keep region extracts out of git.
