import { Navigate, Route, Routes } from 'react-router-dom';
import { ADMIN_ROUTES } from '@geo/config';
import { AdminShell } from './layouts/AdminShell';
import { StepUpPage } from './pages/StepUpPage';
import { OverviewPage } from './pages/OverviewPage';
import { AuditPage } from './pages/AuditPage';
import { DevicesPage } from './pages/DevicesPage';
import { SessionsPage } from './pages/SessionsPage';
import { SystemPage } from './pages/SystemPage';

export function App() {
  return (
    <Routes>
      <Route path="/" element={<Navigate to={ADMIN_ROUTES.home} replace />} />
      <Route element={<AdminShell />}>
        <Route path={ADMIN_ROUTES.stepUp} element={<StepUpPage />} />
        <Route path={ADMIN_ROUTES.home} element={<OverviewPage />} />
        <Route path={ADMIN_ROUTES.audit} element={<AuditPage />} />
        <Route path={ADMIN_ROUTES.devices} element={<DevicesPage />} />
        <Route path={ADMIN_ROUTES.sessions} element={<SessionsPage />} />
        <Route path={ADMIN_ROUTES.system} element={<SystemPage />} />
      </Route>
      <Route path="*" element={<Navigate to={ADMIN_ROUTES.home} replace />} />
    </Routes>
  );
}
