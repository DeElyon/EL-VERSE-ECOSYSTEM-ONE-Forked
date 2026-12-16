'use client';

import { useCallback, useEffect, useState } from 'react';

type Application = { id: string; user_id: string; role: string; granted_at: string };
type ActionRequest = { id: string; arm?: string; requested_by: string; action: string; entity_type: string; entity_id: string; payload: { status?: string; title?: string; slug?: string; stack?: string; seniority?: string; employment_type?: string; openings?: number; location?: string }; reason: string; requested_at: string };
const api = (path: string) => `${process.env.NEXT_PUBLIC_API_URL || 'http://localhost:10000'}${path}`;

export default function ElcodersApprovals() {
  const [applications, setApplications] = useState<Application[]>([]);
  const [requests, setRequests] = useState<ActionRequest[]>([]);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [totp, setTotp] = useState('');
  const [reason, setReason] = useState('');

  const refresh = useCallback(async () => {
    try {
      const response = await fetch(api('/v1/president/elcoders/developer-applications'), { credentials: 'include' });
      if (!response.ok) throw new Error('Could not load pending developer applications.');
      setApplications(await response.json());
      const [requestResponse, hiringResponse] = await Promise.all([
        fetch(api('/v1/president/elcoders/action-requests'), { credentials: 'include' }),
        fetch(api('/v1/president/hiring/requests'), { credentials: 'include' }),
      ]);
      if (!requestResponse.ok || !hiringResponse.ok) throw new Error('Could not load pending arm authorization requests.');
      setRequests([...(await requestResponse.json()), ...(await hiringResponse.json())]);
    } catch (cause) { setError(cause instanceof Error ? cause.message : 'President service is unavailable.'); }
  }, []);

  useEffect(() => { void refresh(); }, [refresh]);
  useEffect(() => {
    const stream = new EventSource(api('/v1/president/events/stream'), { withCredentials: true });
    const onMutation = (event: Event) => {
      try {
        const row = JSON.parse((event as MessageEvent).data) as { arm?: string; table_name?: string };
        if (['elcoders','elaccess','elites','elspace','nexel'].includes(row.arm || '') && ['president_action_requests','elcoders_job_postings','ecosystem_job_postings','user_roles'].includes(row.table_name || '')) void refresh();
      } catch { /* Keep the last confirmed approval list. */ }
    };
    stream.addEventListener('mutation', onMutation);
    return () => stream.close();
  }, [refresh]);

  async function review(applicant: Application, decision: 'approve' | 'reject') {
    setBusy(`${applicant.user_id}:${decision}`); setError('');
    try {
      const response = await fetch(api(`/v1/president/elcoders/developer-applications/${applicant.user_id}/${decision}`), {
        method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email, password, totp, reason }),
      });
      const body = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(body.error || body.message || `Review failed (${response.status}).`);
      setPassword(''); setTotp(''); setReason(''); await refresh();
    } catch (cause) { setError(cause instanceof Error ? cause.message : 'Application review failed.'); }
    finally { setBusy(''); }
  }

  async function reviewRequest(request: ActionRequest, decision: 'approve' | 'reject') {
    setBusy(`${request.id}:${decision}`); setError('');
    try {
      const response = await fetch(api(`${request.arm && request.arm !== 'elcoders' ? '/v1/president/hiring/requests' : '/v1/president/elcoders/action-requests'}/${request.id}/${decision}`), {
        method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email, password, totp, reason }),
      });
      const body = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(body.error || body.message || `Authorization failed (${response.status}).`);
      setPassword(''); setTotp(''); setReason(''); await refresh();
    } catch (cause) { setError(cause instanceof Error ? cause.message : 'Authorization review failed.'); }
    finally { setBusy(''); }
  }

  return <section className="ph-panel" style={{ marginBottom: 20 }}>
    <div className="ph-panel-head"><strong>ELCODERS · President control</strong><span className="ph-mono">{applications.length + requests.length} pending</span></div>
    <p>Developer activation, lead changes and vacancy publishing across the arms require the President’s password, current authenticator code, and a decision reason.</p>
    {error && <p className="ph-error" role="alert">{error}</p>}
    {!applications.length && !requests.length ? <div className="ph-empty">No pending ELCODERS approvals.</div> : <>
      <div className="ph-field"><label htmlFor="elcoders-president-email">President email</label><input id="elcoders-president-email" type="email" autoComplete="username" value={email} onChange={(event) => setEmail(event.target.value)} /></div>
      <div className="ph-field"><label htmlFor="elcoders-president-password">Password reauthentication</label><input id="elcoders-president-password" type="password" autoComplete="current-password" value={password} onChange={(event) => setPassword(event.target.value)} /></div>
      <div className="ph-field"><label htmlFor="elcoders-president-totp">Current authenticator code</label><input id="elcoders-president-totp" inputMode="numeric" pattern="[0-9]{6}" maxLength={6} value={totp} onChange={(event) => setTotp(event.target.value)} /></div>
      <div className="ph-field"><label htmlFor="elcoders-president-reason">Decision reason</label><textarea id="elcoders-president-reason" minLength={5} maxLength={1000} value={reason} onChange={(event) => setReason(event.target.value)} /></div>
      <div className="ph-events">{applications.map((applicant) => <article className="ph-event" key={applicant.id}>
        <span className="ph-chip">{applicant.role.replaceAll('_', ' ')}</span><code>{applicant.user_id}</code><span>{new Date(applicant.granted_at).toLocaleString()}</span>
        <div style={{ display: 'flex', gap: 8 }}>
          <button className="ph-button" disabled={!!busy || !email || !password || !/^[0-9]{6}$/.test(totp) || reason.trim().length < 5} onClick={() => void review(applicant, 'approve')}>{busy === `${applicant.user_id}:approve` ? 'Approving…' : 'Approve'}</button>
          <button className="ph-refresh" disabled={!!busy || !email || !password || !/^[0-9]{6}$/.test(totp) || reason.trim().length < 5} onClick={() => void review(applicant, 'reject')}>{busy === `${applicant.user_id}:reject` ? 'Rejecting…' : 'Reject'}</button>
        </div>
      </article>)}{requests.map((request) => <article className="ph-event" key={request.id}>
        <span className="ph-chip">{(request.arm||'elcoders').toUpperCase()} · {request.action.replaceAll('.', ' ')}</span><code>{request.entity_type} · {request.entity_id}</code>
        <span>{request.payload.title ? `${request.payload.title} · ${request.payload.seniority || ''} ${request.payload.stack || ''} · ${request.payload.openings || 1} opening(s)` : `Requested stage: ${request.payload.status || '—'}`} · by {request.requested_by}</span>
        {request.payload.slug&&<span>/{request.payload.slug} · {request.payload.employment_type?.replaceAll('_',' ')} · {request.payload.location||'Remote'}</span>}
        <span>{request.reason}</span><span>{new Date(request.requested_at).toLocaleString()}</span>
        <div style={{ display: 'flex', gap: 8 }}>
          <button className="ph-button" disabled={!!busy || !email || !password || !/^[0-9]{6}$/.test(totp) || reason.trim().length < 5} onClick={() => void reviewRequest(request, 'approve')}>{busy === `${request.id}:approve` ? 'Approving…' : 'Approve'}</button>
          <button className="ph-refresh" disabled={!!busy || !email || !password || !/^[0-9]{6}$/.test(totp) || reason.trim().length < 5} onClick={() => void reviewRequest(request, 'reject')}>{busy === `${request.id}:reject` ? 'Rejecting…' : 'Reject'}</button>
        </div>
      </article>)}</div>
    </>}
  </section>;
}
