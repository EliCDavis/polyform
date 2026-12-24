import { create } from "zustand";

export interface AnimationClipInfo {
  name: string;
  duration: number;
}

interface AnimationPlayback {
  clips: AnimationClipInfo[];
  active: number[];
  duration: number;
  playing: boolean;
  loop: boolean;
  speed: number;
  time: number;
}

export const useAnimationStore = create<AnimationPlayback>(() => ({
  clips: [],
  active: [],
  duration: 0,
  playing: true,
  loop: true,
  speed: 1,
  time: 0,
}));

export const animationActions = {
  set(playback: Partial<AnimationPlayback>): void {
    useAnimationStore.setState(playback);
  },
};
