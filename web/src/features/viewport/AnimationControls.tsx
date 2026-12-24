import { useEffect, useRef, useState } from "react";
import { ChevronUp, Pause, Play, Repeat } from "lucide-react";
import { useAnimationStore } from "@/stores/animationStore";
import { useEditorOptional } from "@/features/editor/EditorContext";
import type { ProducerViewManager } from "@/lib/ProducerView/producer_view_manager";
import styles from "./AnimationControls.module.css";

const SPEEDS = [0.1, 0.25, 0.5, 1, 1.5, 2, 4];

function ClipPicker({ manager }: { manager: ProducerViewManager }) {
  const clips = useAnimationStore((s) => s.clips);
  const active = useAnimationStore((s) => s.active);
  const [open, setOpen] = useState(false);
  const picker = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (e: PointerEvent) => {
      if (!picker.current?.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    document.addEventListener("pointerdown", onPointerDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  const names = active.map((i) => clips[i]?.name);
  return (
    <div ref={picker} className={styles.picker}>
      <button
        className={styles.pickerButton}
        onClick={() => setOpen(!open)}
        aria-label="Animations"
        aria-expanded={open}
        title={names.join(" + ")}
      >
        <span className={styles.clipName}>{names[0]}</span>
        {names.length > 1 && <span>+{names.length - 1}</span>}
        <ChevronUp size={12} />
      </button>
      {open && (
        <div className={styles.clips}>
          {clips.map((clip, i) => {
            const on = active.includes(i);
            return (
              <div key={i} className={styles.clip}>
                <input
                  type="checkbox"
                  checked={on}
                  disabled={on && active.length === 1}
                  onChange={() => manager.ToggleAnimationClip(i)}
                  aria-label={`Play ${clip.name} with the others`}
                  title="Play with the others"
                />
                <button
                  className={styles.clipButton}
                  onClick={() => {
                    manager.PlayAnimationClip(i);
                    setOpen(false);
                  }}
                  title="Play only this"
                >
                  {clip.name}
                </button>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}

export function AnimationControls() {
  const clips = useAnimationStore((s) => s.clips);
  const duration = useAnimationStore((s) => s.duration);
  const playing = useAnimationStore((s) => s.playing);
  const loop = useAnimationStore((s) => s.loop);
  const speed = useAnimationStore((s) => s.speed);
  const time = useAnimationStore((s) => s.time);
  const editor = useEditorOptional();
  const resumeAfterScrub = useRef(false);

  if (!editor || clips.length === 0) {
    return null;
  }
  const manager = editor.producerViewManager;

  const startScrub = () => {
    resumeAfterScrub.current = playing;
    manager.SetAnimationPlaying(false);
  };

  const endScrub = () => {
    if (resumeAfterScrub.current) {
      manager.SetAnimationPlaying(true);
    }
    resumeAfterScrub.current = false;
  };

  return (
    <div className={styles.controls}>
      <button
        className={`${styles.iconButton} ${styles.primary}`}
        onClick={() => manager.SetAnimationPlaying(!playing)}
        aria-label={playing ? "Pause" : "Play"}
        title={playing ? "Pause" : "Play"}
      >
        {playing ? <Pause size={14} /> : <Play size={14} />}
      </button>
      <button
        className={`${styles.iconButton} ${loop ? styles.active : ""}`}
        onClick={() => manager.SetAnimationLoop(!loop)}
        aria-label="Loop"
        aria-pressed={loop}
        title={loop ? "Looping" : "Play once"}
      >
        <Repeat size={14} />
      </button>
      <input
        className={styles.slider}
        type="range"
        min={0}
        max={duration}
        step="any"
        value={time}
        onPointerDown={startScrub}
        onPointerUp={endScrub}
        onChange={(e) => manager.SeekAnimation(Number(e.target.value))}
        aria-label="Animation time"
      />
      <span className={styles.time}>
        {time.toFixed(2)}
        <span className={styles.unit}>/ {duration.toFixed(2)}s</span>
      </span>
      <select
        className={`${styles.select} ${styles.speed}`}
        value={speed}
        onChange={(e) => manager.SetAnimationSpeed(Number(e.target.value))}
        aria-label="Playback speed"
        title="Playback speed"
      >
        {SPEEDS.map((s) => (
          <option key={s} value={s}>
            {s}×
          </option>
        ))}
      </select>
      {clips.length > 1 && <ClipPicker manager={manager} />}
    </div>
  );
}
