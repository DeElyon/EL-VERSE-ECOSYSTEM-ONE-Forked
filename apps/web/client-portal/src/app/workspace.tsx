'use client';

import { useCallback, useEffect, useState } from 'react';

type Project = { id: string; title: string; status: string; budget: number; currency: string; deadline?: string };
type Invoice = { id: string; project_id: string; amount: number; currency: string; status: string; due_date?: string };
type Snapshot = { projects: Project[]; invoices: Invoice[] };
const api = process.env.NEXT_PUBLIC_API_URL || 'https://api.elcoders.elverse.com';

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${api}${path}`, {
    ...init,
    credentials: 'include',
    headers: { 'Content-Type': 'application/json', ...init?.headers },
  });
  const body = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(body.error || body.message || `Request failed (${response.status})`);
  return body as T;
}

function money(amount: number, currency = 'NGN') {
  return new Intl.NumberFormat(undefined, { style: 'currency', currency, maximumFractionDigits: 0 }).format(amount || 0);
}

export default function ClientWorkspace() {
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);

  const refresh = useCallback(async () => {
    try {
      setError('');
      setSnapshot(await request<Snapshot>('/v1/elcoders/client/dashboard'));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Could not load your ELCODERS workspace.');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void refresh(); }, [refresh]);
  useEffect(() => {
    const events = new EventSource(`${api}/v1/elcoders/client/events`, { withCredentials: true });
    events.addEventListener('mutation', () => { void refresh(); });
    events.onerror = () => undefined;
    return () => events.close();
  }, [refresh]);

  const projects = snapshot?.projects ?? [];
  const invoices = snapshot?.invoices ?? [];
  const active = projects.filter((project) => ['scoping', 'in_progress', 'review'].includes(project.status)).length;
  const pending = invoices.filter((invoice) => invoice.status === 'pending').length;
  async function signOut() {
    await fetch(`${api}/v1/elcoders/auth/logout`, { method: 'POST', credentials: 'include' }).catch(() => undefined);
    window.location.href = 'https://elcoders.elverse.com/login';
  }

  return (
    <main className="portal-shell" style={{ display: 'block', maxWidth: 1200 }}>
      <header className="topbar">
        <div className="topbar-title"><small>EL CODERS · CLIENT PORTAL</small><strong>Your projects, in one place</strong></div>
        <nav aria-label="Workspace navigation" className="nav" style={{ flexDirection: 'row', margin: 0 }}>
          <a className="nav-item active" href="#projects">Projects</a><a className="nav-item" href="#invoices">Invoices</a>
          <a className="nav-item" href="https://elcoders.elverse.com/client/support">Support</a>
          <button className="nav-item" type="button" onClick={() => void signOut()}>Sign out</button>
        </nav>
      </header>
      <section className="hero" style={{ marginTop: 24 }}>
        <div className="panel hero-copy"><span className="eyebrow">Client workspace</span><h1>Delivery, without the guesswork.</h1><p>Follow project progress, review deliverables, and keep invoices close. Changes appear as your team makes them.</p></div>
        <div className="panel hero-summary"><div><h3>Active projects</h3><div className="stack-value">{loading ? '—' : active}</div><div className="stack-meta">{pending} invoice{pending === 1 ? '' : 's'} awaiting payment</div></div></div>
      </section>
      {error && <div className="panel" role="alert" style={{ marginTop: 20 }}><p>{error}</p><a className="primary-button" href="https://elcoders.elverse.com/login">Sign in to EL CODERS</a><button className="action-button" onClick={() => void refresh()}>Try again</button></div>}
      <section id="projects" className="panel section-panel" style={{ marginTop: 24 }}>
        <div className="panel-header"><h2>Your projects</h2><span className="tag">{projects.length} total</span></div>
        {loading ? <p>Loading your projects…</p> : projects.length ? <div className="deliverables-list">{projects.map((project) => (
          <article className="deliverable-item" key={project.id}>
            <div className="deliverable-main"><div className="deliverable-icon">{project.title.slice(0, 1).toUpperCase()}</div><div><strong>{project.title}</strong><span>Due {project.deadline || 'to be scheduled'} · {money(project.budget, project.currency)}</span></div></div>
            <span className={`status-badge ${project.status}`}>{project.status.replaceAll('_', ' ')}</span>
          </article>
        ))}</div> : !error && <p className="muted">No projects yet. Book a consultation to plan your first milestone.</p>}
        <p><a href="https://elcoders.elverse.com/client/projects">Open project details and deliverable reviews →</a></p>
      </section>
      <section id="invoices" className="panel section-panel" style={{ marginTop: 24 }}>
        <div className="panel-header"><h2>Invoices</h2><span className="tag">{pending} pending</span></div>
        {invoices.length ? <div className="timeline-list">{invoices.map((invoice) => <div className="timeline-item" key={invoice.id}>
          <span className={`timeline-dot ${invoice.status === 'paid' ? 'success' : ''}`} />
          <div className="timeline-copy"><strong>{money(invoice.amount, invoice.currency)}</strong><span>Due {invoice.due_date || 'on receipt'}</span></div>
          <span className={`status-badge ${invoice.status}`}>{invoice.status}</span>
        </div>)}</div> : !loading && <p className="muted">Invoices will appear here when issued.</p>}
      </section>
      <footer style={{ padding: '28px 4px', color: 'var(--muted)' }}>EL CODERS · Secure client access · <a href="https://elcoders.elverse.com">Main site</a></footer>
    </main>
  );
}
