"use client";

import { useFrame } from "@react-three/fiber";
import { useMemo, useRef } from "react";
import * as THREE from "three";
import { SceneCanvas } from "./SceneCanvas";

const BLUE = new THREE.Color("#6366F1");
const CYAN = new THREE.Color("#3D9BFF");
const VIOLET = new THREE.Color("#8A5CF6");
const MAGENTA = new THREE.Color("#FF6BDB");

const COUNT = 3200;
const GOLDEN = 2.399963229728653;

// Quantum-vortex energy shell: golden-angle particle packing, layered wave
// interference, rotating vortex currents, breathing radius. Ported from an
// imperative three.js swarm into r3f points so it shares SceneCanvas (mobile
// gradient fallback, off-screen pause) and needs no bloom pass — the additive
// glow sprites carry the light.
const PARAMS = { radius: 2.05, flow: 0.35, vortex: 3.5, layers: 8, pulse: 1.1 };

/** Soft round glow sprite. */
function makeGlowTexture() {
  const size = 64;
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = size;
  const ctx = canvas.getContext("2d")!;
  const glow = ctx.createRadialGradient(32, 32, 0, 32, 32, 32);
  glow.addColorStop(0, "rgba(255,255,255,1)");
  glow.addColorStop(0.3, "rgba(200,225,255,0.5)");
  glow.addColorStop(1, "rgba(0,0,0,0)");
  ctx.fillStyle = glow;
  ctx.fillRect(0, 0, size, size);
  return new THREE.CanvasTexture(canvas);
}

function Swarm() {
  const points = useRef<THREE.Points>(null);
  const group = useRef<THREE.Group>(null);
  const glowTexture = useMemo(makeGlowTexture, []);
  const positions = useMemo(() => new Float32Array(COUNT * 3), []);
  const colors = useMemo(() => new Float32Array(COUNT * 3), []);
  const tmpColor = useMemo(() => new THREE.Color(), []);

  useFrame((state) => {
    const time = state.clock.getElapsedTime();
    const { radius, flow, vortex, layers, pulse } = PARAMS;

    if (group.current) {
      group.current.rotation.y = time * 0.04;
      group.current.rotation.x = 0.18 + 0.05 * Math.sin(time * 0.17);
    }

    for (let i = 0; i < COUNT; i++) {
      const t = i / COUNT;
      const layerT = Math.floor(t * layers) / layers;

      const phi = Math.acos(1 - 2 * t);
      const theta = i * GOLDEN + time * flow;

      const wave = Math.sin(theta * 2 + time * pulse + layerT * 12);
      const breathing = 1 + 0.16 * Math.sin(time * pulse + layerT * 8);
      const r = radius * breathing;

      const sx = Math.sin(phi) * Math.cos(theta);
      const sy = Math.cos(phi);
      const sz = Math.sin(phi) * Math.sin(theta);
      const swirl = vortex * (0.15 + 0.85 * Math.abs(sy));

      const o = i * 3;
      positions[o] = (sx + Math.cos(theta * 3 + time) * swirl * 0.08) * r;
      positions[o + 1] = (sy + wave * 0.12) * r;
      positions[o + 2] = (sz + Math.sin(theta * 3 + time) * swirl * 0.08) * r;

      // Arvix wash instead of the original free-running HSL cycle: violet
      // outer layers → electric blue → cyan on the energy crests, with a
      // magenta flash on the very brightest particles.
      const energy = 0.5 + 0.5 * wave;
      tmpColor
        .copy(BLUE)
        .lerp(VIOLET, layerT)
        .lerp(CYAN, energy * 0.55)
        .lerp(MAGENTA, Math.pow(energy, 4) * 0.35)
        .multiplyScalar(0.22 + 0.85 * energy);
      colors[o] = tmpColor.r;
      colors[o + 1] = tmpColor.g;
      colors[o + 2] = tmpColor.b;
    }

    if (points.current) {
      points.current.geometry.attributes.position.needsUpdate = true;
      points.current.geometry.attributes.color.needsUpdate = true;
    }
  });

  return (
    <group ref={group}>
      <points ref={points}>
        <bufferGeometry>
          <bufferAttribute attach="attributes-position" args={[positions, 3]} />
          <bufferAttribute attach="attributes-color" args={[colors, 3]} />
        </bufferGeometry>
        <pointsMaterial
          map={glowTexture}
          vertexColors
          transparent
          depthWrite={false}
          blending={THREE.AdditiveBlending}
          size={0.1}
          sizeAttenuation
          toneMapped={false}
        />
      </points>
    </group>
  );
}

export default function EnergySwarm({ className = "" }: { className?: string }) {
  return (
    <SceneCanvas className={className} camera={{ position: [0, 0, 6.2], fov: 50 }}>
      <Swarm />
    </SceneCanvas>
  );
}
