import assert from 'node:assert/strict';
import { test } from 'node:test';
import { BLANK_DARK_STYLE, DARK_BASEMAP_STYLE } from './darkBasemap.ts';
import { resolveBasemapStyle, resolvePmtilesURL } from './pmtiles.ts';

const OSM_TEMPLATE = 'https://tile.openstreetmap.org/{z}/{x}/{y}.png';

function collectedUrls(style: {
  sources?: Record<string, { tiles?: string[]; url?: string }>;
}): string[] {
  const urls: string[] = [];
  for (const source of Object.values(style.sources ?? {})) {
    if (source.tiles) urls.push(...source.tiles);
    if (source.url) urls.push(source.url);
  }
  return urls;
}

test('resolveBasemapStyle with no URL returns the blank style', async () => {
  const style = await resolveBasemapStyle();
  assert.equal(style, BLANK_DARK_STYLE);
  assert.deepEqual(style.sources, {});
  assert.equal(JSON.stringify(style).includes('tile.openstreetmap.org'), false);
});

test('the dark basemap alias is the blank style, not an OSM raster template', () => {
  assert.equal(DARK_BASEMAP_STYLE, BLANK_DARK_STYLE);
  assert.deepEqual(collectedUrls(DARK_BASEMAP_STYLE), []);
});

test('resolvePmtilesURL joins a relative pack with BASE_URL', () => {
  assert.equal(
    resolvePmtilesURL('tiles/region.pmtiles', { BASE_URL: '/app/' }),
    '/app/tiles/region.pmtiles',
  );
  assert.equal(
    resolvePmtilesURL('./tiles/region.pmtiles', { BASE_URL: '/' }),
    '/tiles/region.pmtiles',
  );
  assert.equal(
    resolvePmtilesURL('tiles/region.pmtiles', { BASE_URL: '/app' }),
    '/app/tiles/region.pmtiles',
  );
});

test('resolvePmtilesURL keeps a site-absolute same-origin path', () => {
  assert.equal(
    resolvePmtilesURL('/app/tiles/region.pmtiles', { BASE_URL: '/' }),
    '/app/tiles/region.pmtiles',
  );
});

test('https://tile.openstreetmap.org is not a returned tile template', async () => {
  assert.equal(resolvePmtilesURL(OSM_TEMPLATE), '');
  assert.equal(
    resolvePmtilesURL(OSM_TEMPLATE, { origin: 'https://tile.openstreetmap.org' }),
    '',
  );
  const style = await resolveBasemapStyle({ url: OSM_TEMPLATE });
  assert.equal(style, BLANK_DARK_STYLE);
  assert.deepEqual(style.sources, {});
  for (const template of collectedUrls(style)) {
    assert.equal(template.includes('tile.openstreetmap.org'), false);
  }
  assert.equal(JSON.stringify(style).includes('tile.openstreetmap.org'), false);
});

test('a same-origin absolute pack URL is kept', () => {
  const origin = 'http://127.0.0.1:5174';
  const pack = `${origin}/app/tiles/region.pmtiles`;
  assert.equal(resolvePmtilesURL(pack, { origin }), pack);
});

test('a cross-origin absolute pack URL is dropped', () => {
  assert.equal(
    resolvePmtilesURL('https://cdn.example.com/region.pmtiles', {
      origin: 'http://127.0.0.1:5174',
    }),
    '',
  );
  assert.equal(resolvePmtilesURL('//tile.openstreetmap.org/1.png'), '');
});

test('a pack URL still resolves to blank when the protocol cannot register', async () => {
  const style = await resolveBasemapStyle({ url: '/app/tiles/region.pmtiles' });
  assert.deepEqual(style.sources, {});
  assert.equal(JSON.stringify(style).includes('openstreetmap.org'), false);
});

test('an unset env URL is blank', () => {
  assert.equal(resolvePmtilesURL(undefined, { VITE_PMTILES_URL: '   ', BASE_URL: '/app/' }), '');
});
