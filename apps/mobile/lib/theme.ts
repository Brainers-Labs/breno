import { useColorScheme } from 'react-native';
import AsyncStorage from '@react-native-async-storage/async-storage';

export const tokens = {
  lightBg: '#F7F8F4', // Ivory
  darkBg: '#071412',  // Deep
  brand: {
    deep: '#071412',
    forest: '#0D2924',
    emerald: '#176B5B',
    emeraldHover: '#21816E',
    mint: '#8FD8BF',
    softMint: '#CDEDE0',
    ivory: '#F7F8F4',
    white: '#FFFFFF',
    graphite: '#161B19',
    stone: '#7C8581',
    mist: '#E5EBE7',
  },
  surface: {
    light: '#FFFFFF',
    dark: '#0D2924',
    darkElevated: '#112F29',
  },
  ink: {
    1000: '#161B19',
    900: '#0D2924',
    700: '#3D3D3D',
    500: '#7C8581',
    300: '#B5B5B5',
    150: '#E5EBE7',
    75: '#E8EFEB',
  },
  paper: { 0: '#F7F8F4' },
  accent: '#176B5B',
  violet: '#176B5B',
  mint: '#8FD8BF',
  softMint: '#CDEDE0',
  gradient: ['#0D2924', '#176B5B', '#8FD8BF'] as const,
};

export function useTheme() {
  const system = useColorScheme();
  return system === 'dark' ? 'dark' : 'light';
}

export async function persistTheme(theme: 'light' | 'dark') {
  await AsyncStorage.setItem('cb-theme', theme);
}
