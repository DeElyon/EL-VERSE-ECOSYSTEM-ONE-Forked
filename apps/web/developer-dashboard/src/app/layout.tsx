import React from 'react';
import { ThemeToggle } from '@elverse/shared-ui';
import { PwaClient } from '@elverse/pwa';
import './globals.css';

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <head>
        <link rel="manifest" href="/manifest.webmanifest" />
        <meta name="theme-color" content="#0066FF" />
        <meta name="apple-mobile-web-app-capable" content="yes" />
        <meta name="apple-mobile-web-app-status-bar-style" content="black-translucent" />
        <link rel="apple-touch-icon" href="/icons/pwa-192.png" />
        <link rel="apple-touch-startup-image" href="/icons/pwa-512.png" />
      </head>
      <body style={{ margin: 0, fontFamily: 'sans-serif' }}>
        {children}
        <ThemeToggle />
              <PwaClient appName="EL CODERS Developer" installDisabled={false} />
      </body>
    </html>
  );
}
