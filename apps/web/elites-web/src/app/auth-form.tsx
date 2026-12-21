'use client';

import Link from 'next/link';
import { FormEvent, useEffect, useState } from 'react';

const base = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:10000';

export function ElitesAuthForm({ mode, registrationRole = 'learner' }: { mode: 'register' | 'login'; registrationRole?: 'learner' | 'tutor' }) {
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  useEffect(() => { const code = new URLSearchParams(window.location.search).get('coupon'); if (code && /^[A-Z0-9-]{6,32}$/i.test(code)) localStorage.setItem('elites_coupon', code); }, []);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError(''); setBusy(true);
    const form = event.currentTarget;
    const values = new FormData(form);
    const email = String(values.get('email') || '');
    const password = String(values.get('password') || '');
    const payload = mode === 'register'
      ? { email, password, full_name: values.get('full_name'), role: registrationRole, terms_accepted: values.get('terms') === 'on', metadata: { primary_stack: values.get('primary_stack'), experience_level: values.get('experience_level'), country: values.get('country'), timezone: values.get('timezone'), preferred_language: values.get('preferred_language'), teaching_pitch: values.get('teaching_pitch') } }
      : { email, password, role: values.get('role') };
    try {
      const response = await fetch(`${base}/v1/elites/auth/${mode}`, { method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload) });
      const text = await response.text(); let result: { message?: string; redirect?: string } = {}; try { result = JSON.parse(text); } catch { /* Use the service response text below. */ }
      if (!response.ok) throw new Error(result.message || text || 'We could not complete that request.');
      if (result.redirect) { const next = new URLSearchParams(window.location.search).get('next'); const destination = next && next.startsWith('/') && !next.startsWith('//') ? next : result.redirect; window.location.assign(destination); return; }
      if (mode === 'register') { window.location.assign('/verify-email'); return; }
      throw new Error('The service returned an unexpected response.');
    } catch (cause) { setError(cause instanceof Error ? cause.message : 'Something went wrong.'); setBusy(false); }
  }

  return <main data-arm="elites" className={`el-auth-page el-auth-${mode}-${registrationRole}`}><section className="el-auth-card">
    <Link className="el-auth-brand" href="/"><img src="/assets/elites-logo.jpeg" alt=""/><span>ELITES<small>LEARN WITH PURPOSE</small></span></Link>
    <Link className="el-auth-back" href="/">← Back to ELITES</Link>
    <p className="el-auth-eyebrow">{mode === 'register' ? registrationRole === 'tutor' ? 'Teach with ELITES' : 'A strong start' : 'One sign-in · Every ELITES role'}</p>
    <h1>{mode === 'register' ? registrationRole === 'tutor' ? 'Apply to teach.' : 'Start your learning path.' : 'Sign in to ELITES.'}</h1>
    <p className="el-auth-copy">{mode === 'register' ? registrationRole === 'tutor' ? 'Submit a tutor application for review. Tutor access is granted after eligibility and profile approval.' : 'Create your learner account. Your progress and rank stay on ELITES.' : 'Choose your ELITES role and sign in. Access is checked against your approved account roles.'}</p>
    <form className="el-auth-form" onSubmit={submit}>
      {mode === 'register' && <label>Full name<input name="full_name" autoComplete="name" required/></label>}
      {mode === 'login' && <label>Sign in as<select name="role" defaultValue="learner"><option value="learner">Learner</option><option value="tutor">Tutor</option><option value="md_elites">ELITES Admin / MD</option></select><small>Your selection only opens a role already assigned to your account.</small></label>}
      <label>Email address<input type="email" name="email" autoComplete="email" required/></label>
      <label>Password<input type="password" name="password" minLength={8} autoComplete={mode === 'login' ? 'current-password' : 'new-password'} required/>{mode === 'register' && <small>8+ characters with upper and lower case, a number and a symbol.</small>}</label>
      {mode === 'register' && <>
        <label>{registrationRole === 'tutor' ? 'Teaching stack' : 'Primary interest'}<select name="primary_stack" defaultValue="Frontend"><option>Frontend</option><option>Backend</option><option>Full Stack</option><option>Mobile</option><option>AI/ML</option><option>DevOps</option><option>Design</option></select></label>
        {registrationRole === 'learner' ? <label>Experience level<select name="experience_level" defaultValue="Complete beginner"><option>Complete beginner</option><option>Some experience</option><option>Intermediate</option></select></label> : <label>Teaching statement<textarea name="teaching_pitch" rows={6} minLength={300} maxLength={3000} required placeholder="Share your experience, teaching approach, and how you help learners build practical skills. At least 300 characters."/><small>At least 300 characters. Tutor applications are reviewed before access is granted.</small></label>}
        <div className="el-auth-row"><label>Country<input name="country" defaultValue="Nigeria" required/></label><label>Timezone<input name="timezone" defaultValue="Africa/Lagos" required/></label></div>
        <label>Preferred language<select name="preferred_language" defaultValue="English"><option>English</option><option>French</option><option>Yoruba</option><option>Igbo</option><option>Hausa</option><option>Pidgin</option></select></label>
        <label className="el-auth-terms"><input type="checkbox" name="terms" required/><span>I agree to the ELITES terms and privacy policy.</span></label>
      </>}
      {error && <p className="el-auth-error" role="alert">{error}</p>}
      <button className="el-auth-submit" disabled={busy}>{busy ? 'Please wait…' : mode === 'register' ? registrationRole === 'tutor' ? 'Submit tutor application' : 'Create learner account' : 'Sign in'} <span>↗</span></button>
    </form>
    {mode === 'register' && <div className="el-auth-role-switch"><Link className={registrationRole === 'learner' ? 'selected' : ''} href="/register">Learner registration</Link><Link className={registrationRole === 'tutor' ? 'selected' : ''} href="/register/tutor">Tutor registration</Link></div>}
    <p className="el-auth-switch">{mode === 'register' ? 'Already have an ELITES account?' : 'New to ELITES?'} <Link href={mode === 'register' ? '/login' : '/register'}>{mode === 'register' ? 'Sign in' : 'Create learner account'}</Link>{mode === 'login' && <> · <Link href="/register/tutor">Apply as a tutor</Link></>}</p>
    <p className="el-auth-note">ELITES registration is separate from other EL VERSE services.</p>
  </section></main>;
}
