import { Mesh, Object3D } from "three";
import { morphTargetActions } from "@/stores/morphTargetStore";
import { requestRender } from "../render_scheduler";

interface MorphedObject {
  influences: number[];
  released: number[];
}

interface MorphTarget {
  slots: Array<{ object: MorphedObject; index: number }>;
  min: number;
  max: number;
}

export class MorphWeights {
  private objects: MorphedObject[] = [];

  private readonly targets = new Map<string, MorphTarget>();

  private readonly held = new Map<string, number>();

  show(scene: Object3D): void {
    this.clear();
    scene.traverse((o) => {
      const { morphTargetInfluences: influences, morphTargetDictionary: dictionary } = o as Mesh;
      if (!influences || !dictionary) {
        return;
      }
      const object = { influences, released: [...influences] };
      this.objects.push(object);
      for (const [name, index] of Object.entries(dictionary)) {
        const target = this.targets.get(name) ?? { slots: [], min: 0, max: 1 };
        target.slots.push({ object, index });
        target.min = Math.min(target.min, influences[index]);
        target.max = Math.max(target.max, influences[index]);
        this.targets.set(name, target);
      }
    });
    this.apply();
  }

  clear(): void {
    this.objects = [];
    this.targets.clear();
    morphTargetActions.set([]);
  }

  hold(name: string, weight: number): void {
    this.held.set(name, weight);
    this.apply();
    requestRender();
  }

  release(name: string): void {
    this.held.delete(name);
    this.apply();
    requestRender();
  }

  releaseAll(): void {
    this.held.clear();
    this.apply();
    requestRender();
  }

  // AnimationMixer skips writing values it believes are unchanged, so it must never see a held weight.
  animate(step: () => void): void {
    this.restore();
    step();
    for (const { influences, released } of this.objects) {
      influences.forEach((weight, i) => (released[i] = weight));
    }
    this.apply();
  }

  // Written in place: the highlight overlay shares the influences array.
  private restore(): void {
    for (const { influences, released } of this.objects) {
      released.forEach((weight, i) => (influences[i] = weight));
    }
  }

  private apply(): void {
    if (this.targets.size === 0) {
      return;
    }
    this.restore();
    for (const [name, weight] of this.held) {
      for (const { object, index } of this.targets.get(name)?.slots ?? []) {
        object.influences[index] = weight;
      }
    }
    morphTargetActions.set(
      [...this.targets].map(([name, { slots, min, max }]) => ({
        name,
        weight: slots[0].object.influences[slots[0].index],
        min,
        max,
        held: this.held.has(name),
      })),
    );
  }
}
