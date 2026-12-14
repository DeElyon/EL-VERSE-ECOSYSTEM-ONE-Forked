'use client';

import { useCallback, useEffect, useState } from 'react';

type Project = { id: string; title: string; status: string; deadline?: string; budget?: number; currency?: string };
type Entry = { id: string; project_id: string; started_at: string; ended_at?: string; duration_secs?: number; status: string };
type Dashboard = { projects: Project[]; time_entries: Entry[]; wallet?: { available: number; pending_payout: number; lifetime_earned: number } };
type Earnings = { wallet: { available: number; pending_payout: number; lifetime_earned: number }[]; payouts: { id: string; amount: number; currency: string; status: string; requested_at: string }[] };
const api = process.env.NEXT_PUBLIC_API_URL || 'https://api.elcoders.elverse.com';

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${api}${path}`, { ...init, credentials: 'include', headers: { 'Content-Type': 'application/json', ...init?.headers } });
  const body = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(body.error || body.message || `Request failed (${response.status})`);
  return body as T;
}

function money(amount = 0, currency = 'NGN') { return new Intl.NumberFormat(undefined, { style: 'currency', currency, maximumFractionDigits: 0 }).format(Number(amount) || 0); }
function duration(seconds = 0) { const hours = Math.floor(seconds / 3600); const mins = Math.floor((seconds % 3600) / 60); return `${hours}h ${mins}m`; }

export default function DeveloperWorkspace() {
  const [dashboard, setDashboard] = useState<Dashboard | null>(null);
  const [earnings, setEarnings] = useState<Earnings | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);

  const refresh = useCallback(async () => {
    try {
      setError('');
      const [workspace, payoutData] = await Promise.all([
        request<Dashboard>('/v1/elcoders/developer/dashboard'),
        request<Earnings>('/v1/elcoders/developer/earnings'),
      ]);
      setDashboard(workspace);
      setEarnings(payoutData);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Could not load your developer workspace.');
    } finally { setLoading(false); }
  }, []);

  useEffect(() => { void refresh(); }, [refresh]);
  useEffect(() => {
    const events = new EventSource(`${api}/v1/elcoders/developer/events`, { withCredentials: true });
    events.addEventListener('mutation', () => { void refresh(); });
    events.onerror = () => undefined;
    return () => events.close();
  }, [refresh]);

  async function action(path: string, body?: object) {
    setBusy(true); setError('');
    try { await request(path, { method: 'POST', body: body ? JSON.stringify(body) : undefined }); await refresh(); }
    catch (cause) { setError(cause instanceof Error ? cause.message : 'That action could not be completed.'); }
    finally { setBusy(false); }
  }

  const projects = dashboard?.projects ?? [];
  const entries = dashboard?.time_entries ?? [];
  const running = entries.find((entry) => entry.status === 'running');
  const weekSeconds = entries.reduce((sum, entry) => sum + (entry.duration_secs || 0), 0);
  const wallet = earnings?.wallet?.[0] ?? dashboard?.wallet;
  async function signOut() {
    await fetch(`${api}/v1/elcoders/auth/logout`, { method: 'POST', credentials: 'include' }).catch(() => undefined);
    window.location.href = 'https://elcoders.elverse.com/login';
  }

  return (
    <main className="portal-shell" style={{ display: 'block', maxWidth: 1200 }}>
      <header className="topbar">
        <div className="topbar-title"><small>EL CODERS · DEVELOPER WORKSPACE</small><strong>Build with your team</strong></div>
        <nav aria-label="Workspace navigation" className="nav" style={{ flexDirection: 'row', margin: 0 }}>
          <a className="nav-item active" href="#projects">Projects</a><a className="nav-item" href="#time">Time</a><a className="nav-item" href="#earnings">Earnings</a>
          <button className="nav-item" type="button" onClick={() => void signOut()}>Sign out</button>
        </nav>
      </header>
      <section className="hero" style={{ marginTop: 24 }}>
        <div className="panel hero-copy"><span className="eyebrow">Developer workspace</span><h1>See the work. Ship the next step.</h1><p>Your assigned projects, time entries, and earnings are connected to the EL CODERS delivery workspace.</p></div>
        <div className="panel hero-summary"><div><h3>Timer</h3><div className="stack-value">{running ? 'Running' : 'Stopped'}</div><div className="stack-meta">{running ? `Started ${new Date(running.started_at).toLocaleTimeString()}` : 'Choose an assigned project to start'}</div></div></div>
      </section>
      {error && <div className="panel" role="alert" style={{ marginTop: 20 }}><p>{error}</p>{error.includes('401') || error.toLowerCase().includes('account') ? <a className="primary-button" href="https://elcoders.elverse.com/login">Sign in to EL CODERS</a> : null}<button className="action-button" onClick={() => void refresh()}>Try again</button></div>}
      <section className="stats-grid" aria-label="Developer metrics" style={{ marginTop: 24 }}>
        <div className="panel stat-card"><small>Assigned projects</small><div className="stat-value">{loading ? '—' : projects.length}</div><div className="stat-change">Active EL CODERS work</div></div>
        <div className="panel stat-card"><small>Time tracked</small><div className="stat-value">{loading ? '—' : duration(weekSeconds)}</div><div className="stat-change">Across recent entries</div></div>
        <div className="panel stat-card"><small>Available earnings</small><div className="stat-value">{loading ? '—' : money(wallet?.available)}</div><div className="stat-change">{money(wallet?.pending_payout)} pending payout</div></div>
      </section>
      <section id="projects" className="panel section-panel" style={{ marginTop: 24 }}>
        <div className="panel-header"><h2>Assigned projects</h2><span className="tag">{projects.length} total</span></div>
        {loading ? <p>Loading your projects…</p> : projects.length ? <div className="deliverables-list">{projects.map((project) => (
          <article className="deliverable-item" key={project.id}>
            <div className="deliverable-main"><div className="deliverable-icon">{project.title.slice(0, 1).toUpperCase()}</div><div><strong>{project.title}</strong><span>Due {project.deadline || 'to be scheduled'} · {money(project.budget, project.currency)}</span></div></div>
            <div style={{ display: 'flex', gap: 10, alignItems: 'center' }}><span className={`status-badge ${project.status}`}>{project.status.replaceAll('_', ' ')}</span><a href={`https://elcoders.elverse.com/developer/projects/${project.id}`}>Open workspace →</a></div>
          </article>
        ))}</div> : !error && <p className="muted">No projects have been assigned yet.</p>}
      </section>
      <section id="time" className="content-grid" style={{ marginTop: 24 }}>
        <div className="panel section-panel"><div className="panel-header"><h2>Time tracker</h2><span className="tag">{running ? 'Timer active' : 'Ready'}</span></div>
          {running ? <button className="primary-button" disabled={busy} onClick={() => void action(`/v1/elcoders/developer/time-entries/${running.id}/stop`)}>{busy ? 'Saving…' : 'Stop timer'}</button> : <div className="timeline-list">{projects.map((project) => <div className="timeline-item" key={project.id}><div className="timeline-copy"><strong>{project.title}</strong><span>{project.status.replaceAll('_', ' ')}</span></div><button className="action-button" disabled={busy || project.status !== 'in_progress'} onClick={() => void action('/v1/elcoders/developer/time-entries/start', { projectId: project.id })}>Start timer</button></div>)}</div>}
        </div>
        <div className="panel section-panel"><div className="panel-header"><h2>Recent time</h2><span className="tag">{entries.length} entries</span></div>{entries.slice(0, 6).map((entry) => <div className="timeline-item" key={entry.id}><span className={`timeline-dot ${entry.status === 'completed' ? 'success' : ''}`} /><div className="timeline-copy"><strong>{duration(entry.duration_secs)}</strong><span>{new Date(entry.started_at).toLocaleString()}</span></div><span className={`status-badge ${entry.status}`}>{entry.status}</span></div>)}</div>
      </section>
      <section id="earnings" className="panel section-panel" style={{ marginTop: 24 }}><div className="panel-header"><h2>Payout history</h2><span className="tag">{earnings?.payouts.length ?? 0} payouts</span></div>{earnings?.payouts.length ? earnings.payouts.map((payout) => <div className="timeline-item" key={payout.id}><span className="timeline-dot"/><div className="timeline-copy"><strong>{money(payout.amount, payout.currency)}</strong><span>{new Date(payout.requested_at).toLocaleDateString()}</span></div><span className={`status-badge ${payout.status}`}>{payout.status}</span></div>) : <p className="muted">Payout requests and transfers will appear here.</p>}</section>
      <footer style={{ padding: '28px 4px', color: 'var(--muted)' }}>EL CODERS · Developer access · <a href="https://elcoders.elverse.com">Main site</a></footer>
    </main>
  );
}
