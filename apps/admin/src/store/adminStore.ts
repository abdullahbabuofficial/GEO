import { create } from 'zustand';

type AdminState = {
  stepUpOk: boolean;
  setStepUpOk: (ok: boolean) => void;
  clearStepUp: () => void;
};

export const useAdminStore = create<AdminState>((set) => ({
  stepUpOk: false,
  setStepUpOk: (ok) => set({ stepUpOk: ok }),
  clearStepUp: () => set({ stepUpOk: false }),
}));
