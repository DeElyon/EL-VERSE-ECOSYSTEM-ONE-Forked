'use client';

import { FormEvent, useState } from 'react';

const api = process.env.NEXT_PUBLIC_API_URL || 'https://api.elcoders.elverse.com';

export default function LeadForm({ source }: { source: 'consultation' | 'careers' | 'contact' }) {
  const [error, setError] = useState('');
  const [success, setSuccess] = useState(false);
  const [busy, setBusy] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setBusy(true); setError('');
    const form = event.currentTarget;
    const values = new FormData(form);
    try {
      const response = await fetch(`${api}/v1/elcoders/leads/${source}`, {
        method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          full_name: values.get('full_name'), email: values.get('email'), company: values.get('company'),
          phone: values.get('phone'), description: values.get('description'), budget_range: values.get('budget_range'),
        }),
      });
      const result = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(result.error || 'Could not send your request. Please try again.');
      form.reset(); setSuccess(true);
    } catch (cause) { setError(cause instanceof Error ? cause.message : 'Could not send your request.'); }
    finally { setBusy(false); }
  }

  if (success) return <div className="dash-block" role="status"><h2>Request received</h2><p>Thank you. The EL CODERS team will follow up using the email you provided.</p><button className="button secondary" onClick={() => setSuccess(false)}>Send another request</button></div>;

  return <form className="auth-card" onSubmit={submit}>
    <div className="form-grid">
      <label className="field">Full name<input name="full_name" autoComplete="name" required maxLength={160} /></label>
      <label className="field">Email<input name="email" type="email" autoComplete="email" required maxLength={320} /></label>
      <label className="field">Company<input name="company" autoComplete="organization" maxLength={160} /></label>
      <label className="field">Phone<input name="phone" type="tel" autoComplete="tel" maxLength={40} /></label>
      <label className="field full">Project description<textarea name="description" minLength={10} maxLength={10000} rows={5} required /></label>
      <label className="field">Budget range<select name="budget_range"><option value="">Not sure yet</option><option>Under $1K</option><option>$1K–$5K</option><option>$5K–$20K</option><option>$20K+</option></select></label>
    </div>
    {error && <p className="auth-error" role="alert">{error}</p>}
    <button className="button" disabled={busy} style={{ marginTop: 14 }}>{busy ? 'Sending…' : 'Request a call'}</button>
  </form>;
}
