'use client';

interface ConfidenceGaugeProps {
  score: number; // 0.0 – 1.0
  size?: number;
}

export default function ConfidenceGauge({ score, size = 80 }: ConfidenceGaugeProps) {
  const pct = Math.min(Math.max(score, 0), 1);
  const radius = (size / 2) - 6;
  const circumference = 2 * Math.PI * radius;
  const dash = pct * circumference;
  // Confidence is an AI/intelligence-quality signal, so it always renders in the
  // intelligence-accent amber (per DESIGN.md) — the arc length and % label already
  // carry the magnitude, so the color itself doesn't need to grade good/bad.
  const color = 'var(--intelligence-accent)';

  return (
    <div style={{ position: 'relative', width: size, height: size }}>
      <svg width={size} height={size} style={{ transform: 'rotate(-90deg)' }}>
        <circle
          cx={size / 2} cy={size / 2} r={radius}
          fill="none" stroke="var(--border-default)" strokeWidth="6"
        />
        <circle
          cx={size / 2} cy={size / 2} r={radius}
          fill="none" stroke={color} strokeWidth="6"
          strokeDasharray={`${dash} ${circumference}`}
          strokeLinecap="round"
          style={{ transition: 'stroke-dasharray 0.6s ease' }}
        />
      </svg>
      <div style={{
        position: 'absolute', inset: 0,
        display: 'flex', flexDirection: 'column',
        alignItems: 'center', justifyContent: 'center',
      }}>
        <span style={{ fontSize: size * 0.2, fontWeight: 700, color, lineHeight: 1 }}>
          {Math.round(pct * 100)}%
        </span>
      </div>
    </div>
  );
}
