import {
  forwardRef,
  useEffect,
  useImperativeHandle,
  useRef,
  useState,
  type CSSProperties,
  type HTMLAttributes,
} from 'react';
import maplibregl, { type LngLatLike, type Map, type StyleSpecification } from 'maplibre-gl';
import 'maplibre-gl/dist/maplibre-gl.css';
import { BLANK_DARK_STYLE } from './darkBasemap';
import { resolveBasemapStyle } from './pmtiles';

export type { LngLatLike, Map, StyleSpecification };

export type MapViewHandle = {
  getMap: () => Map | null;
  flyTo: (center: LngLatLike, zoom?: number) => void;
};

export type MapViewProps = Omit<HTMLAttributes<HTMLDivElement>, 'children'> & {
  center?: LngLatLike;
  zoom?: number;
  styleSpec?: StyleSpecification;
  /** When true (default), use a same-origin PMTiles pack when one is configured. */
  preferPmtiles?: boolean;
  interactive?: boolean;
  onReady?: (map: Map) => void;
};

export const MapView = forwardRef<MapViewHandle, MapViewProps>(function MapView(
  {
    center = [0, 20],
    zoom = 2,
    styleSpec,
    preferPmtiles = true,
    interactive = true,
    onReady,
    className,
    style,
    ...rest
  },
  ref,
) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const mapRef = useRef<Map | null>(null);
  const onReadyRef = useRef(onReady);
  onReadyRef.current = onReady;
  const [resolvedStyle, setResolvedStyle] = useState<StyleSpecification | null>(
    styleSpec ?? (preferPmtiles ? null : BLANK_DARK_STYLE),
  );

  useImperativeHandle(ref, () => ({
    getMap: () => mapRef.current,
    flyTo: (c, z = 14) => {
      mapRef.current?.flyTo({ center: c, zoom: z, essential: true });
    },
  }));

  useEffect(() => {
    if (styleSpec) {
      setResolvedStyle(styleSpec);
      return;
    }
    if (!preferPmtiles) {
      setResolvedStyle(BLANK_DARK_STYLE);
      return;
    }
    let cancelled = false;
    void resolveBasemapStyle().then((s) => {
      if (!cancelled) setResolvedStyle(s);
    });
    return () => {
      cancelled = true;
    };
  }, [styleSpec, preferPmtiles]);

  useEffect(() => {
    if (!containerRef.current || mapRef.current || !resolvedStyle) return;

    const map = new maplibregl.Map({
      container: containerRef.current,
      style: resolvedStyle,
      center,
      zoom,
      attributionControl: { compact: true },
      interactive,
    });

    map.addControl(new maplibregl.NavigationControl({ visualizePitch: true }), 'top-right');
    mapRef.current = map;

    map.on('load', () => {
      onReadyRef.current?.(map);
    });

    return () => {
      map.remove();
      mapRef.current = null;
    };
    // Intentionally mount once style is ready; center/zoom updates via imperative API.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [resolvedStyle]);

  const mergedStyle: CSSProperties = {
    width: '100%',
    height: '100%',
    minHeight: 240,
    ...style,
  };

  return <div ref={containerRef} className={className} style={mergedStyle} {...rest} />;
});

export default MapView;
