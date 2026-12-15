import { Route, Routes } from 'react-router-dom';
import { PUBLIC_ROUTES } from '@geo/config';
import { HomePage } from './pages/HomePage';
import { SetupPage } from './pages/SetupPage';
import { LoginPage } from './pages/LoginPage';
import { RecoveryPage } from './pages/RecoveryPage';
import { AuthCallbackPage } from './pages/AuthCallbackPage';
import { OfflinePage } from './pages/OfflinePage';

export function App() {
  return (
    <Routes>
      <Route path={PUBLIC_ROUTES.home} element={<HomePage />} />
      <Route path={PUBLIC_ROUTES.setup} element={<SetupPage />} />
      <Route path={PUBLIC_ROUTES.login} element={<LoginPage />} />
      <Route path={PUBLIC_ROUTES.recovery} element={<RecoveryPage />} />
      <Route path={PUBLIC_ROUTES.authCallback} element={<AuthCallbackPage />} />
      <Route path={PUBLIC_ROUTES.offline} element={<OfflinePage />} />
      <Route path="*" element={<HomePage />} />
    </Routes>
  );
}
