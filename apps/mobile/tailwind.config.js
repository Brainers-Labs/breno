/** @type {import('tailwindcss').Config} */
module.exports = {
  content: ['./app/**/*.{js,jsx,ts,tsx}', './components/**/*.{js,jsx,ts,tsx}'],
  presets: [require('nativewind/preset')],
  theme: {
    extend: {
      colors: {
        // New scheme per Image 1/2 — map to existing web tokens
        background: '#FAFAFA', // light Ivory (Image 2) — was #F8FAFC
        surface: '#FAFAFA',
        paper: { 0: '#FAFAFA' },
        ink: {
          1000: '#0F0F10', // dark Charcoal (Image 2) — was #000000
          900: '#111111',
          700: '#3D3D3D',
          500: '#6F6F6F',
          300: '#B5B5B5',
          150: '#DEDEDE',
          75: '#EFEFEF',
        },
        space: '#0F0F10', // dark bg — Image 1
        violet: '#8A5CF6',
        electric: '#6366F1',
        neon: '#3D9BFF',
        primary: '#2563EB',
        accent: '#7C3AED',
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
