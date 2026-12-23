import { useState } from "react";
import { ChevronDown, RotateCcw } from "lucide-react";
import { useMorphTargetStore } from "@/stores/morphTargetStore";
import { useEditorOptional } from "@/features/editor/EditorContext";
import styles from "./MorphTargetControls.module.css";
import panel from "./ModelStats.module.css";

export function MorphTargetControls() {
  const targets = useMorphTargetStore((s) => s.targets);
  const editor = useEditorOptional();
  const [open, setOpen] = useState(false);

  if (!editor || targets.length === 0) {
    return null;
  }
  const weights = editor.producerViewManager.morphWeights;

  return (
    <div className={panel.root}>
      <button className={panel.stats} onClick={() => setOpen(!open)} aria-expanded={open} title="Morph targets">
        <span>
          <span className={panel.value}>{targets.length.toLocaleString()}</span>
          <span className={panel.unit}>{targets.length === 1 ? "morph target" : "morph targets"}</span>
        </span>
        <ChevronDown size={12} className={`${panel.arrow} ${open ? panel.arrowOpen : ""}`} />
      </button>
      {open && (
        <div className={panel.panel}>
          {targets.map(({ name, weight, min, max, held }) => (
            <div key={name} className={`${panel.row} ${styles.row}`}>
              <span className={`${styles.name} ${held ? styles.held : ""}`} title={name}>
                {name}
              </span>
              <input
                className={styles.slider}
                type="range"
                min={min}
                max={max}
                step={0.01}
                value={weight}
                onChange={(e) => weights.hold(name, Number(e.target.value))}
                aria-label={name}
              />
              <span className={styles.weight}>{weight.toFixed(2)}</span>
              <button
                className={panel.iconButton}
                style={{ visibility: held ? "visible" : "hidden" }}
                onClick={() => weights.release(name)}
                aria-label={`Reset ${name}`}
                title="Reset"
              >
                <RotateCcw size={12} />
              </button>
            </div>
          ))}
          <button
            className={styles.resetAll}
            disabled={!targets.some((t) => t.held)}
            onClick={() => weights.releaseAll()}
          >
            Reset all
          </button>
        </div>
      )}
    </div>
  );
}
