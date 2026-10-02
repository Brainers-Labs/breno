import { useColorScheme } from 'react-native';
import AsyncStorage from '@react-native-async-storage/async-storage';

export const tokens = {
  lightBg: '#FFFDF7', // Warm Cream
  darkBg: '#09090B',  // Obsidian
  brand: {
    deep: '#09090B',
    forest: '#18181B',
    emerald: '#EA580C',
    emeraldHover: '#C2410C',
    mint: '#F59E0B',
    softMint: '#FEF3C7',
    lavender: '#C4B5FD',
    lavenderSoft: '#DDD6FE',
    orange: '#F97316',
    amber: '#F59E0B',
    ivory: '#FFFDF7',
    white: '#FFFFFF',
    graphite: '#18181B',
    stone: '#71717A',
    mist: '#E4E4E7',
  },
  surface: {
    light: '#FFFFFF',
    dark: '#18181B',
    darkElevated: '#27272A',
  },
  ink: {
    1000: '#18181B',
    900: '#27272A',
    700: '#3F3F46',
    500: '#71717A',
    300: '#A1A1AA',
    150: '#E4E4E7',
    75: '#F4F4F5',
  },
  paper: { 0: '#FFFDF7' },
  accent: '#EA580C',
  violet: '#C4B5FD',
  mint: '#F59E0B',
  softMint: '#FEF3C7',
  gradient: ['#18181B', '#EA580C', '#F59E0B'] as const,
};

export function useTheme() {
  const system = useColorScheme();
  return system === 'dark' ? 'dark' : 'light';
}

export async function persistTheme(theme: 'light' | 'dark') {
  await AsyncStorage.setItem('cb-theme', theme);
}
