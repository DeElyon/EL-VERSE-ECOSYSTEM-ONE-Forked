'use client';

import { useEffect, useState } from 'react';

type BeforeInstallPromptEvent = Event & {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed'; platform: string }>;
};

type PwaClientProps = {
  appName: string;
  installDisabled?: boolean;
  installStyle?: 'banner' | 'pill';
};

const cooldownMs = 30 * 24 * 60 * 60 * 1000;

function dismissedKey(appName: string): string {
  return `elverse:pwa-install-dismissed:${appName.toLowerCase().replace(/[^a-z0-9]+/g, '-')}`;
}

export function PwaClient({ appName, installDisabled = false, installStyle = 'banner' }: PwaClientProps) {
  const [installEvent, setInstallEvent] = useState<BeforeInstallPromptEvent | null>(null);
  const [showInstall, setShowInstall] = useState(false);

  useEffect(() => {
    if ('serviceWorker' in navigator) {
      void navigator.serviceWorker.register('/sw.js', { scope: '/' }).catch(() => undefined);
    }

    if (installDisabled) return;
    const onPrompt = (event: Event) => {
      event.preventDefault();
      const savedAt = Number(localStorage.getItem(dismissedKey(appName)) || 0);
      if (Date.now() - savedAt >= cooldownMs) {
        setInstallEvent(event as BeforeInstallPromptEvent);
        setShowInstall(true);
      }
    };
    window.addEventListener('beforeinstallprompt', onPrompt);
    return () => window.removeEventListener('beforeinstallprompt', onPrompt);
  }, [appName, installDisabled]);

  const install = async () => {
    if (!installEvent) return;
    await installEvent.prompt();
    await installEvent.userChoice;
    setInstallEvent(null);
    setShowInstall(false);
  };

  const dismiss = () => {
    localStorage.setItem(dismissedKey(appName), String(Date.now()));
    setShowInstall(false);
  };

  if (!showInstall || !installEvent) return null;
  return (
    <aside aria-label={`${appName} app installation`} style={installStyle === 'pill' ? pillStyle : bannerStyle}>
      <span style={installStyle === 'pill' ? pillCopyStyle : undefined}><strong>Install {appName}</strong><small style={installStyle === 'pill' ? pillHintStyle : undefined}>Open it from your home screen.</small></span>
      <button type="button" onClick={() => void install()} style={installStyle === 'pill' ? pillPrimaryStyle : primaryStyle}>Install</button>
      <button type="button" onClick={dismiss} aria-label="Dismiss install prompt" style={installStyle === 'pill' ? pillCloseStyle : closeStyle}>×</button>
    </aside>
  );
}

const bannerStyle = { position: 'fixed' as const, zIndex: 10000, left: 16, right: 16, bottom: 16, display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 16, padding: '14px 16px', borderRadius: 14, color: '#fff', background: '#14141c', border: '1px solid rgba(255,255,255,.16)', boxShadow: '0 12px 36px rgba(0,0,0,.32)', font: '14px/1.45 system-ui,sans-serif' };
const primaryStyle = { border: 0, borderRadius: 9, padding: '9px 14px', color: '#111', background: '#f3f4f6', fontWeight: 700, cursor: 'pointer' };
const closeStyle = { border: 0, color: '#fff', background: 'transparent', fontSize: 22, cursor: 'pointer' };
const pillStyle = { position: 'fixed' as const, zIndex: 10000, right: 16, bottom: 'calc(16px + env(safe-area-inset-bottom))', display: 'flex', alignItems: 'center', gap: 10, maxWidth: 'min(410px, calc(100vw - 24px))', padding: '9px 10px 9px 15px', borderRadius: 999, color: '#f8fafc', background: 'rgba(20,20,28,.96)', border: '1px solid rgba(255,255,255,.16)', boxShadow: '0 12px 36px rgba(0,0,0,.32)', font: '12px/1.25 system-ui,sans-serif', backdropFilter: 'blur(16px)' };
const pillCopyStyle = { display: 'grid', gap: 2, minWidth: 0, flex: '1 1 auto' };
const pillHintStyle = { color: '#a8a8b5', fontSize: 10, whiteSpace: 'nowrap' as const };
const pillPrimaryStyle = { border: 0, borderRadius: 999, padding: '8px 12px', color: '#16131c', background: '#e5cb85', fontSize: 11, fontWeight: 750, cursor: 'pointer', minHeight: 34 };
const pillCloseStyle = { border: 0, color: '#b7b7c2', background: 'transparent', fontSize: 19, lineHeight: 1, cursor: 'pointer', padding: '4px', minWidth: 28, minHeight: 28 };
