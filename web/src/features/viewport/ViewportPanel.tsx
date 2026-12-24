import { useAnimationStore } from "@/stores/animationStore";
import { ModelStats } from "./ModelStats";
import { MorphTargetControls } from "./MorphTargetControls";
import { AnimationControls } from "./AnimationControls";
import styles from "./ViewportPanel.module.css";

export function ViewportPanel() {
  const animated = useAnimationStore((s) => s.clips.length > 0);
  return (
    <div id="three-viewer-container">
      <canvas id="three-canvas" />
      <div id="running-message" role="status">
        <span className="running-spinner" aria-hidden="true" />
        <span>Processing</span>
        <span className="running-elapsed" />
      </div>
      <div className={`${styles.overlays} ${animated ? styles.aboveAnimation : ""}`}>
        <ModelStats />
        <MorphTargetControls />
      </div>
      <AnimationControls />
    </div>
  );
}
