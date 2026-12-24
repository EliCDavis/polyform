import { create } from "zustand";

export interface MorphTargetInfo {
  name: string;
  weight: number;
  min: number;
  max: number;
  held: boolean;
}

interface MorphTargetState {
  targets: MorphTargetInfo[];
}

export const useMorphTargetStore = create<MorphTargetState>(() => ({
  targets: [],
}));

export const morphTargetActions = {
  set(targets: MorphTargetInfo[]): void {
    useMorphTargetStore.setState({ targets });
  },
};
