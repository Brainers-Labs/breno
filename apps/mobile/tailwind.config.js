/** @type {import('tailwindcss').Config} */
module.exports = {
  content: ['./app/**/*.{js,jsx,ts,tsx}', './components/**/*.{js,jsx,ts,tsx}'],
  presets: [require('nativewind/preset')],
  theme: {
    extend: {
      colors: {
        background: '#F7F8F4', // Ivory
        surface: '#FFFFFF',
        paper: { 0: '#F7F8F4' },
        ink: {
          1000: '#161B19', // Graphite
          900: '#0D2924',  // Forest
          700: '#3D3D3D',
          500: '#7C8581',  // Stone
          300: '#B5B5B5',
          150: '#E5EBE7',  // Mist
          75: '#E8EFEB',
        },
        space: '#071412', // Deep
        brand: {
          deep: '#071412',
          forest: '#0D2924',
          emerald: '#176B5B',
          mint: '#8FD8BF',
          softMint: '#CDEDE0',
          ivory: '#F7F8F4',
          graphite: '#161B19',
          stone: '#7C8581',
          mist: '#E5EBE7',
        },
        violet: '#176B5B',
        electric: '#176B5B',
        neon: '#8FD8BF',
        primary: '#176B5B',
        accent: '#176B5B',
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
