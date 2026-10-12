"use client";

import { Html } from "@react-three/drei";
import { useFrame } from "@react-three/fiber";
import React, { useMemo, useRef, useState } from "react";
import * as THREE from "three";
import { SceneCanvas } from "./SceneCanvas";

export type GraphNode = {
  id: number;
  label: string;
  type: "document" | "policy" | "person" | "system";
};

const NODE_LABELS: Array<[string, GraphNode["type"]]> = [
  ["Compliance Policy v4", "policy"],
  ["AML Regulation 2026", "policy"],
  ["Employee Knowledge Handbook", "document"],
  ["Q3 Strategic Decisions", "document"],
  ["Customer Contract — Zenith", "document"],
  ["Data Retention Policy", "policy"],
  ["Slack #operations & Architecture", "system"],
  ["Risk Committee Minutes", "document"],
  ["KYC Procedure & Guidelines", "policy"],
  ["Head of Organizational Intelligence", "person"],
  ["Core Knowledge API Spec", "document"],
  ["Security Incident Review 0142", "document"],
  ["Vendor Due Diligence Framework", "policy"],
  ["Finance Shared Memory Drive", "system"],
  ["Audit Trail 2026", "document"],
  ["Branch Operations Playbook", "document"],
  ["Chief Technology Officer", "person"],
  ["Regulatory Filing Q2", "document"],
  ["Jira — Project Atlas Workspace", "system"],
  ["Credit Risk Scoring Model", "document"],
  ["Onboarding Architecture Checklist", "document"],
  ["Legal Counsel Review Notes", "document"],
  ["Data Governance Charter", "policy"],
  ["Treasury Playbook & Context", "document"],
];

// Vibrant "Living Aurora & Living Graph" palette
const TYPE_COLOR: Record<GraphNode["type"], string> = {
  document: "#3D9BFF", // Neon Sky
  policy: "#8A5CF6",   // Electric Violet
  person: "#F59E0B",   // Solar Amber
  system: "#EA580C",   // Sunset Flame
};

const TYPE_BADGE: Record<GraphNode["type"], { bg: string; text: string; label: string }> = {
  document: { bg: "bg-blue-500/20 border-blue-400/30", text: "text-blue-300", label: "Document" },
  policy: { bg: "bg-purple-500/20 border-purple-400/30", text: "text-purple-300", label: "Policy" },
  person: { bg: "bg-amber-500/20 border-amber-400/30", text: "text-amber-300", label: "Entity" },
  system: { bg: "bg-orange-500/20 border-orange-400/30", text: "text-orange-300", label: "System" },
};

function mulberry32(seed: number) {
  let a = seed;
  return () => {
    a |= 0;
    a = (a + 0x6d2b79f5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

function buildGraph() {
  const rng = mulberry32(42);
  const nodes = NODE_LABELS.map(([label, type], id) => {
    const i = id + 0.5;
    const phi = Math.acos(1 - (2 * i) / NODE_LABELS.length);
    const theta = Math.PI * (1 + Math.sqrt(5)) * i;
    const r = 1.6 + rng() * 0.9;
    return {
      id,
      label,
      type,
      position: new THREE.Vector3(
        r * Math.sin(phi) * Math.cos(theta),
        r * Math.cos(phi),
        r * Math.sin(phi) * Math.sin(theta),
      ),
    };
  });

  const edges: Array<[number, number]> = [];
  const seen = new Set<string>();
  for (const n of nodes) {
    const sorted = nodes
      .filter((m) => m.id !== n.id)
      .sort((a, b) => a.position.distanceTo(n.position) - b.position.distanceTo(n.position))
      .slice(0, 3);
    for (const m of sorted) {
      const key = [Math.min(n.id, m.id), Math.max(n.id, m.id)].join("-");
      if (!seen.has(key)) {
        seen.add(key);
        edges.push([n.id, m.id]);
      }
    }
  }
  return { nodes, edges };
}

// Fresnel shader for the glowing glass containment shell
const SHELL_VERT = /* glsl */ `
  varying vec3 vNormal;
  varying vec3 vPosition;
  void main() {
    vNormal = normalize(normalMatrix * normal);
    vPosition = position;
    gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0);
  }
`;

const SHELL_FRAG = /* glsl */ `
  varying vec3 vNormal;
  varying vec3 vPosition;
  void main() {
    float fresnel = pow(1.0 - abs(dot(vNormal, vec3(0.0, 0.0, 1.0))), 2.8);
    // Dynamic chromatic blend: Amber + Violet rim glow
    vec3 colorA = vec3(0.98, 0.45, 0.10); // Amber-orange (#F97316)
    vec3 colorB = vec3(0.54, 0.36, 0.96); // Electric Violet (#8A5CF6)
    float mixFactor = 0.5 + 0.5 * sin(vPosition.y * 1.5);
    vec3 rimColor = mix(colorA, colorB, mixFactor);
    gl_FragColor = vec4(rimColor, fresnel * 0.55);
  }
`;

function Graph({ onHover }: { onHover?: (node: GraphNode | null) => void }) {
  const { nodes, edges } = useMemo(buildGraph, []);
  const group = useRef<THREE.Group>(null);
  const [hovered, setHovered] = useState<number | null>(null);
  const hoveredRef = useRef<number | null>(null);
  hoveredRef.current = hovered;

  const edgeGeo = useMemo(() => {
    const positions = new Float32Array(edges.length * 6);
    edges.forEach(([a, b], i) => {
      positions.set(nodes[a].position.toArray(), i * 6);
      positions.set(nodes[b].position.toArray(), i * 6 + 3);
    });
    const geo = new THREE.BufferGeometry();
    geo.setAttribute("position", new THREE.BufferAttribute(positions, 3));
    return geo;
  }, [nodes, edges]);

  const litEdgeGeo = useMemo(() => {
    if (hovered === null) return null;
    const connected = edges.filter(([a, b]) => a === hovered || b === hovered);
    if (!connected.length) return null;
    const positions = new Float32Array(connected.length * 6);
    connected.forEach(([a, b], i) => {
      positions.set(nodes[a].position.toArray(), i * 6);
      positions.set(nodes[b].position.toArray(), i * 6 + 3);
    });
    const geo = new THREE.BufferGeometry();
    geo.setAttribute("position", new THREE.BufferAttribute(positions, 3));
    return geo;
  }, [hovered, nodes, edges]);

  useFrame((_, delta) => {
    if (group.current && hoveredRef.current === null) {
      group.current.rotation.y += delta * 0.15;
      group.current.rotation.x = Math.sin(Date.now() * 0.0003) * 0.08;
    }
  });

  function setHover(id: number | null) {
    setHovered(id);
    onHover?.(id === null ? null : nodes[id]);
  }

  return (
    <group ref={group}>
      {/* Outer ambient glass sphere with Living Aurora rim */}
      <mesh>
        <sphereGeometry args={[2.9, 48, 48]} />
        <shaderMaterial
          vertexShader={SHELL_VERT}
          fragmentShader={SHELL_FRAG}
          transparent
          depthWrite={false}
          blending={THREE.AdditiveBlending}
        />
      </mesh>

      {/* Internal ambient glowing orbital rings */}
      <mesh rotation={[Math.PI / 4, 0, 0]}>
        <ringGeometry args={[2.7, 2.73, 64]} />
        <meshBasicMaterial
          color="#EA580C"
          transparent
          opacity={0.3}
          side={THREE.DoubleSide}
          blending={THREE.AdditiveBlending}
        />
      </mesh>
      <mesh rotation={[-Math.PI / 3, Math.PI / 6, 0]}>
        <ringGeometry args={[2.8, 2.83, 64]} />
        <meshBasicMaterial
          color="#8A5CF6"
          transparent
          opacity={0.35}
          side={THREE.DoubleSide}
          blending={THREE.AdditiveBlending}
        />
      </mesh>

      {/* Inactive knowledge connection lines */}
      <lineSegments geometry={edgeGeo}>
        <lineBasicMaterial
          color="#6366F1"
          transparent
          opacity={0.28}
          depthWrite={false}
          blending={THREE.AdditiveBlending}
        />
      </lineSegments>

      {/* Lit connection lines on hover */}
      {litEdgeGeo && (
        <lineSegments geometry={litEdgeGeo}>
          <lineBasicMaterial
            color="#F97316"
            transparent
            opacity={0.95}
            depthWrite={false}
            blending={THREE.AdditiveBlending}
          />
        </lineSegments>
      )}

      {/* Knowledge nodes */}
      {nodes.map((n) => {
        const isHovered = hovered === n.id;
        const color = TYPE_COLOR[n.type];
        const badge = TYPE_BADGE[n.type];

        return (
          <mesh
            key={n.id}
            position={n.position}
            scale={isHovered ? 2.2 : 1}
            onPointerOver={(e) => {
              e.stopPropagation();
              setHover(n.id);
            }}
            onPointerOut={() => setHover(null)}
          >
            <sphereGeometry args={[0.085, 16, 16]} />
            <meshBasicMaterial color={isHovered ? "#FFFFFF" : color} />

            {/* Glowing outer halo around each node */}
            <pointLight
              color={color}
              distance={isHovered ? 1.5 : 0.6}
              intensity={isHovered ? 3.5 : 0.8}
            />

            {/* Interactive tooltip pill */}
            {isHovered && (
              <Html distanceFactor={7} position={[0, 0.26, 0]} center>
                <div className="pointer-events-none whitespace-nowrap rounded-xl border border-white/20 bg-[#09090B]/95 p-3 text-xs font-medium text-white shadow-[0_0_30px_rgba(234,88,12,0.45)] backdrop-blur-md transition-all">
                  <div className="flex items-center gap-2 mb-1">
                    <span className={`inline-block px-1.5 py-0.5 rounded text-[10px] uppercase font-bold border ${badge.bg} ${badge.text}`}>
                      {badge.label}
                    </span>
                    <span className="text-[10px] text-zinc-400">Node #{n.id + 1}</span>
                  </div>
                  <div className="font-semibold text-zinc-100">{n.label}</div>
                  <div className="text-[10px] text-zinc-400 mt-1">Connected across active memory layer</div>
                </div>
              </Html>
            )}
          </mesh>
        );
      })}
    </group>
  );
}

export default function GraphScene({
  onHover,
}: {
  onHover?: (node: GraphNode | null) => void;
}) {
  return (
    <SceneCanvas className="h-full w-full" camera={{ position: [0, 0, 7.2], fov: 42 }}>
      <ambientLight intensity={0.5} />
      <directionalLight position={[5, 5, 5]} intensity={1.2} color="#FFFDF7" />
      <directionalLight position={[-5, -5, -5]} intensity={1.0} color="#8A5CF6" />
      <Graph onHover={onHover} />
    </SceneCanvas>
  );
}
