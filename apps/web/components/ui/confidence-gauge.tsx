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

  const color = pct >= 0.8 ? '#22c55e' : pct >= 0.6 ? '#f59e0b' : '#ef4444';

  return (
    <div style={{ position: 'relative', width: size, height: size }}>
      <svg width={size} height={size} style={{ transform: 'rotate(-90deg)' }}>
        <circle
          cx={size / 2} cy={size / 2} r={radius}
          fill="none" stroke="#1e293b" strokeWidth="6"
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
