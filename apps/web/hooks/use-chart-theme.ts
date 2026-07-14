'use client';

import { useTheme } from '@/components/providers/theme-provider';

export interface ChartTheme {
  axis: string;
  grid: string;
  tooltipBg: string;
  tooltipBorder: string;
  tooltipText: string;
}

// useChartTheme supplies axis/grid/tooltip colours for the Recharts wrappers.
// Recharts renders to SVG/canvas and can't read CSS variables, so we resolve
// concrete colours from the active theme here.
export function useChartTheme(): ChartTheme {
  const { theme } = useTheme();
  const dark = theme === 'dark';
  return {
    axis: dark ? '#94A3B8' : '#64748B',
    grid: dark ? '#1E293B' : '#E2E8F0',
    tooltipBg: dark ? '#1E293B' : '#FFFFFF',
    tooltipBorder: dark ? '#334155' : '#E2E8F0',
    tooltipText: dark ? '#E2E8F0' : '#0F172A',
  };
}
