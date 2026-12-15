import { Navigate, NavLink, Outlet, useLocation } from 'react-router-dom';
import { ADMIN_NAV, ADMIN_ROUTES } from '@geo/config';
import { Button, cn } from '@geo/ui';
import { useAdminStore } from '../store/adminStore';

export function AdminShell() {
  const stepUpOk = useAdminStore((s) => s.stepUpOk);
  const clearStepUp = useAdminStore((s) => s.clearStepUp);
  const location = useLocation();

  if (!stepUpOk && location.pathname !== ADMIN_ROUTES.stepUp) {
    return <Navigate to={ADMIN_ROUTES.stepUp} replace state={{ from: location.pathname }} />;
  }

  if (!stepUpOk) {
    return <Outlet />;
  }

  return (
    <div className="flex min-h-full">
      <aside className="hidden w-56 shrink-0 border-r border-border bg-surface/90 p-4 md:block">
        <p className="geo-mono text-[10px] uppercase tracking-[0.25em] text-critical">GEO Admin</p>
        <h1 className="mt-1 text-lg font-semibold text-text">Control plane</h1>
        <nav className="mt-8 flex flex-col gap-1" aria-label="Admin">
          {ADMIN_NAV.map((item) => (
            <NavLink
              key={item.id}
              to={item.path}
              end={item.path === ADMIN_ROUTES.home}
              className={({ isActive }) =>
                cn(
                  'rounded-geo px-3 py-2 text-sm transition',
                  isActive
                    ? 'bg-critical/15 text-critical'
                    : 'text-text-muted hover:bg-surface-elevated hover:text-text',
                )
              }
            >
              {item.label}
            </NavLink>
          ))}
        </nav>
        <Button variant="ghost" size="sm" className="mt-8" onClick={clearStepUp}>
          End step-up session
        </Button>
      </aside>
      <main className="min-w-0 flex-1">
        <div className="border-b border-border px-4 py-3 md:hidden">
          <p className="geo-mono text-[10px] uppercase tracking-[0.2em] text-critical">Admin</p>
          <nav className="mt-2 flex gap-2 overflow-x-auto" aria-label="Admin mobile">
            {ADMIN_NAV.map((item) => (
              <NavLink
                key={item.id}
                to={item.path}
                className={({ isActive }) =>
                  cn(
                    'whitespace-nowrap rounded-geo px-3 py-1 text-xs',
                    isActive ? 'bg-critical/20 text-critical' : 'bg-surface text-text-muted',
                  )
                }
              >
                {item.label}
              </NavLink>
            ))}
          </nav>
        </div>
        <Outlet />
      </main>
    </div>
  );
}
