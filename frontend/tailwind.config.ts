import type { Config } from "tailwindcss";

const config: Config = {
  content: ["./src/**/*.{js,ts,jsx,tsx,mdx}"],
  theme: {
    extend: {
      colors: {
        // NBA Broadcast Data-Dense Palette (ui-ux-pro-max + official league tones)
        court: "#F4F6FA",
        arena: "#0B1528",
        "nba-blue": "#1D428A",
        "nba-red": "#C8102E",
        "nba-gold": "#D97706",
        "nba-green": "#0D7A5F",
        muted: "#E8EDF5",
      },
      fontFamily: {
        display: ['"Barlow Condensed"', "ui-sans-serif", "sans-serif"],
        sans: ['"Barlow"', "ui-sans-serif", "system-ui", "sans-serif"],
      },
    },
  },
  plugins: [],
};

export default config;
