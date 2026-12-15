import { Navigate, Route, Routes } from 'react-router-dom';
import { ADMIN_ROUTES } from '@geo/config';
import { AdminShell } from './layouts/AdminShell';
import { StepUpPage } from './pages/StepUpPage';
import { OverviewPage } from './pages/OverviewPage';
import { HealthPage } from './pages/HealthPage';
import { CarriersPage } from './pages/CarriersPage';
import { SubscriptionsPage } from './pages/SubscriptionsPage';
import { EventsPage } from './pages/EventsPage';
import { MetricsPage } from './pages/MetricsPage';
import { AuditPage } from './pages/AuditPage';
import { BackupsPage } from './pages/BackupsPage';
import { ConfigPage } from './pages/ConfigPage';

export function App() {
  return (
    <Routes>
      <Route path="/" element={<Navigate to={ADMIN_ROUTES.home} replace />} />
      <Route element={<AdminShell />}>
        <Route path={ADMIN_ROUTES.stepUp} element={<StepUpPage />} />
        <Route path={ADMIN_ROUTES.home} element={<OverviewPage />} />
        <Route path={ADMIN_ROUTES.health} element={<HealthPage />} />
        <Route path={ADMIN_ROUTES.carriers} element={<CarriersPage />} />
        <Route path={ADMIN_ROUTES.subscriptions} element={<SubscriptionsPage />} />
        <Route path={ADMIN_ROUTES.events} element={<EventsPage />} />
        <Route path={ADMIN_ROUTES.metrics} element={<MetricsPage />} />
        <Route path={ADMIN_ROUTES.audit} element={<AuditPage />} />
        <Route path={ADMIN_ROUTES.backups} element={<BackupsPage />} />
        <Route path={ADMIN_ROUTES.config} element={<ConfigPage />} />
      </Route>
      <Route path="*" element={<Navigate to={ADMIN_ROUTES.home} replace />} />
    </Routes>
  );
}
