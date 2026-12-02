import type { Config } from "tailwindcss";

const config: Config = {
  content: ["./src/**/*.{js,ts,jsx,tsx,mdx}"],
  theme: {
    extend: {
      colors: {
        court: {
          950: "#070B14",
          900: "#0D1322",
          800: "#151E32",
          700: "#1F2B44",
        },
      },
    },
  },
  plugins: [],
};

export default config;
