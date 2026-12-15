import { Navigate, Route, Routes } from 'react-router-dom';
import { APP_ROUTES } from '@geo/config';
import { AppShell } from './layouts/AppShell';
import { HomePage } from './pages/HomePage';
import { MapPage } from './pages/MapPage';
import { DevicesPage } from './pages/DevicesPage';
import { DeviceDetailPage } from './pages/DeviceDetailPage';
import { EnrollPage } from './pages/EnrollPage';
import { PlacesPage } from './pages/PlacesPage';
import { PlaceEditorPage } from './pages/PlaceEditorPage';
import { PlaceDetailPage } from './pages/PlaceDetailPage';
import { AlertsPage } from './pages/AlertsPage';
import { TrustPage } from './pages/TrustPage';
import { TripsPage } from './pages/TripsPage';
import { TripDetailPage } from './pages/TripDetailPage';
import { NotificationsPage } from './pages/NotificationsPage';
import { MorePage } from './pages/MorePage';
import { SettingsPage } from './pages/SettingsPage';
import { PrivacyPage } from './pages/PrivacyPage';
import { SecurityPage } from './pages/SecurityPage';
import { OfflinePage } from './pages/OfflinePage';

export function App() {
  return (
    <Routes>
      <Route path="/" element={<Navigate to={APP_ROUTES.home} replace />} />
      <Route element={<AppShell />}>
        <Route path={APP_ROUTES.home} element={<HomePage />} />
        <Route path={APP_ROUTES.map} element={<MapPage />} />
        <Route path={APP_ROUTES.devices} element={<DevicesPage />} />
        <Route path="/app/devices/:id" element={<DeviceDetailPage />} />
        <Route path={APP_ROUTES.enroll} element={<EnrollPage />} />
        <Route path={APP_ROUTES.places} element={<PlacesPage />} />
        <Route path={APP_ROUTES.placesNew} element={<PlaceEditorPage />} />
        <Route path="/app/places/:id" element={<PlaceDetailPage />} />
        <Route path={APP_ROUTES.alerts} element={<AlertsPage />} />
        <Route path={APP_ROUTES.trust} element={<TrustPage />} />
        <Route path={APP_ROUTES.trips} element={<TripsPage />} />
        <Route path="/app/trips/:id" element={<TripDetailPage />} />
        <Route path={APP_ROUTES.notifications} element={<NotificationsPage />} />
        <Route path={APP_ROUTES.more} element={<MorePage />} />
        <Route path={APP_ROUTES.settings} element={<SettingsPage />} />
        <Route path={APP_ROUTES.privacy} element={<PrivacyPage />} />
        <Route path={APP_ROUTES.security} element={<SecurityPage />} />
        <Route path={APP_ROUTES.offline} element={<OfflinePage />} />
      </Route>
      <Route path="*" element={<Navigate to={APP_ROUTES.home} replace />} />
    </Routes>
  );
}
