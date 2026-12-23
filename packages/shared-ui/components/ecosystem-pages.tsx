'use client';

import React, { useEffect, useState } from 'react';
import Link from 'next/link';
import { motion, useReducedMotion } from 'framer-motion';

export type EcosystemBrand = 'elcoders' | 'elites' | 'president' | 'elspace' | 'elaccess' | 'nexel' | 'client' | 'crm' | 'business' | 'developer' | 'admin' | 'ai' | 'onboarding' | 'automation';

const brands: Record<EcosystemBrand, { name: string; accent: string; tagline: string; title: string; subtitle: string; images: string[] }> = {
  elcoders: { name: 'ELCODERS', accent: '#1769ff', tagline: 'Build what moves the world.', title: 'Ship the next big thing.', subtitle: 'Product engineering for ambitious teams.', images: ['photo-1518770660439-4636190af475', 'photo-1519389950473-47ba0277781c', 'photo-1555066931-4365d14bab8c'] },
  elites: { name: 'ELITES', accent: '#a78bfa', tagline: 'Earn your next rank.', title: 'Your next level starts here.', subtitle: 'Learn with mentors. Build with purpose.', images: ['photo-1516321318423-f06f85e504b3', 'photo-1519389950473-47ba0277781c', 'photo-1518770660439-4636190af475'] },
  president: { name: 'PRESIDENT HANDLE', accent: '#f4ad35', tagline: 'Lead the whole constellation.', title: 'Good to have you back.', subtitle: 'Your ecosystem, in clear view.', images: ['photo-1451187580459-43490279c0fa', 'photo-1519389950473-47ba0277781c', 'photo-1480714378408-67cf0d13bc1b'] },
  elspace: { name: 'EL SPACE', accent: '#10b981', tagline: 'Make good work happen.', title: 'Room to do your best work.', subtitle: 'Find talent. Make progress together.', images: ['photo-1497366754035-f200968a6e72', 'photo-1497366811353-6870744d04b2', 'photo-1521737711867-e3b97375f902'] },
  elaccess: { name: 'EL ACCESS', accent: '#f97316', tagline: 'Your first real step.', title: 'Start your story here.', subtitle: 'Real opportunities. Real experience.', images: ['photo-1521737711867-e3b97375f902', 'photo-1522071820081-009f0129c71c', 'photo-1516321318423-f06f85e504b3'] },
  nexel: { name: 'NEXEL', accent: '#ec4899', tagline: 'Find your people.', title: 'Better together.', subtitle: 'A community for people making things.', images: ['photo-1529156069898-49953e39b3ac', 'photo-1521737711867-e3b97375f902', 'photo-1522071820081-009f0129c71c'] },
  client: { name: 'EL CODERS CLIENT', accent: '#1769ff', tagline: 'Your project, moving forward.', title: 'Welcome back.', subtitle: 'Keep every project on track.', images: ['photo-1497366754035-f200968a6e72', 'photo-1521737711867-e3b97375f902', 'photo-1497366811353-6870744d04b2'] },
  crm: { name: 'EL VERSE CRM', accent: '#818cf8', tagline: 'Relationships that move work.', title: 'Back to the big picture.', subtitle: 'Your team and customers, connected.', images: ['photo-1556761175-b413da4baf72', 'photo-1521737711867-e3b97375f902', 'photo-1497366754035-f200968a6e72'] },
  business: { name: 'BUSINESS', accent: '#f4ad35', tagline: 'See what is taking shape.', title: 'Your business at a glance.', subtitle: 'Make the next decision with confidence.', images: ['photo-1486406146926-c627a92ad1ab', 'photo-1497366754035-f200968a6e72', 'photo-1556761175-b413da4baf72'] },
  developer: { name: 'DEVELOPER', accent: '#38bdf8', tagline: 'Tools for the people who build.', title: 'Back to your workbench.', subtitle: 'The tools and signals you need, together.', images: ['photo-1518770660439-4636190af475', 'photo-1555066931-4365d14bab8c', 'photo-1519389950473-47ba0277781c'] },
  admin: { name: 'EL VERSE ADMIN', accent: '#f4ad35', tagline: 'Keep the ecosystem in balance.', title: 'Welcome back, admin.', subtitle: 'A clear view across every part of EL VERSE.', images: ['photo-1451187580459-43490279c0fa', 'photo-1486406146926-c627a92ad1ab', 'photo-1556761175-b413da4baf72'] },
  ai: { name: 'ELLY AI', accent: '#a78bfa', tagline: 'A little more clarity, every day.', title: 'Let’s pick up where we left off.', subtitle: 'Your AI workspace is ready.', images: ['photo-1677442136019-21780ecad995', 'photo-1518770660439-4636190af475', 'photo-1519389950473-47ba0277781c'] },
  onboarding: { name: 'EL VERSE', accent: '#10b981', tagline: 'Find your place in the verse.', title: 'Your next chapter begins.', subtitle: 'Choose a path and start building your future.', images: ['photo-1521737711867-e3b97375f902', 'photo-1516321318423-f06f85e504b3', 'photo-1522071820081-009f0129c71c'] },
  automation: { name: 'AUTOMATION', accent: '#2dd4bf', tagline: 'Give good work room to flow.', title: 'Back to the control room.', subtitle: 'See your workflows move.', images: ['photo-1518770660439-4636190af475', 'photo-1451187580459-43490279c0fa', 'photo-1519389950473-47ba0277781c'] },
};

function getImage(id: string) { return `https://images.unsplash.com/${id}?auto=format&fit=crop&w=1400&q=85`; }

export function EcosystemNotFound({ brand = 'elcoders' }: { brand?: EcosystemBrand }) {
  const identity = brands[brand];
  const reduced = useReducedMotion();
  const [shift, setShift] = useState({ x: 0, y: 0 });
  useEffect(() => {
    if (reduced) return;
    const move = (event: PointerEvent) => setShift({ x: (event.clientX / innerWidth - .5) * -14, y: (event.clientY / innerHeight - .5) * -10 });
    addEventListener('pointermove', move, { passive: true });
    return () => removeEventListener('pointermove', move);
  }, [reduced]);
  return <main className="ev-not-found" style={{ '--ev-accent': identity.accent } as React.CSSProperties}>
    <motion.div className="ev-404-art" aria-hidden="true" animate={{ x: shift.x, y: shift.y }} transition={{ type: 'spring', stiffness: 45, damping: 20 }}>
      <div className="ev-404-sun"/><div className="ev-404-orbit ev-404-orbit-a"/><div className="ev-404-orbit ev-404-orbit-b"/>
      <div className="ev-404-number">404</div>
      <svg viewBox="0 0 1200 380" preserveAspectRatio="none"><path d="M0 185 130 75l80 92L340 40l95 130 105-95 120 126L800 59l95 134 122-86 183 109v164H0z"/><path d="m0 239 170-72 120 59 130-48 130 52 112-63 132 60 143-50 263 78v125H0z"/></svg>
      <div className="ev-404-dots">•••</div>
    </motion.div>
    <motion.section className="ev-404-copy" initial={reduced ? false : { opacity: 0, y: 18 }} animate={{ opacity: 1, y: 0 }} transition={{ duration: .65 }}>
      <div className="ev-404-brand"><i/>{identity.name}</div><h1>Looks like this<br/>page took a detour.</h1>
      <p>The address may have changed, or the page may have moved. Let’s get you back on track.</p>
      <Link href="/" className="ev-404-home">Return to {identity.name}<span>↗</span></Link>
    </motion.section>
    <div className="ev-404-foot">EL VERSE <span> / </span> {identity.tagline}</div>
  </main>;
}

export interface SplitFormProps {
  brand?: EcosystemBrand; title?: string; subtitle?: string; formTitle?: string;
  emailLabel?: string; passwordLabel?: string; rememberText?: string; forgotText?: string;
  buttonText?: string; images?: string[]; imageChangeInterval?: number;
  onSubmit?: (data: { email: string; password: string; remember: boolean }) => void;
  maxWidth?: string; height?: string; backgroundColor?: string; leftPanelBgColor?: string;
  leftPanelTextColor?: string; leftPanelSubtitleColor?: string; imageOpacity?: number;
  imageScale?: number; indicatorActiveColor?: string; indicatorInactiveColor?: string;
  formTitleColor?: string; labelColor?: string; inputBgColor?: string;
  inputFocusBgColor?: string; inputFocusRingColor?: string; buttonBgColor?: string;
  buttonTextColor?: string; className?: string; forgotHref?: string;
}

export function SplitForm({
  brand = 'elcoders', title, subtitle, formTitle = 'Log in to your account', emailLabel = 'Email',
  passwordLabel = 'Password', rememberText = 'Remember me', forgotText = 'Forgot?', buttonText = 'Sign In',
  images, imageChangeInterval = 3000, onSubmit, maxWidth = '56rem', height = '500px',
  backgroundColor = '#fff', leftPanelBgColor = '#000', leftPanelTextColor = '#fff',
  leftPanelSubtitleColor = '#d1d5db', imageOpacity = .6, imageScale = 1.1,
  indicatorActiveColor = '#fff', indicatorInactiveColor = 'rgba(255,255,255,.5)',
  formTitleColor = '#1f2937', labelColor = '#4b5563', inputBgColor = '#f9fafb',
  inputFocusBgColor = '#fff', inputFocusRingColor, buttonBgColor, buttonTextColor = '#fff',
  className = '', forgotHref = '/forgot-password',
}: SplitFormProps) {
  const identity = brands[brand];
  const slideshow = images?.length ? images : brand === 'elcoders' ? [
    'https://images.unsplash.com/photo-1618005182384-a83a8bd57fbe?q=80&w=1000&auto=format&fit=crop',
    'https://images.unsplash.com/photo-1506905925346-21bda4d32df4?q=80&w=1000&auto=format&fit=crop',
    'https://images.unsplash.com/photo-1519681393784-d120267933ba?q=80&w=1000&auto=format&fit=crop',
  ] : identity.images.map(getImage);
  const [imageIndex, setImageIndex] = useState(0);
  const [email, setEmail] = useState(''); const [password, setPassword] = useState(''); const [remember, setRemember] = useState(false);
  const [hover, setHover] = useState(false);
  useEffect(() => { if (slideshow.length < 2) return; const timer = setInterval(() => setImageIndex(i => (i + 1) % slideshow.length), imageChangeInterval); return () => clearInterval(timer); }, [slideshow.length, imageChangeInterval]);
  const submit = (event: React.FormEvent<HTMLFormElement>) => { event.preventDefault(); onSubmit?.({ email, password, remember }); };
  return <main className="ev-split-wrap" style={{ '--ev-accent': identity.accent } as React.CSSProperties}>
    <section className={`ev-split-card ${className}`} style={{ maxWidth, height, backgroundColor }}>
      <div className="ev-split-visual" style={{ backgroundColor: leftPanelBgColor, color: leftPanelTextColor }}>
        <img key={imageIndex} src={slideshow[imageIndex]} alt="Abstract" className="ev-split-photo" style={{ opacity: imageOpacity, transform: `scale(${hover ? imageScale : 1})` }} />
        <div className="ev-split-visual-copy"><span className="ev-split-brand">{identity.name}</span><h2>{title ?? (brand === 'elcoders' ? 'Welcome Back.' : identity.title)}</h2><p style={{ color: leftPanelSubtitleColor }}>{subtitle ?? (brand === 'elcoders' ? 'Design is intelligence made visible.' : identity.subtitle)}</p></div>
        <div className="ev-split-indicators">{slideshow.map((_, index) => <span key={index} style={{ backgroundColor: index === imageIndex ? indicatorActiveColor : indicatorInactiveColor }} />)}</div>
        <button className="ev-split-image-hover" type="button" aria-label="Preview background image" onMouseEnter={() => setHover(true)} onMouseLeave={() => setHover(false)} />
      </div>
      <div className="ev-split-form-pane">
        <div className="ev-split-form-inner"><span className="ev-split-mobile-brand">{identity.name}</span><h3 style={{ color: formTitleColor }}>{formTitle}</h3>
          <form onSubmit={submit}>
            <label className="ev-split-field"><span style={{ color: labelColor }}>{emailLabel}</span><input type="email" autoComplete="email" value={email} onChange={e => setEmail(e.target.value)} required style={{ backgroundColor: inputBgColor, '--ev-focus-color': inputFocusRingColor ?? identity.accent } as React.CSSProperties} /></label>
            <label className="ev-split-field"><span style={{ color: labelColor }}>{passwordLabel}</span><input type="password" autoComplete="current-password" value={password} onChange={e => setPassword(e.target.value)} required style={{ backgroundColor: inputBgColor, '--ev-focus-color': inputFocusRingColor ?? identity.accent } as React.CSSProperties} /></label>
            <div className="ev-split-options"><label><input type="checkbox" checked={remember} onChange={e => setRemember(e.target.checked)}/><span>{rememberText}</span></label><Link href={forgotHref}>{forgotText}</Link></div>
            <button className="ev-split-submit" type="submit" style={{ backgroundColor: buttonBgColor ?? (brand === 'elcoders' ? '#000000' : identity.accent), color: buttonTextColor }}>{buttonText}</button>
          </form>
        </div>
      </div>
    </section>
  </main>;
}
