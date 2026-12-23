import {
  Bone,
  Group,
  Mesh,
  MeshBasicMaterial,
  Object3D,
  PerspectiveCamera,
  Plane,
  Quaternion,
  Raycaster,
  SkeletonHelper,
  SkinnedMesh,
  SphereGeometry,
  Vector2,
  Vector3,
} from "three";
import { OrbitControls } from "three/examples/jsm/controls/OrbitControls.js";
import { requestRender } from "../render_scheduler";

const MARKER_COLOR = 0x2fd6d6;
const ROOT_MARKER_COLOR = 0x8a9aa0;
const ACTIVE_MARKER_COLOR = 0xffc95c;
const MARKER_SCREEN_SIZE = 0.012;

interface Marker {
  bone: Bone;
  mesh: Mesh;
  material: MeshBasicMaterial;
}

export interface SkeletonOverlayConfig {
  camera: PerspectiveCamera;
  domElement: HTMLElement;
  orbitControls: OrbitControls;
  onPoseStart: () => void;
}

function draggable(bone: Bone): boolean {
  return bone.parent instanceof Bone;
}

export class SkeletonOverlay extends Group {
  private readonly config: SkeletonOverlayConfig;

  private readonly geometry = new SphereGeometry(1, 16, 12);

  private readonly raycaster = new Raycaster();

  private readonly helpers: Array<SkeletonHelper> = [];

  private readonly markers: Array<Marker> = [];

  private readonly roots: Array<Bone> = [];

  private readonly posed = new Map<Bone, Quaternion>();

  private hovered: Marker | null = null;

  private dragging: Marker | null = null;

  private readonly dragPlane = new Plane();

  private orbitWasEnabled = true;

  constructor(config: SkeletonOverlayConfig) {
    super();
    this.config = config;
    // Capture phase, so a grab on a joint reaches this before the orbit controls.
    config.domElement.addEventListener("pointerdown", this.onPointerDown, true);
    config.domElement.addEventListener("pointermove", this.onHover);
  }

  dispose(): void {
    this.clear();
    this.geometry.dispose();
    this.config.domElement.removeEventListener("pointerdown", this.onPointerDown, true);
    this.config.domElement.removeEventListener("pointermove", this.onHover);
  }

  show(scene: Object3D | null): void {
    this.clear();
    const bones = new Set<Bone>();
    scene?.traverse((object) => {
      if (object instanceof SkinnedMesh) {
        object.skeleton.bones.forEach((bone) => bones.add(bone));
      }
    });
    for (const bone of bones) {
      if (!draggable(bone)) {
        this.roots.push(bone);
        const helper = new SkeletonHelper(bone);
        this.helpers.push(helper);
        this.add(helper);
      }
      const material = new MeshBasicMaterial({
        color: draggable(bone) ? MARKER_COLOR : ROOT_MARKER_COLOR,
        toneMapped: false,
        depthTest: false,
        transparent: true,
      });
      const mesh = new Mesh(this.geometry, material);
      mesh.renderOrder = 2;
      mesh.frustumCulled = false;
      this.add(mesh);
      this.markers.push({ bone, mesh, material });
    }
    requestRender();
  }

  clear(): this {
    this.endDrag();
    for (const [bone, rest] of this.posed) {
      bone.quaternion.copy(rest);
    }
    this.posed.clear();
    for (const helper of this.helpers) {
      helper.dispose();
      this.remove(helper);
    }
    for (const marker of this.markers) {
      marker.material.dispose();
      this.remove(marker.mesh);
    }
    this.helpers.length = 0;
    this.markers.length = 0;
    this.roots.length = 0;
    this.setHovered(null);
    requestRender();
    return this;
  }

  updateMatrixWorld(force?: boolean): void {
    for (const root of this.roots) {
      root.updateWorldMatrix(true, true);
    }
    const camera = this.config.camera;
    const scale = Math.tan((camera.fov * Math.PI) / 360) * 2 * MARKER_SCREEN_SIZE;
    for (const marker of this.markers) {
      marker.mesh.position.setFromMatrixPosition(marker.bone.matrixWorld);
      marker.mesh.scale.setScalar(marker.mesh.position.distanceTo(camera.position) * scale);
    }
    super.updateMatrixWorld(force);
  }

  private pointer(event: PointerEvent): Vector2 {
    const rect = this.config.domElement.getBoundingClientRect();
    return new Vector2(
      ((event.clientX - rect.left) / rect.width) * 2 - 1,
      -((event.clientY - rect.top) / rect.height) * 2 + 1,
    );
  }

  private pick(event: PointerEvent): Marker | null {
    if (this.markers.length === 0) {
      return null;
    }
    this.raycaster.setFromCamera(this.pointer(event), this.config.camera);
    const hits = this.raycaster.intersectObjects(this.markers.map((m) => m.mesh), false);
    const hit = hits.find((h) => draggable(this.markers.find((m) => m.mesh === h.object).bone)) ?? hits[0];
    return hit ? this.markers.find((m) => m.mesh === hit.object) : null;
  }

  private setHovered(marker: Marker | null): void {
    if (this.hovered === marker) {
      return;
    }
    if (this.hovered) {
      this.hovered.material.color.setHex(draggable(this.hovered.bone) ? MARKER_COLOR : ROOT_MARKER_COLOR);
    }
    this.hovered = marker;
    const element = this.config.domElement;
    if (marker) {
      if (draggable(marker.bone)) {
        marker.material.color.setHex(ACTIVE_MARKER_COLOR);
      }
      element.style.cursor = draggable(marker.bone) ? "grab" : "";
      element.title = marker.bone.userData.name ?? marker.bone.name;
    } else {
      element.style.cursor = "";
      element.title = "";
    }
    requestRender();
  }

  private readonly onHover = (event: PointerEvent): void => {
    if (!this.dragging) {
      this.setHovered(this.pick(event));
    }
  };

  private readonly onPointerDown = (event: PointerEvent): void => {
    if (event.button !== 0) {
      return;
    }
    const marker = this.pick(event);
    if (!marker || !draggable(marker.bone)) {
      return;
    }
    event.stopPropagation();
    event.preventDefault();

    this.setHovered(marker);
    this.dragging = marker;
    this.config.onPoseStart();
    this.orbitWasEnabled = this.config.orbitControls.enabled;
    this.config.orbitControls.enabled = false;
    this.config.domElement.style.cursor = "grabbing";

    const facing = this.config.camera.getWorldDirection(new Vector3());
    this.dragPlane.setFromNormalAndCoplanarPoint(facing, marker.mesh.position);

    window.addEventListener("pointermove", this.onDrag);
    window.addEventListener("pointerup", this.endDrag);
    window.addEventListener("pointercancel", this.endDrag);
  };

  private readonly onDrag = (event: PointerEvent): void => {
    const marker = this.dragging;
    if (!marker) {
      return;
    }
    this.raycaster.setFromCamera(this.pointer(event), this.config.camera);
    const target = this.raycaster.ray.intersectPlane(this.dragPlane, new Vector3());
    if (!target) {
      return;
    }

    const parent = marker.bone.parent as Bone;
    parent.updateWorldMatrix(true, true);
    const pivot = new Vector3().setFromMatrixPosition(parent.matrixWorld);
    const from = new Vector3().setFromMatrixPosition(marker.bone.matrixWorld).sub(pivot);
    const to = target.sub(pivot);
    if (from.lengthSq() < 1e-12 || to.lengthSq() < 1e-12) {
      return;
    }

    if (!this.posed.has(parent)) {
      this.posed.set(parent, parent.quaternion.clone());
    }
    const turn = new Quaternion().setFromUnitVectors(from.normalize(), to.normalize());
    const world = turn.multiply(parent.getWorldQuaternion(new Quaternion()));
    const above = parent.parent ? parent.parent.getWorldQuaternion(new Quaternion()) : new Quaternion();
    parent.quaternion.copy(above.invert().multiply(world));
    requestRender();
  };

  private readonly endDrag = (): void => {
    if (!this.dragging) {
      return;
    }
    this.dragging = null;
    this.config.orbitControls.enabled = this.orbitWasEnabled;
    this.config.domElement.style.cursor = "";
    window.removeEventListener("pointermove", this.onDrag);
    window.removeEventListener("pointerup", this.endDrag);
    window.removeEventListener("pointercancel", this.endDrag);
    requestRender();
  };
}
