import React from 'react';
import { LogoMark } from '@/components/brand/logo';

interface BrandMarkProps {
  className?: string;
  size?: number;
  dark?: boolean;
}

export const BrandMark: React.FC<BrandMarkProps> = ({
  className = 'brand-mark',
  size = 32,
  dark = false,
}) => (
  <span
    className={className}
    style={{
      display: 'inline-flex',
      alignItems: 'center',
      justifyContent: 'center',
      width: size,
      height: size,
      borderRadius: Math.round(size * 0.25),
      background: dark ? '#0B0B0C' : 'transparent',
      color: dark ? '#FFFFFF' : '#0B0B0C',
      flexShrink: 0,
    }}
  >
    <LogoMark size={Math.round(size * 0.75)} onDark={dark} />
  </span>
);
