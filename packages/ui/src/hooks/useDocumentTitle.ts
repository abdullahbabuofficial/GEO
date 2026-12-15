import { useEffect } from 'react';

const APP_TITLE = 'GEO Sentinel';

const COORDINATE_PATTERNS: RegExp[] = [
  // Decimal lat/lon pairs separated by comma, slash, or semicolon
  /[+-]?\d{1,3}\.\d+\s*(?:°\s*[NSEW]?)?\s*[,;/]\s*[+-]?\d{1,3}\.\d+(?:\s*°?\s*[NSEW])?/gi,
  // Decimal lat/lon pairs separated by whitespace (at least 2 decimals each)
  /[+-]?\d{1,3}\.\d{2,}\s+(?:°\s*[NSEW]?\s*)?[+-]?\d{1,3}\.\d{2,}(?:\s*°?\s*[NSEW])?/gi,
  // DMS or hemisphere degree notation (e.g. 37°46'29"N, 40.71° N)
  /\d{1,3}\s*°\s*\d{1,2}\s*['′]\s*(?:\d{1,2}(?:\.\d+)?\s*["″]?)?\s*[NSEW]?/gi,
  /[+-]?\d{1,3}(?:\.\d+)?\s*°\s*[NSEW]\b/gi,
  // Explicit lat/lon/lng prefixes
  /\b(?:lat(?:itude)?|lon(?:gitude)?|lng)\s*[:=]?\s*[+-]?\d{1,3}(?:\.\d+)?/gi,
  // Standalone high-precision coordinate decimals (4+ fractional digits)
  /(?<![A-Za-z0-9_])[+-]?\d{1,3}\.\d{4,}(?![A-Za-z0-9_])/g,
];

/**
 * Strips coordinate-like patterns and normalizes whitespace so live or stored
 * coordinates can never leak into `document.title`.
 */
export function sanitizeDocumentTitle(title?: string | null): string {
  if (!title) return '';
  let next = title.replace(/[\r\n\t]+/g, ' ');
  for (const pattern of COORDINATE_PATTERNS) {
    next = next.replace(pattern, ' ');
  }
  next = next
    .replace(/\(\s*[,;/·\-–—]*\s*\)/g, ' ')
    .replace(/\[\s*[,;/·\-–—]*\s*\]/g, ' ')
    .replace(/\s+/g, ' ')
    .replace(/^[\s,;/·\-–—:]+|[\s,;/·\-–—:]+$/g, '')
    .trim();
  return next;
}

export function formatDocumentTitle(title?: string | null): string {
  const clean = sanitizeDocumentTitle(title);
  return clean ? `${clean} · ${APP_TITLE}` : APP_TITLE;
}

/**
 * Sets `document.title` to `${clean} · GEO Sentinel` (or `GEO Sentinel` when
 * empty), defensively stripping coordinate patterns.
 */
export function useDocumentTitle(title?: string | null): void {
  useEffect(() => {
    if (typeof document === 'undefined') return;
    document.title = formatDocumentTitle(title);
  }, [title]);
}
