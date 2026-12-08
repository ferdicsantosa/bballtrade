import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "bballtrade — NBA Trade Desk & Cap Simulator",
  description:
    "Simulate NBA trades with deterministic salary-cap matching and AI valuation grounded in contracts, player age, and historical NBA trades.",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en">
      <head>
        <meta name="theme-color" content="#0B1528" />
        <link rel="preconnect" href="https://fonts.googleapis.com" />
        <link
          rel="preconnect"
          href="https://fonts.gstatic.com"
          crossOrigin="anonymous"
        />
        <link
          href="https://fonts.googleapis.com/css2?family=Barlow+Condensed:wght@500;600;700&family=Barlow:wght@400;500;600;700&display=swap"
          rel="stylesheet"
        />
      </head>
      <body className="min-h-screen bg-court font-sans text-arena antialiased">
        {children}
      </body>
    </html>
  );
}
