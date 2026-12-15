import { useQuery } from '@tanstack/react-query';
import { api, deriveViewState, isAuthBarrierError } from '@geo/api-client';
import { Button } from '@geo/ui';
import { classifyAdminError, formatBytes, formatTimestamp } from '../lib/adminFormat';
import { AdminDemoPage } from './AdminDemoPage';

export function BackupsPage() {
  const backupsQ = useQuery({
    queryKey: ['admin', 'backups'],
    queryFn: () => api.admin.backups(),
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });

  const data = backupsQ.data;
  const backups = data?.backups ?? [];
  const dirConfigured = data?.backup_dir_configured;
  const dirReadable = data?.readable;
  const retentionDays = data?.retention_days;
  const totalBytes = backups.reduce((sum, entry) => sum + (entry.size_bytes || 0), 0);

  const derivedState = deriveViewState([backupsQ], backupsQ.isSuccess && backups.length === 0);

  const errorInfo = classifyAdminError(backupsQ.error, {
    authDescription:
      'Backup inventory requires an authenticated owner session with a fresh hardware passkey verification.',
    fallbackDescription: 'Could not load backup inventory. Try again shortly.',
  });

  const retentionSuffix =
    typeof retentionDays === 'number'
      ? ` Configured retention policy: ${retentionDays} day${retentionDays === 1 ? '' : 's'}.`
      : '';

  const emptyTitle =
    dirConfigured === false
      ? 'Backup directory not configured'
      : dirReadable === false
        ? 'Backup directory unreadable'
        : 'No backup archives found';

  const emptyDescription =
    dirConfigured === false
      ? `GEO_BACKUP_DIR is not configured on the server host. Mount an encrypted backup archive directory and set GEO_BACKUP_DIR to inspect archive files.${retentionSuffix}`
      : dirReadable === false
        ? `GEO_BACKUP_DIR is configured, but the server could not read the directory. Verify mount path and permissions.${retentionSuffix}`
        : dirConfigured === true
          ? `GEO_BACKUP_DIR is configured, but no backup archive files are currently present.${retentionSuffix}`
          : `No backup archive files were reported. Verify that GEO_BACKUP_DIR is configured and that scheduled backup runs have completed.${retentionSuffix}`;

  return (
    <AdminDemoPage
      title="Backups"
      description="Live encrypted backup archive inventory from the server backup directory."
      derivedState={derivedState}
      errorTitle={errorInfo.title}
      errorDescription={errorInfo.description}
      emptyTitle={emptyTitle}
      emptyDescription={emptyDescription}
      onRetry={() => void backupsQ.refetch()}
      headerActions={
        <Button
          variant="secondary"
          size="md"
          className="min-h-11"
          disabled={backupsQ.isFetching}
          onClick={() => void backupsQ.refetch()}
        >
          {backupsQ.isFetching ? 'Refreshing…' : 'Refresh'}
        </Button>
      }
    >
      <div className="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-geo border border-border bg-surface px-4 py-3 text-xs">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
          <span>
            <span className="text-text-muted">Archives: </span>
            <span className="geo-mono tabular-nums font-medium text-text">{backups.length}</span>
          </span>
          <span>
            <span className="text-text-muted">Total size: </span>
            <span className="geo-mono tabular-nums font-medium text-text">
              {formatBytes(totalBytes)}
            </span>
          </span>
          {typeof retentionDays === 'number' ? (
            <span>
              <span className="text-text-muted">Retention: </span>
              <span className="geo-mono tabular-nums font-medium text-text">
                {retentionDays} day{retentionDays === 1 ? '' : 's'}
              </span>
            </span>
          ) : null}
        </div>
        {dirConfigured === true ? (
          <span className="geo-mono inline-flex items-center rounded-md bg-success/15 px-2 py-0.5 font-medium text-success">
            GEO_BACKUP_DIR active
          </span>
        ) : null}
      </div>

      <ul aria-label="Encrypted backup archives" className="space-y-3 lg:hidden">
        {backups.map((entry) => (
          <li
            key={entry.name}
            className="rounded-geo border border-border bg-surface p-4 text-sm"
          >
            <div className="min-w-0">
              <div className="text-[11px] font-medium uppercase tracking-wide text-text-muted">
                Archive name
              </div>
              <p className="geo-mono mt-1 break-all text-xs font-medium text-text">{entry.name}</p>
            </div>

            <dl className="mt-3 grid gap-2.5 border-t border-border pt-3 text-xs sm:grid-cols-2">
              <div className="min-w-0">
                <dt className="text-[11px] font-medium uppercase tracking-wide text-text-muted">
                  Size
                </dt>
                <dd className="geo-mono mt-0.5 tabular-nums text-text">
                  {formatBytes(entry.size_bytes)}
                </dd>
              </div>
              <div className="min-w-0">
                <dt className="text-[11px] font-medium uppercase tracking-wide text-text-muted">
                  Modified
                </dt>
                <dd
                  className="mt-0.5 tabular-nums text-text-muted"
                  title={entry.modified_at}
                >
                  {formatTimestamp(entry.modified_at)}
                </dd>
              </div>
            </dl>
          </li>
        ))}
      </ul>

      <div
        tabIndex={0}
        role="region"
        aria-label="Encrypted backup archives table"
        className="hidden overflow-x-auto rounded-geo border border-border bg-surface lg:block"
      >
        <table className="w-full border-collapse text-left text-sm">
          <thead>
            <tr className="border-b border-border bg-surface-elevated/60 text-xs uppercase tracking-wide text-text-muted">
              <th scope="col" className="px-4 py-2.5 font-medium">
                Archive name
              </th>
              <th scope="col" className="px-4 py-2.5 font-medium">
                Size
              </th>
              <th scope="col" className="px-4 py-2.5 font-medium">
                Modified
              </th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border">
            {backups.map((entry) => (
              <tr key={entry.name} className="hover:bg-surface-elevated/40">
                <td className="geo-mono break-all px-4 py-3 align-top text-xs font-medium text-text">
                  {entry.name}
                </td>
                <td className="geo-mono whitespace-nowrap tabular-nums px-4 py-3 align-top text-xs text-text-muted">
                  {formatBytes(entry.size_bytes)}
                </td>
                <td
                  className="whitespace-nowrap tabular-nums px-4 py-3 align-top text-xs text-text-muted"
                  title={entry.modified_at}
                >
                  {formatTimestamp(entry.modified_at)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </AdminDemoPage>
  );
}
