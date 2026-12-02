import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "bballtrade — AI NBA Trade Simulator & GM Analyzer",
  description:
    "Simulate NBA trades with deterministic salary-cap matching and Google Gemini AI valuation grounded in contracts, potential, and historical NBA trades.",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en" className="dark">
      <body className="min-h-screen font-sans antialiased">{children}</body>
    </html>
  );
}
