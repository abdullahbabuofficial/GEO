export interface HealthProbeLike {
  name: string;
  status: string;
  detail?: string;
}

export interface HealthSummary {
  /** Status shown on the card. Probe rows override a contradictory aggregate. */
  status: string;
  /** One line under the status: counts, and the probes that are not ok. */
  detail: string;
  okCount: number;
  total: number;
}

/**
 * The health API sets aggregate `degraded` or `down` only when a probe is not
 * `ok` (or when no probes were recorded). The overview used to print that
 * aggregate next to a separate "N/N probes ok" count, so the two lines could
 * disagree. This derives both from the same probe list.
 */
export function summarizeServiceHealth(
  reportedStatus: string | null | undefined,
  components: readonly HealthProbeLike[],
): HealthSummary {
  const reported = reportedStatus?.trim() || '';
  if (components.length === 0) {
    if (!reported || reported === 'ok') {
      return { status: reported || 'unknown', detail: 'No probes yet', okCount: 0, total: 0 };
    }
    return { status: reported, detail: 'No probes reported', okCount: 0, total: 0 };
  }

  const unhealthy = components.filter((component) => component.status !== 'ok');
  const okCount = components.length - unhealthy.length;
  if (unhealthy.length === 0) {
    return {
      status: 'ok',
      detail: `${components.length}/${components.length} probes ok`,
      okCount,
      total: components.length,
    };
  }

  const down = unhealthy.some((component) => component.status === 'down');
  const reasons = unhealthy.map((component) => {
    const detail = component.detail?.trim();
    return detail ? `${component.name}: ${detail}` : `${component.name} ${component.status}`;
  });
  return {
    status: down ? 'down' : 'degraded',
    detail: `${okCount}/${components.length} probes ok · ${reasons.join('; ')}`,
    okCount,
    total: components.length,
  };
}
