/** @type {import('tailwindcss').Config} */
module.exports = {
  content: ['./app/**/*.{js,jsx,ts,tsx}', './components/**/*.{js,jsx,ts,tsx}'],
  presets: [require('nativewind/preset')],
  theme: {
    extend: {
      colors: {
        background: '#FFFDF7', // Warm Cream
        surface: '#FFFFFF',
        paper: { 0: '#FFFDF7' },
        ink: {
          1000: '#18181B', // Deep Zinc
          900: '#27272A',
          700: '#3F3F46',
          500: '#71717A',  // Muted Zinc
          300: '#A1A1AA',
          150: '#E4E4E7',  // Hairline border
          75: '#F4F4F5',
        },
        space: '#09090B', // Obsidian
        brand: {
          deep: '#09090B',
          forest: '#18181B',
          emerald: '#EA580C',
          mint: '#F59E0B',
          softMint: '#FEF3C7',
          lavender: '#C4B5FD',
          orange: '#F97316',
          amber: '#F59E0B',
          ivory: '#FFFDF7',
          graphite: '#18181B',
          stone: '#71717A',
          mist: '#E4E4E7',
        },
        violet: '#C4B5FD',
        electric: '#EA580C',
        neon: '#F59E0B',
        primary: '#EA580C',
        accent: '#F97316',
      },
      fontFamily: {
        satoshi: ['Satoshi'],
        display: ['Satoshi'],
      },
      borderRadius: {
        lg: '20px',
        btn: '14px',
      },
    },
  },
  plugins: [],
};
