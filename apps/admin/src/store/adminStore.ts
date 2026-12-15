import { create } from 'zustand';

type AdminState = {
  /** Cached mirror of server `GET /api/v1/auth/me` `step_up_active`; never authoritative on reload. */
  stepUpOk: boolean;
  stepUpExpiresAt: string | null;
  setStepUpOk: (ok: boolean, expiresAt?: string | null) => void;
  clearStepUp: () => void;
};

export const useAdminStore = create<AdminState>((set) => ({
  stepUpOk: false,
  stepUpExpiresAt: null,
  setStepUpOk: (ok, expiresAt = null) =>
    set({ stepUpOk: ok, stepUpExpiresAt: ok ? expiresAt : null }),
  clearStepUp: () => set({ stepUpOk: false, stepUpExpiresAt: null }),
}));
