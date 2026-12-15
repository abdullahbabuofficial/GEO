import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const PKG_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const PKG_JSON = JSON.parse(readFileSync(path.join(PKG_DIR, 'package.json'), 'utf8')) as {
  sideEffects?: boolean;
  exports?: Record<string, string>;
};

const STATIC_VALUE_IMPORT_RE =
  /^\s*import\s+(?!type\b)(?:[^'"]+\s+from\s+)?['"]([^'"]+)['"]/gm;

function staticRuntimeImports(source: string): string[] {
  const specs: string[] = [];
  for (const match of source.matchAll(STATIC_VALUE_IMPORT_RE)) {
    specs.push(match[1]);
  }
  return specs;
}

test('package.json declares sideEffects: false and all subpath exports exist', () => {
  assert.equal(PKG_JSON.sideEffects, false);
  assert.ok(PKG_JSON.exports);

  const expectedExports: Record<string, string> = {
    '.': './src/index.ts',
    './pmtiles': './src/pmtiles.ts',
    './basemap': './src/darkBasemap.ts',
    './view': './src/LazyMapView.tsx',
    './draw': './src/GeofenceDraw.tsx',
    './markers': './src/markers.ts',
    './accuracy': './src/accuracyCircle.ts',
  };

  for (const [subpath, target] of Object.entries(expectedExports)) {
    assert.equal(PKG_JSON.exports[subpath], target, `export ${subpath} should map to ${target}`);
    assert.equal(
      existsSync(path.join(PKG_DIR, target)),
      true,
      `export target ${target} must exist`,
    );
  }
});

test('LazyMapView dynamically imports ./MapView and never statically imports maplibre-gl or terra-draw', () => {
  const source = readFileSync(path.join(PKG_DIR, 'src/LazyMapView.tsx'), 'utf8');
  assert.match(source, /\blazy\(\s*\(\)\s*=>\s*import\(\s*['"]\.\/MapView['"]\s*\)\s*\)/);

  const runtimeImports = staticRuntimeImports(source);
  assert.equal(runtimeImports.includes('maplibre-gl'), false);
  assert.equal(runtimeImports.includes('terra-draw'), false);
  assert.equal(runtimeImports.includes('terra-draw-maplibre-gl-adapter'), false);
  assert.equal(runtimeImports.includes('./MapView'), false);
});

test('lightweight modules have zero static runtime imports of heavy map engines', () => {
  const forbidden = new Set([
    'maplibre-gl',
    'terra-draw',
    'terra-draw-maplibre-gl-adapter',
    'pmtiles',
  ]);

  for (const relPath of ['src/pmtiles.ts', 'src/darkBasemap.ts', 'src/accuracyCircle.ts']) {
    const source = readFileSync(path.join(PKG_DIR, relPath), 'utf8');
    const runtimeImports = staticRuntimeImports(source);
    for (const spec of runtimeImports) {
      assert.equal(
        forbidden.has(spec),
        false,
        `${relPath} must not statically import ${spec}`,
      );
    }
  }
});

test('lightweight subpath exports resolve and execute cleanly in Node', async () => {
  const [pmtiles, basemap, accuracy] = await Promise.all([
    import('@geo/maps/pmtiles'),
    import('@geo/maps/basemap'),
    import('@geo/maps/accuracy'),
  ]);

  assert.equal(typeof pmtiles.resolveBasemapStyle, 'function');
  assert.equal(typeof pmtiles.resolvePmtilesURL, 'function');
  assert.equal(typeof pmtiles.ensurePmtilesProtocol, 'function');
  assert.equal(typeof pmtiles.PMTILES_HOOK_NOTES, 'string');

  assert.equal(basemap.DARK_BASEMAP_STYLE, basemap.BLANK_DARK_STYLE);
  assert.deepEqual(basemap.BLANK_DARK_STYLE.sources, {});

  const circle = accuracy.accuracyCircle(0, 0, 100);
  assert.equal(circle.type, 'Feature');
  assert.equal(circle.geometry.type, 'Polygon');
  assert.equal(circle.properties?.radiusM, 100);
});

test('root barrel remains backward-compatible with all public symbols', () => {
  const source = readFileSync(path.join(PKG_DIR, 'src/index.ts'), 'utf8');
  for (const symbol of [
    'LazyMapView',
    'LazyMapViewProps',
    'MapViewProps',
    'MapViewHandle',
    'accuracyCircle',
    'DARK_BASEMAP_STYLE',
    'BLANK_DARK_STYLE',
    'addMarker',
    'GeofenceDraw',
    'attachCircleEditor',
    'GeofenceDrawProps',
    'CircleGeofenceDraft',
    'PMTILES_HOOK_NOTES',
    'ensurePmtilesProtocol',
    'resolveBasemapStyle',
    'resolvePmtilesURL',
    'PmtilesBasemapOptions',
  ]) {
    assert.match(source, new RegExp(`\\b${symbol}\\b`), `src/index.ts must export ${symbol}`);
  }
});
