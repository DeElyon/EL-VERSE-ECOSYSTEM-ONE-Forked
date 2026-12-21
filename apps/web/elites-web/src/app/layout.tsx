import type { Metadata } from "next";
import "./globals.css";
import { PwaClient } from '@elverse/pwa';

export const metadata: Metadata = {
  title: "ELITES | The tech academy built on real mentorship",
  description:
    "ELITES is a tech academy where learners grow from E to S rank with mentor-led tracks, practical projects, and an AI mentor that keeps you moving.",
  applicationName: "ELITES",
  icons: { icon: "/assets/elites-logo.jpeg" },
  openGraph: {
    title: "ELITES | The tech academy built on real mentorship",
    description:
      "A tech academy for serious learners. Mentor-led tracks, real projects, and a clear path from beginner to S-rank.",
    type: "website",
  },
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <head>
        <link rel="manifest" href="/manifest.webmanifest" />
        <meta name="theme-color" content="#8B5CF6" />
        <meta name="apple-mobile-web-app-capable" content="yes" />
        <meta name="apple-mobile-web-app-status-bar-style" content="black-translucent" />
        <link rel="apple-touch-icon" href="/icons/pwa-192.png" />
        <link rel="apple-touch-startup-image" href="/icons/pwa-512.png" />
      </head>
      <body>{children}<PwaClient appName="ELITES" installDisabled={false} installStyle="pill" />
      </body>
    </html>
  );
}
