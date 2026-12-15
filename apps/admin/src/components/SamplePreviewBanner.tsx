export function SamplePreviewBanner({ detail }: { detail?: string }) {
  return (
    <div
      role="status"
      aria-live="polite"
      className="mb-4 rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm"
    >
      <p className="geo-mono text-xs font-semibold uppercase tracking-[0.16em] text-warning">
        Not live — sample preview
      </p>
      <p className="mt-1 text-text">
        {detail ??
          'Values shown on this screen are static preview placeholders, not live telemetry from your deployment.'}
      </p>
    </div>
  );
}
