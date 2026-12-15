import {
  forwardRef,
  useEffect,
  useImperativeHandle,
  useRef,
  type CSSProperties,
  type HTMLAttributes,
} from 'react';
import maplibregl, { type LngLatLike, type Map, type StyleSpecification } from 'maplibre-gl';
import 'maplibre-gl/dist/maplibre-gl.css';
import { DARK_BASEMAP_STYLE } from './darkBasemap';

export type MapViewHandle = {
  getMap: () => Map | null;
  flyTo: (center: LngLatLike, zoom?: number) => void;
};

export type MapViewProps = Omit<HTMLAttributes<HTMLDivElement>, 'children'> & {
  center?: LngLatLike;
  zoom?: number;
  styleSpec?: StyleSpecification;
  interactive?: boolean;
  onReady?: (map: Map) => void;
};

export const MapView = forwardRef<MapViewHandle, MapViewProps>(function MapView(
  {
    center = [0, 20],
    zoom = 2,
    styleSpec = DARK_BASEMAP_STYLE,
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

  useImperativeHandle(ref, () => ({
    getMap: () => mapRef.current,
    flyTo: (c, z = 14) => {
      mapRef.current?.flyTo({ center: c, zoom: z, essential: true });
    },
  }));

  useEffect(() => {
    if (!containerRef.current || mapRef.current) return;

    const map = new maplibregl.Map({
      container: containerRef.current,
      style: styleSpec,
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
    // Intentionally mount once; center/zoom updates via imperative API.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const mergedStyle: CSSProperties = {
    width: '100%',
    height: '100%',
    minHeight: 240,
    ...style,
  };

  return <div ref={containerRef} className={className} style={mergedStyle} {...rest} />;
});

export default MapView;
