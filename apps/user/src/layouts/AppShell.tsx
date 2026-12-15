import { NavLink, Outlet } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { api, isAuthMe } from '@geo/api-client';
import { APP_NAV, APP_ROUTES } from '@geo/config';
import { Button, cn, Dropdown, DropdownContent, DropdownItem, DropdownTrigger } from '@geo/ui';
import { useTheme } from '@geo/ui';
import { SignInRequired } from '../components/SignInRequired';

const icons: Record<string, string> = {
  home: '⌂',
  map: '◎',
  devices: '▣',
  places: '◇',
  more: '⋯',
};

function NavItems({ className }: { className?: string }) {
  return (
    <nav className={cn('flex gap-1', className)} aria-label="Primary">
      {APP_NAV.map((item) => (
        <NavLink
          key={item.id}
          to={item.path}
          end={item.path === APP_ROUTES.home}
          className={({ isActive }) =>
            cn(
              'flex flex-1 flex-col items-center justify-center gap-0.5 rounded-geo px-2 py-2 text-[11px] font-medium transition lg:flex-row lg:justify-start lg:gap-3 lg:px-3 lg:py-2.5 lg:text-sm',
              isActive
                ? 'bg-accent/15 text-accent'
                : 'text-text-muted hover:bg-surface-elevated hover:text-text',
            )
          }
        >
          <span className="text-base leading-none lg:text-sm" aria-hidden>
            {icons[item.icon] ?? '•'}
          </span>
          <span>{item.label}</span>
        </NavLink>
      ))}
    </nav>
  );
}

export function AppShell() {
  const { theme, setTheme } = useTheme();
  const meQ = useQuery({
    queryKey: ['auth', 'me'],
    queryFn: () => api.auth.me(),
    retry: false,
  });
  // Prefer cached owner data over a later refetch failure (focus/stale invalidation).
  const signedIn = isAuthMe(meQ.data);

  if (!signedIn) {
    if ((meQ.isPending || meQ.isLoading) && !meQ.data) {
      return (
        <div className="flex min-h-full items-center justify-center p-6 text-sm text-text-muted">
          Checking session…
        </div>
      );
    }
    if (meQ.isError) {
      return (
        <div className="mx-auto flex w-full max-w-lg flex-col gap-4 p-6">
          <p className="geo-mono text-[11px] uppercase tracking-[0.2em] text-accent-2">GEO Sentinel</p>
          <h1 className="text-2xl font-semibold tracking-tight text-text">Session check failed</h1>
          <p className="text-sm text-text-muted">
            Could not reach the auth service. Check that core-api is running, then retry.
          </p>
          <Button variant="secondary" onClick={() => void meQ.refetch()}>
            Retry
          </Button>
        </div>
      );
    }
    if (meQ.isSuccess) {
      return <SignInRequired />;
    }
    return (
      <div className="flex min-h-full items-center justify-center p-6 text-sm text-text-muted">
        Checking session…
      </div>
    );
  }

  return (
    <div className="flex min-h-full flex-col lg:flex-row">
      <aside className="hidden w-60 shrink-0 border-r border-border bg-surface/80 p-4 lg:flex lg:flex-col">
        <div className="mb-8">
          <p className="geo-mono text-[10px] uppercase tracking-[0.25em] text-accent">GEO</p>
          <h1 className="text-lg font-semibold text-text">Sentinel</h1>
          <p className="mt-1 text-xs text-text-muted">Command center</p>
        </div>
        <NavItems className="flex-col" />
        <div className="mt-auto pt-6">
          <Dropdown>
            <DropdownTrigger asChild>
              <Button variant="ghost" size="sm" className="w-full justify-start">
                Theme: {theme}
              </Button>
            </DropdownTrigger>
            <DropdownContent>
              {(['dark', 'light', 'system'] as const).map((mode) => (
                <DropdownItem key={mode} onSelect={() => setTheme(mode)}>
                  {mode}
                </DropdownItem>
              ))}
            </DropdownContent>
          </Dropdown>
        </div>
      </aside>

      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        <header className="flex items-center justify-between border-b border-border bg-surface/70 px-4 py-3 backdrop-blur lg:hidden">
          <div>
            <p className="geo-mono text-[10px] uppercase tracking-[0.25em] text-accent">GEO Sentinel</p>
          </div>
          <Dropdown>
            <DropdownTrigger asChild>
              <Button variant="ghost" size="sm">
                Theme
              </Button>
            </DropdownTrigger>
            <DropdownContent>
              {(['dark', 'light', 'system'] as const).map((mode) => (
                <DropdownItem key={mode} onSelect={() => setTheme(mode)}>
                  {mode}
                </DropdownItem>
              ))}
            </DropdownContent>
          </Dropdown>
        </header>

        <main className="min-h-0 flex-1 overflow-auto">
          <Outlet />
        </main>

        <div className="sticky bottom-0 z-30 border-t border-border bg-surface/95 px-2 pb-[env(safe-area-inset-bottom)] pt-1 backdrop-blur lg:hidden">
          <NavItems />
        </div>
      </div>
    </div>
  );
}
