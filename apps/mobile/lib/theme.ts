import { useColorScheme } from 'react-native';
import AsyncStorage from '@react-native-async-storage/async-storage';

export const tokens = {
  lightBg: '#FAFAFA',
  darkBg: '#0F0F10',
  ink: {
    1000: '#0F0F10',
    900: '#111111',
    700: '#3D3D3D',
    500: '#6F6F6F',
    300: '#B5B5B5',
    150: '#DEDEDE',
    75: '#EFEFEF',
  },
  paper: { 0: '#FAFAFA' },
  violet: '#8A5CF6',
  gradient: ['#8A5CF6', '#6366F1', '#3D9BFF'] as const,
};

export function useTheme() {
  const system = useColorScheme();
  return system === 'dark' ? 'dark' : 'light';
}

export async function persistTheme(theme: 'light' | 'dark') {
  await AsyncStorage.setItem('cb-theme', theme);
}
