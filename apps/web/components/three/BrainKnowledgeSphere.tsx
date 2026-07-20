"use client";

// Reserved: the anatomical-brain hero 3D (gyri-ribbon cortex + cerebellum,
// bloom pass, held 3/4 profile). Not currently wired into Hero.tsx — kept
// here in case we want to bring it back or reuse pieces of it.
import { Environment, Lightformer } from "@react-three/drei";
import { Bloom, EffectComposer } from "@react-three/postprocessing";
import { useFrame, useThree } from "@react-three/fiber";
import { useEffect, useMemo, useRef, useState } from "react";
import * as THREE from "three";
import { SceneCanvas } from "./SceneCanvas";

const BLUE = new THREE.Color("#6366F1"); // electric blue
const CYAN = new THREE.Color("#3D9BFF"); // intelligence cyan
const VIOLET = new THREE.Color("#8A5CF6"); // arvix violet
const MAGENTA = new THREE.Color("#FF6BDB"); // occipital pink-purple

const BRAIN_SCALE = 1.52;
// Held ¾ profile — frontal lobe toward screen-left, slightly toward camera
const BASE_YAW = Math.PI - 0.65;
const ASSEMBLE_START = 0.5;
const ASSEMBLE_DURATION = 1.9;
const LINK_START = 2.3;

function easeInOutCubic(x: number) {
  return x < 0.5 ? 4 * x * x * x : 1 - Math.pow(-2 * x + 2, 3) / 2;
}

function clamp01(x: number) {
  return Math.min(1, Math.max(0, x));
}

/** Deform a unit-sphere direction onto an anatomical cerebrum surface:
 * elongated front↔back, flattened base, tapered frontal lobe, an empty
 * interhemispheric fissure along the top midline, and banded cortical
 * wrinkles — so the assembled lattice reads unmistakably as a brain. */
function brainSurfacePoint(dir: THREE.Vector3): THREE.Vector3 {
  // Ellipsoid: x = front↔back (long axis), y = height, z = width
  const p = new THREE.Vector3(dir.x * 1.34, dir.y * 0.98, dir.z * 1.02);

  // Flatten the underside where the brain sits above the brainstem
  if (p.y < -0.4) p.y = -0.4 + (p.y + 0.4) * 0.45;

  // Frontal lobe tapers slightly narrower and lower toward the front
  const front = clamp01((p.x - 0.55) / 0.8);
  p.y *= 1 - 0.16 * front;
  p.z *= 1 - 0.1 * front;

  // Pull the occipital underside in so the cerebellum can tuck beneath it
  const back = clamp01((-p.x - 0.7) / 0.65);
  const low = clamp01((-p.y + 0.05) / 0.6);
  p.multiplyScalar(1 - 0.22 * back * low);

  // Interhemispheric fissure: a slim empty gap along the top midline
  const topness = clamp01((p.y + 0.05) / 0.85);
  const gap = 0.075 * topness;
  if (Math.abs(p.z) < gap) p.z = (p.z === 0 ? 1 : Math.sign(p.z)) * gap;

  // Cortical folds: layered sine bands mimic gyri without real noise
  const wrinkle =
    Math.sin(p.x * 5.3 + p.y * 3.1) * Math.sin(p.y * 4.7 - p.z * 6.1) * 0.5 +
    Math.sin(p.z * 7.1 + p.x * 2.7) * 0.5;
  p.multiplyScalar(1 + 0.04 * wrinkle);

  return p.multiplyScalar(BRAIN_SCALE);
}

/** The cerebellum: a smaller wrinkled lobe tucked under the back. */
function cerebellumPoint(dir: THREE.Vector3): THREE.Vector3 {
  const wrinkle = Math.sin(dir.x * 9.1 + dir.y * 6.7) * Math.sin(dir.z * 8.3);
  const r = 1 + 0.06 * wrinkle;
  return new THREE.Vector3(
    -0.86 + dir.x * 0.46 * r,
    -0.56 + dir.y * 0.34 * r,
    dir.z * 0.58 * r
  ).multiplyScalar(BRAIN_SCALE);
}

/** The reference's exact wash: electric blue at the frontal lobe, deepening
 * through violet to magenta-purple at the occipital, with the underside
 * fading toward dark. */
function brainTint(p: THREE.Vector3): THREE.Color {
  const f = clamp01((1.1 - p.x / BRAIN_SCALE) / 2.4);
  const c =
    f < 0.55
      ? BLUE.clone().lerp(CYAN, 0.45).lerp(VIOLET, f / 0.55)
      : VIOLET.clone().lerp(MAGENTA, ((f - 0.55) / 0.45) * 0.65);
  return c.multiplyScalar(0.45 + 0.55 * clamp01((p.y / BRAIN_SCALE + 1.05) / 1.3));
}

/** Soft glow with a 4-point star cross — the node sparkle sprite. */
function makeStarTexture() {
  const size = 64;
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = size;
  const ctx = canvas.getContext("2d")!;
  const glow = ctx.createRadialGradient(32, 32, 0, 32, 32, 32);
  glow.addColorStop(0, "rgba(255,255,255,1)");
  glow.addColorStop(0.2, "rgba(190,225,255,0.55)");
  glow.addColorStop(1, "rgba(0,0,0,0)");
  ctx.fillStyle = glow;
  ctx.fillRect(0, 0, size, size);
  ctx.globalCompositeOperation = "lighter";
  const ray = ctx.createLinearGradient(0, 30, 0, 34);
  ray.addColorStop(0, "rgba(255,255,255,0)");
  ray.addColorStop(0.5, "rgba(255,255,255,0.95)");
  ray.addColorStop(1, "rgba(255,255,255,0)");
  ctx.fillStyle = ray;
  ctx.fillRect(2, 30, 60, 4);
  ctx.save();
  ctx.translate(32, 32);
  ctx.rotate(Math.PI / 2);
  ctx.translate(-32, -32);
  ctx.fillRect(2, 30, 60, 4);
  ctx.restore();
  return new THREE.CanvasTexture(canvas);
}

type GraphData = {
  targets: THREE.Vector3[];
  scatters: THREE.Vector3[];
  delays: number[];
  sizes: number[];
  glass: number[];
  metal: number[];
  sparklePhases: number[];
  sparkleSpeeds: number[];
  tints: THREE.Color[];
  edges: [number, number][];
  edgeDelays: number[];
  edgePhases: number[];
  edgeTints: THREE.Color[];
};

function buildGraph(quality: "high" | "low"): GraphData {
  const targets: THREE.Vector3[] = [];
  const edges: [number, number][] = [];
  const seen = new Set<string>();
  const addEdge = (a: number, b: number) => {
    if (a === b) return;
    const key = a < b ? `${a}-${b}` : `${b}-${a}`;
    if (seen.has(key)) return;
    seen.add(key);
    edges.push([a, b]);
  };
  // Ribbon ends that must not be left dangling — stitched to their nearest
  // neighbour at the end so the underside reads connected, not frayed.
  const looseEnds: number[] = [];

  // ——— Cerebrum: gyri ribbons flowing front → crown → back ———
  // The reference's lines aren't a random net: they're curved parallel
  // bands tracing the convolutions, with nodes strung along them like
  // beads. Each band arcs around the left↔right axis and snakes as it
  // travels, so the lattice reads as folded cortex.
  const bandsPerHemi = quality === "high" ? 8 : 6;
  const steps = quality === "high" ? 24 : 16;
  for (const s of [-1, 1]) {
    const hemiPaths: number[][] = [];
    for (let b = 0; b < bandsPerHemi; b++) {
      const path: number[] = [];
      const zBase = s * (0.14 + (0.78 * b) / (bandsPerHemi - 1));
      const phi0 = -0.8 + (b % 3) * 0.06;
      const phi1 = Math.PI + 0.68 - (b % 2) * 0.08;
      for (let i = 0; i <= steps; i++) {
        const phi = phi0 + ((phi1 - phi0) * i) / steps;
        // gyri wiggle: each ribbon snakes as it flows over the crown
        const wob =
          0.055 * Math.sin(phi * 3.1 + b * 1.9 + s) +
          0.03 * Math.sin(phi * 6.7 + b * 3.3);
        const z = THREE.MathUtils.clamp(zBase + wob, -0.96, 0.96);
        const rho = Math.sqrt(1 - z * z);
        const idx = targets.length;
        targets.push(
          brainSurfacePoint(
            new THREE.Vector3(Math.cos(phi) * rho, Math.sin(phi) * rho, z)
          )
        );
        path.push(idx);
        if (i > 0) addEdge(idx - 1, idx);
      }
      hemiPaths.push(path);
      looseEnds.push(path[0], path[path.length - 1]);
    }
    // Occasional rungs between neighbouring ribbons knit the surface mesh
    for (let b = 0; b + 1 < hemiPaths.length; b++) {
      for (let i = 2; i < steps - 1; i += 4) {
        addEdge(hemiPaths[b][i], hemiPaths[b + 1][i + (b % 2 ? 1 : -1)]);
      }
    }
    // Seam the ribbon ends along the front and back edges so the arcs close
    // into a shell instead of stopping mid-air at the base
    for (let b = 0; b + 1 < hemiPaths.length; b++) {
      const a = hemiPaths[b];
      const c = hemiPaths[b + 1];
      addEdge(a[0], c[0]);
      addEdge(a[a.length - 1], c[c.length - 1]);
    }
  }

  const cerebrumCount = targets.length;

  // ——— Cerebellum: tight horizontal folia striations under the back ———
  const folia = quality === "high" ? 5 : 4;
  const foliaSteps = quality === "high" ? 18 : 12;
  const foliaPaths: number[][] = [];
  for (let m = 0; m < folia; m++) {
    const path: number[] = [];
    const yBase = -0.7 + (1.4 * m) / (folia - 1);
    for (let i = 0; i <= foliaSteps; i++) {
      const phi = (Math.PI * 2 * i) / foliaSteps;
      const wob = 0.08 * Math.sin(phi * 3 + m * 2.1);
      const y = THREE.MathUtils.clamp(yBase + wob, -0.95, 0.95);
      const rho = Math.sqrt(1 - y * y);
      const idx = targets.length;
      targets.push(
        cerebellumPoint(new THREE.Vector3(Math.cos(phi) * rho, y, Math.sin(phi) * rho))
      );
      path.push(idx);
      if (i > 0) addEdge(idx - 1, idx);
    }
    // Close each folia ring on itself
    addEdge(path[path.length - 1], path[0]);
    foliaPaths.push(path);
  }
  for (let m = 0; m + 1 < foliaPaths.length; m++) {
    for (let i = 1; i < foliaSteps; i += 5) {
      addEdge(foliaPaths[m][i], foliaPaths[m + 1][i]);
    }
  }
  // Bridge the cerebellum into the occipital underside — it hangs off the
  // cerebrum, not beside it
  const topFolia = foliaPaths[foliaPaths.length - 1];
  for (let i = 0; i < topFolia.length; i += 4) {
    const p = targets[topFolia[i]];
    let best = -1;
    let bestD = Infinity;
    for (let j = 0; j < cerebrumCount; j++) {
      const d = p.distanceToSquared(targets[j]);
      if (d < bestD) {
        bestD = d;
        best = j;
      }
    }
    if (best >= 0) addEdge(topFolia[i], best);
  }

  // Stitch pass: every ribbon end links to its nearest node so nothing at
  // the base of the brain is left visually disconnected
  for (const e of looseEnds) {
    const p = targets[e];
    let best = -1;
    let bestD = Infinity;
    for (let j = 0; j < targets.length; j++) {
      if (j === e) continue;
      const key = e < j ? `${e}-${j}` : `${j}-${e}`;
      if (seen.has(key)) continue;
      const d = p.distanceToSquared(targets[j]);
      if (d < bestD) {
        bestD = d;
        best = j;
      }
    }
    if (best >= 0) addEdge(e, best);
  }

  const count = targets.length;
  const scatters: THREE.Vector3[] = [];
  const delays: number[] = [];
  const sizes: number[] = [];
  const glass: number[] = [];
  const metal: number[] = [];
  const sparklePhases: number[] = [];
  const sparkleSpeeds: number[] = [];

  for (let i = 0; i < count; i++) {
    scatters.push(
      targets[i]
        .clone()
        .multiplyScalar(1.7 + Math.random() * 1.6)
        .add(
          new THREE.Vector3(
            (Math.random() - 0.5) * 2.4,
            (Math.random() - 0.5) * 2.4,
            (Math.random() - 0.5) * 2.4
          )
        )
    );
    delays.push(Math.random() * 1.2);
    // Tiny beads along the ribbons, with a few brighter hero glints
    sizes.push((0.014 + Math.random() * 0.017) * (Math.random() < 0.08 ? 1.9 : 1));
    sparklePhases.push(Math.random() * Math.PI * 2);
    sparkleSpeeds.push(0.6 + Math.random() * 0.8);
    // Mostly dark beads with scattered luminous ones, like the reference
    (Math.random() < 0.4 ? glass : metal).push(i);
  }

  const tints = targets.map(brainTint);

  return {
    targets,
    scatters,
    delays,
    sizes,
    glass,
    metal,
    sparklePhases,
    sparkleSpeeds,
    tints,
    edges,
    edgeDelays: edges.map(() => LINK_START + Math.random() * 1.5),
    edgePhases: edges.map(() => Math.random() * Math.PI * 2),
    edgeTints: edges.map(([a, b]) => tints[a].clone().lerp(tints[b], 0.5)),
  };
}

function Graph({ quality }: { quality: "high" | "low" }) {
  const pulseCount = quality === "high" ? 48 : 22;
  const data = useMemo(() => buildGraph(quality), [quality]);
  const count = data.targets.length;

  const tilt = useRef<THREE.Group>(null);
  const spin = useRef<THREE.Group>(null);
  const glassMesh = useRef<THREE.InstancedMesh>(null);
  const metalMesh = useRef<THREE.InstancedMesh>(null);
  const lines = useRef<THREE.LineSegments>(null);
  const sparkles = useRef<THREE.Points>(null);
  const pulsePoints = useRef<THREE.Points>(null);
  const coreLight = useRef<THREE.PointLight>(null);

  const gl = useThree((s) => s.gl);
  const starTexture = useMemo(makeStarTexture, []);

  const dummy = useMemo(() => new THREE.Object3D(), []);
  const tmpColor = useMemo(() => new THREE.Color(), []);
  const raycaster = useMemo(() => new THREE.Raycaster(), []);
  const pointerNdc = useRef(new THREE.Vector2(10, 10)); // starts offscreen
  const localRay = useMemo(() => new THREE.Ray(), []);
  const invMatrix = useMemo(() => new THREE.Matrix4(), []);

  const nodePositions = useMemo(() => data.targets.map((p) => p.clone()), [data]);
  const influences = useMemo(() => new Float32Array(count), [count]);
  const linePositions = useMemo(() => new Float32Array(data.edges.length * 6), [data]);
  const lineColors = useMemo(() => new Float32Array(data.edges.length * 6), [data]);
  const sparklePositions = useMemo(() => new Float32Array(count * 3), [count]);
  const sparkleColors = useMemo(() => new Float32Array(count * 3), [count]);
  const pulseState = useMemo(
    () => ({
      edge: Array.from({ length: pulseCount }, () =>
        Math.floor(Math.random() * data.edges.length)
      ),
      progress: Array.from({ length: pulseCount }, () => Math.random()),
      speed: Array.from({ length: pulseCount }, () => 0.3 + Math.random() * 0.5),
    }),
    [pulseCount, data]
  );
  const pulsePositions = useMemo(() => new Float32Array(pulseCount * 3), [pulseCount]);
  const pulseColors = useMemo(() => new Float32Array(pulseCount * 3), [pulseCount]);

  // Track the cursor without capturing pointer events from the page
  useEffect(() => {
    const onMove = (e: PointerEvent) => {
      const rect = gl.domElement.getBoundingClientRect();
      pointerNdc.current.set(
        ((e.clientX - rect.left) / rect.width) * 2 - 1,
        -((e.clientY - rect.top) / rect.height) * 2 + 1
      );
    };
    const onLeave = () => pointerNdc.current.set(10, 10);
    window.addEventListener("pointermove", onMove);
    window.addEventListener("pointerleave", onLeave);
    return () => {
      window.removeEventListener("pointermove", onMove);
      window.removeEventListener("pointerleave", onLeave);
    };
  }, [gl]);

  useFrame((state, delta) => {
    const t = state.clock.getElapsedTime();
    const scroll = clamp01(window.scrollY / window.innerHeight);

    // Camera dolly inward while the structure assembles
    const dollyEase = easeInOutCubic(clamp01((t - 0.2) / 3));
    state.camera.position.z = 11.6 - 3.4 * dollyEase;

    // Parallax tilt toward the cursor; drift + release on scroll
    if (tilt.current) {
      const px = pointerNdc.current.x > 5 ? 0 : pointerNdc.current.x;
      const py = pointerNdc.current.y > 5 ? 0 : pointerNdc.current.y;
      tilt.current.rotation.x = THREE.MathUtils.damp(
        tilt.current.rotation.x, 0.25 - py * 0.14, 4, delta
      );
      tilt.current.rotation.z = THREE.MathUtils.damp(
        tilt.current.rotation.z, 0.05 + px * 0.1, 4, delta
      );
      tilt.current.position.y = 2.4 * scroll;
    }
    if (spin.current) {
      // Not a turntable: the brain holds its ¾ profile and gently sways
      // and breathes, so it reads as alive rather than rotating.
      spin.current.rotation.y = BASE_YAW + 0.14 * Math.sin(t * 0.3) + 0.45 * scroll;
      spin.current.rotation.x = 0.03 * Math.sin(t * 0.23);
      spin.current.scale.setScalar(1 + 0.024 * Math.sin(t * 1.2));
    }
    if (coreLight.current) {
      coreLight.current.intensity = 5 + 2.2 * Math.sin(t * 1.2);
    }

    // Cursor ray in the sphere's local space → per-node hover influence
    let hoverEnabled = pointerNdc.current.x < 5;
    if (spin.current && hoverEnabled) {
      raycaster.setFromCamera(pointerNdc.current, state.camera);
      invMatrix.copy(spin.current.matrixWorld).invert();
      localRay.copy(raycaster.ray).applyMatrix4(invMatrix);
    } else {
      hoverEnabled = false;
    }

    const linkFade = 1 - 0.6 * scroll;
    const disperse = 1 + 0.4 * scroll;

    for (let i = 0; i < count; i++) {
      const e = easeInOutCubic(
        clamp01((t - ASSEMBLE_START - data.delays[i]) / ASSEMBLE_DURATION)
      );
      const p = nodePositions[i];
      p.lerpVectors(data.scatters[i], data.targets[i], e);
      const wobble = (1 - e) * 0.22;
      p.x += Math.sin(t * 1.4 + i * 1.7) * wobble;
      p.y += Math.cos(t * 1.1 + i * 2.3) * wobble;
      p.z += Math.sin(t * 1.7 + i * 0.9) * wobble;
      p.addScaledVector(
        data.targets[i],
        (e * Math.sin(t * 0.9 + i) * 0.018) / BRAIN_SCALE
      );
      // Scroll gently disperses the assembled lattice
      p.multiplyScalar(1 + (disperse - 1) * e);

      // Hover influence eases in and out
      const target = hoverEnabled
        ? Math.pow(Math.max(0, 1 - localRay.distanceToPoint(p) / 1.4), 2)
        : 0;
      influences[i] += (target - influences[i]) * Math.min(1, delta * 10);
    }

    const writeInstances = (mesh: THREE.InstancedMesh | null, indices: number[]) => {
      if (!mesh) return;
      indices.forEach((nodeIndex, k) => {
        const e = easeInOutCubic(
          clamp01((t - ASSEMBLE_START - data.delays[nodeIndex]) / ASSEMBLE_DURATION)
        );
        dummy.position.copy(nodePositions[nodeIndex]);
        dummy.scale.setScalar(
          data.sizes[nodeIndex] * (0.55 + 0.45 * e) * (1 + 1.1 * influences[nodeIndex])
        );
        dummy.updateMatrix();
        mesh.setMatrixAt(k, dummy.matrix);
      });
      mesh.instanceMatrix.needsUpdate = true;
    };
    writeInstances(glassMesh.current, data.glass);
    writeInstances(metalMesh.current, data.metal);

    // Links: blink in, shimmer indigo → electric blue, surge cyan near cursor
    for (let j = 0; j < data.edges.length; j++) {
      const [a, b] = data.edges[j];
      const o = j * 6;
      const pa = nodePositions[a];
      const pb = nodePositions[b];
      linePositions[o] = pa.x;
      linePositions[o + 1] = pa.y;
      linePositions[o + 2] = pa.z;
      linePositions[o + 3] = pb.x;
      linePositions[o + 4] = pb.y;
      linePositions[o + 5] = pb.z;

      const blink = clamp01((t - data.edgeDelays[j]) / 0.45);
      const shimmer = 0.5 + 0.5 * Math.sin(t * 0.8 + data.edgePhases[j]);
      const hover = Math.max(influences[a], influences[b]);
      const energy =
        blink *
        linkFade *
        (0.55 + 0.45 * Math.sin(t * 1.6 + data.edgePhases[j] * 2)) *
        (1 + 2.4 * hover);
      tmpColor
        .copy(data.edgeTints[j])
        .lerp(BLUE, 0.35 * shimmer)
        .lerp(CYAN, Math.min(1, hover * 1.2))
        .multiplyScalar(energy * 2.4);
      lineColors[o] = tmpColor.r;
      lineColors[o + 1] = tmpColor.g;
      lineColors[o + 2] = tmpColor.b;
      lineColors[o + 3] = tmpColor.r;
      lineColors[o + 4] = tmpColor.g;
      lineColors[o + 5] = tmpColor.b;
    }
    if (lines.current) {
      lines.current.geometry.attributes.position.needsUpdate = true;
      lines.current.geometry.attributes.color.needsUpdate = true;
    }

    // Sparkling stars: rare sharp twinkles, brightened near the cursor
    for (let i = 0; i < count; i++) {
      const o = i * 3;
      const p = nodePositions[i];
      sparklePositions[o] = p.x;
      sparklePositions[o + 1] = p.y;
      sparklePositions[o + 2] = p.z;
      const twinkle =
        Math.pow(
          Math.max(0, Math.sin(t * data.sparkleSpeeds[i] + data.sparklePhases[i])),
          8
        ) * 1.3;
      const glow = (0.22 + twinkle + influences[i] * 2.2) * clamp01((t - LINK_START) / 1);
      const tint = data.tints[i];
      sparkleColors[o] = tint.r * glow;
      sparkleColors[o + 1] = tint.g * glow;
      sparkleColors[o + 2] = tint.b * glow;
    }
    if (sparkles.current) {
      sparkles.current.geometry.attributes.position.needsUpdate = true;
      sparkles.current.geometry.attributes.color.needsUpdate = true;
    }

    // Data pulses: bright packets travelling along the links
    const pulsesLive = clamp01((t - LINK_START - 0.8) / 1);
    for (let k = 0; k < pulseCount; k++) {
      pulseState.progress[k] += pulseState.speed[k] * delta;
      if (pulseState.progress[k] >= 1) {
        pulseState.progress[k] = 0;
        pulseState.edge[k] = Math.floor(Math.random() * data.edges.length);
        pulseState.speed[k] = 0.3 + Math.random() * 0.5;
      }
      const [a, b] = data.edges[pulseState.edge[k]];
      const pr = pulseState.progress[k];
      const o = k * 3;
      pulsePositions[o] = nodePositions[a].x + (nodePositions[b].x - nodePositions[a].x) * pr;
      pulsePositions[o + 1] = nodePositions[a].y + (nodePositions[b].y - nodePositions[a].y) * pr;
      pulsePositions[o + 2] = nodePositions[a].z + (nodePositions[b].z - nodePositions[a].z) * pr;
      const intensity = Math.sin(Math.PI * pr) * pulsesLive * linkFade * 1.6;
      pulseColors[o] = CYAN.r * intensity;
      pulseColors[o + 1] = CYAN.g * intensity;
      pulseColors[o + 2] = CYAN.b * intensity;
    }
    if (pulsePoints.current) {
      pulsePoints.current.geometry.attributes.position.needsUpdate = true;
      pulsePoints.current.geometry.attributes.color.needsUpdate = true;
    }
  });

  const segments = quality === "high" ? 12 : 8;

  return (
    <group ref={tilt} rotation={[0.25, 0, 0.05]}>
      <group ref={spin}>
        {/* Luminous blue beads — self-lit like the reference's bright dots */}
        <instancedMesh ref={glassMesh} args={[undefined, undefined, data.glass.length]}>
          <sphereGeometry args={[1, segments, segments]} />
          <meshPhysicalMaterial
            color="#5b6cff"
            emissive="#4d63ff"
            emissiveIntensity={1.6}
            roughness={0.3}
            metalness={0.1}
            transparent
            opacity={0.9}
            clearcoat={0.7}
            clearcoatRoughness={0.3}
            envMapIntensity={0.9}
          />
        </instancedMesh>

        {/* Dark metallic data nodes */}
        <instancedMesh ref={metalMesh} args={[undefined, undefined, data.metal.length]}>
          <sphereGeometry args={[1, segments, segments]} />
          <meshStandardMaterial
            color="#10151f"
            metalness={0.95}
            roughness={0.28}
            envMapIntensity={1.6}
          />
        </instancedMesh>

        {/* Luminescent vector links */}
        <lineSegments ref={lines}>
          <bufferGeometry>
            <bufferAttribute attach="attributes-position" args={[linePositions, 3]} />
            <bufferAttribute attach="attributes-color" args={[lineColors, 3]} />
          </bufferGeometry>
          <lineBasicMaterial
            vertexColors
            transparent
            blending={THREE.AdditiveBlending}
            depthWrite={false}
            toneMapped={false}
          />
        </lineSegments>

        {/* Sparkling stars on the nodes */}
        <points ref={sparkles}>
          <bufferGeometry>
            <bufferAttribute attach="attributes-position" args={[sparklePositions, 3]} />
            <bufferAttribute attach="attributes-color" args={[sparkleColors, 3]} />
          </bufferGeometry>
          <pointsMaterial
            map={starTexture}
            vertexColors
            transparent
            depthWrite={false}
            blending={THREE.AdditiveBlending}
            size={0.22}
            sizeAttenuation
            toneMapped={false}
          />
        </points>

        {/* Data packets flowing through the network */}
        <points ref={pulsePoints}>
          <bufferGeometry>
            <bufferAttribute attach="attributes-position" args={[pulsePositions, 3]} />
            <bufferAttribute attach="attributes-color" args={[pulseColors, 3]} />
          </bufferGeometry>
          <pointsMaterial
            map={starTexture}
            vertexColors
            transparent
            depthWrite={false}
            blending={THREE.AdditiveBlending}
            size={0.2}
            sizeAttenuation
            toneMapped={false}
          />
        </points>

        {/* Inner glow only — the reference brain is dark inside, lit by its
            own cortex; the breathing point light shades the bead nodes */}
        <pointLight ref={coreLight} color="#6366F1" distance={7} decay={2} intensity={5} />
      </group>
    </group>
  );
}

export default function BrainKnowledgeSphere() {
  const [quality, setQuality] = useState<"high" | "low">("high");

  useEffect(() => {
    const small = window.innerWidth < 768;
    const coarse = window.matchMedia("(pointer: coarse)").matches;
    if (small || coarse) setQuality("low");
  }, []);

  return (
    <SceneCanvas
      className="absolute inset-0"
      camera={{ position: [0, 0, 11.6], fov: 42 }}
    >
      <ambientLight intensity={0.22} />
      {/* Minimalist studio: soft key + cool rim lights off the glass */}
      <directionalLight position={[4, 6, 6]} intensity={1.1} color="#dfe6ff" />
      <directionalLight position={[-6, 2, -4]} intensity={2.2} color="#6366F1" />
      <directionalLight position={[5, -3, -4]} intensity={2.2} color="#3D9BFF" />
      <Graph quality={quality} />
      {/* The reference's soft camera-bloom haze around every light source */}
      <EffectComposer>
        <Bloom
          mipmapBlur
          intensity={0.9}
          radius={0.75}
          luminanceThreshold={0.18}
          luminanceSmoothing={0.3}
        />
      </EffectComposer>
      <Environment resolution={256}>
        <Lightformer intensity={4} position={[0, 5, 2]} scale={[10, 1.5, 1]} color="#ffffff" />
        <Lightformer intensity={5} position={[-5, 1, 3]} rotation={[0, Math.PI / 3, 0]} scale={[3, 6, 1]} color="#6366F1" />
        <Lightformer intensity={4} position={[5, -0.5, 2]} rotation={[0, -Math.PI / 3, 0]} scale={[3, 6, 1]} color="#3D9BFF" />
      </Environment>
    </SceneCanvas>
  );
}
