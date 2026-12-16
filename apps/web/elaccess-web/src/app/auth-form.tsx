'use client';

import Link from 'next/link';
import { FormEvent, useState } from 'react';

const base = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:10000';
type Kind = 'intern' | 'company';

export function AccessAuthForm({ mode }: { mode: 'register' | 'login' }) {
  const [kind, setKind] = useState<Kind>('intern');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError(''); setBusy(true);
    const form = new FormData(event.currentTarget);
    const email = String(form.get('email') || '');
    const password = String(form.get('password') || '');
    const fullName = String(form.get('full_name') || '');
    const metadata: Record<string, unknown> = kind === 'intern' ? {
      date_of_birth: form.get('date_of_birth'), country: form.get('country'), timezone: form.get('timezone'),
      institution: form.get('institution'), degree_field: form.get('degree_field'), year_of_study: form.get('year_of_study'),
      skills: String(form.get('skills') || '').split(',').map(v => v.trim()).filter(Boolean),
    } : {
      company_name: form.get('company_name'), industry: form.get('industry'), company_size: form.get('company_size'),
      website: form.get('website'), country: form.get('country'), contact_name: fullName,
    };
    const payload = mode === 'register' ? { email, password, full_name: fullName, role: kind, metadata, terms_accepted: form.get('terms') === 'on' } : { email, password };
    try {
      const response = await fetch(`${base}/v1/elaccess/auth/${mode}`, { method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload) });
      const text = await response.text();
      let result: Record<string, string> = {};
      try { result = JSON.parse(text); } catch { /* Upstream Go errors are plain text. */ }
      if (!response.ok) throw new Error(result.message || result.error || text || 'We could not complete that request.');
      if (result.redirect) { window.location.assign(result.redirect); return; }
      if (mode === 'register') { window.location.assign('/verify-email'); return; }
      throw new Error('The service returned an unexpected response.');
    } catch (e) { setError(e instanceof Error ? e.message : 'Something went wrong. Try again.'); setBusy(false); }
  }

  return <main data-arm="elaccess" className="ea-auth-page"><div className="ea-auth-panel">
    <Link className="ea-brand" href="/"><img src="/assets/elaccess-logo.jpeg" alt=""/><span>EL <b>ACCESS</b><small>EARLY CAREER TECH</small></span></Link>
    <Link className="ea-back" href="/">← Back to EL ACCESS</Link>
    <p className="ea-eyebrow"><span/>{mode === 'register' ? 'Start your journey' : 'Welcome back'}</p>
    <h1>{mode === 'register' ? 'Create your account.' : 'Sign in to continue.'}</h1>
    <p className="ea-auth-intro">{mode === 'register' ? 'One account for your internship search or hiring team.' : 'Use the account you registered for on EL ACCESS.'}</p>
    {mode === 'register' && <div className="ea-role-switch" role="group" aria-label="Account type"><button type="button" aria-pressed={kind==='intern'} onClick={()=>setKind('intern')}>I’m looking for an internship</button><button type="button" aria-pressed={kind==='company'} onClick={()=>setKind('company')}>I’m hiring interns</button></div>}
    <form className="ea-auth-form" onSubmit={submit}>
      {mode === 'register' && <label>Full name<input name="full_name" autoComplete="name" required /></label>}
      <label>Email address<input name="email" type="email" autoComplete="email" required /></label>
      <label>Password<input name="password" type="password" autoComplete={mode==='login'?'current-password':'new-password'} minLength={8} required />{mode==='register'&&<small>At least 8 characters, with upper and lower case, a number and a symbol.</small>}</label>
      {mode==='register' && kind==='intern' && <>
        <label>Date of birth<input name="date_of_birth" type="date" required /></label>
        <div className="ea-auth-row"><label>Country<input name="country" defaultValue="Nigeria" required /></label><label>Timezone<input name="timezone" defaultValue="Africa/Lagos" required /></label></div>
        <label>University or institution<input name="institution" placeholder="Optional if not enrolled" /></label>
        <div className="ea-auth-row"><label>Degree field<select name="degree_field" defaultValue="Computer Science"><option>Computer Science</option><option>Software Engineering</option><option>Electrical Engineering</option><option>Mechanical Engineering</option><option>Other</option><option>Not enrolled</option></select></label><label>Year of study<select name="year_of_study" defaultValue="Not enrolled"><option>100</option><option>200</option><option>300</option><option>400</option><option>500</option><option>Graduated</option><option>Not enrolled</option></select></label></div>
        <label>Tech stacks, comma separated<input name="skills" placeholder="Frontend, AI/ML, DevOps" required /></label>
        <p className="ea-upload-note">After you verify your email, sign in to upload your documents securely. Applications stay locked until the review team verifies them.</p>
      </>}
      {mode==='register' && kind==='company' && <>
        <label>Company name<input name="company_name" required /></label><label>Industry<input name="industry" required /></label>
        <div className="ea-auth-row"><label>Company size<select name="company_size" defaultValue="1–10"><option>1–10</option><option>11–50</option><option>51–200</option><option>201–1000</option><option>1000+</option></select></label><label>Country<input name="country" defaultValue="Nigeria" required /></label></div>
        <label>Company website<input name="website" type="url" placeholder="https://…" /></label>
        <p className="ea-upload-note">After you verify your email, sign in to upload your business registration document securely.</p>
      </>}
      {mode==='register' && <label className="ea-terms"><input type="checkbox" name="terms" required/><span>I agree to the EL ACCESS terms and privacy policy.</span></label>}
      {error && <p className="ea-form-error" role="alert">{error}</p>}
      <button className="ea-button ea-auth-submit" disabled={busy}>{busy?'Please wait…':mode==='register'?'Create account':'Sign in'} <span aria-hidden="true">↗</span></button>
    </form>
    <p className="ea-auth-switch">{mode==='register'?'Already registered?':'New to EL ACCESS?'} <Link href={mode==='register'?'/login':'/register'}>{mode==='register'?'Log in':'Create an account'}</Link></p>
    <p className="ea-auth-foot">Registration is separate from other EL VERSE arms.</p>
  </div></main>;
}
