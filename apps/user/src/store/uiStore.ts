import { create } from 'zustand';

type UiState = {
  mapSheetOpen: boolean;
  setMapSheetOpen: (open: boolean) => void;
  stepUpVerified: boolean;
  setStepUpVerified: (ok: boolean) => void;
};

export const useUiStore = create<UiState>((set) => ({
  mapSheetOpen: false,
  setMapSheetOpen: (open) => set({ mapSheetOpen: open }),
  stepUpVerified: false,
  setStepUpVerified: (ok) => set({ stepUpVerified: ok }),
}));
