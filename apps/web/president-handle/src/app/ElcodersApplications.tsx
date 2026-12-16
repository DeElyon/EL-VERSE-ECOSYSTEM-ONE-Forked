'use client';

import { useCallback, useEffect, useMemo, useState } from 'react';

type Application = {
  id: string; job_posting_id: string; full_name: string; primary_stack: string;
  seniority_claimed: string; stage: string; overall_score: number | null;
  assigned_reviewer_id: string | null; created_at: string; updated_at: string;
};
type Detail = { application: Application & { email?: string; phone?: string; country?: string; city?: string; years_experience?: number; github_url?: string; portfolio_url?: string; linkedin_url?: string; resume_url?: string; resume_text?: string; screening_score?: number; technical_score?: number; culture_fit_score?: number }; stages: { id: string; from_stage?: string; to_stage: string; changed_at: string; notes: string }[]; interviews: { id: string; interview_type: string; scheduled_at: string; duration_min: number; meeting_url?: string; status: string }[] };
const stages = ['applied','screening','initial_interview','technical_assessment','final_interview','offer','hired','offer_declined','rejected','withdrawn'];
const api = (path: string) => `${process.env.NEXT_PUBLIC_API_URL || 'http://localhost:10000'}${path}`;

export default function ElcodersApplications() {
  const [rows, setRows] = useState<Application[]>([]);
  const [detail, setDetail] = useState<Detail | null>(null);
  const [selectedId, setSelectedId] = useState('');
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState('all');
  const [reason, setReason] = useState('');
  const [targetStage, setTargetStage] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [interviewType, setInterviewType] = useState('initial');
  const [scheduledAt, setScheduledAt] = useState('');
  const [meetingURL, setMeetingURL] = useState('');
  const [emailStatus, setEmailStatus] = useState('');
  const [duration, setDuration] = useState(45);
  const selected = rows.find(row => row.id === selectedId);

  const refresh = useCallback(async () => {
    try {
      const response = await fetch(api('/v1/president/applications'), { credentials: 'include', cache: 'no-store' });
      if (!response.ok) throw new Error(response.status === 503 ? 'Apply the EL CODERS recruitment migration to enable the hiring feed.' : 'Could not load the recruitment pipeline.');
      const data = await response.json();
      setRows(Array.isArray(data) ? data : []);
      setError('');
    } catch (cause) { setError(cause instanceof Error ? cause.message : 'Recruitment data is unavailable.'); }
  }, []);

  useEffect(() => {
    void refresh();
    const stream = new EventSource(api('/v1/president/events/stream'), { withCredentials: true });
    const onMutation = (event: Event) => {
      try {
        const row = JSON.parse((event as MessageEvent).data) as { arm?: string; table_name?: string; table?: string };
        if (row.arm === 'elcoders' && ['elcoders_job_applications','elcoders_job_interviews'].includes(row.table_name || row.table || '')) void refresh();
      } catch { /* Ignore malformed events and retain the last confirmed snapshot. */ }
    };
    stream.addEventListener('mutation', onMutation);
    stream.onerror = () => setError('Live pipeline updates are disconnected. The current snapshot remains available.');
    return () => stream.close();
  }, [refresh]);

  useEffect(() => {
    if (!selectedId) { setDetail(null); return; }
    let alive = true;
    void fetch(api(`/v1/president/applications/${selectedId}`), { credentials: 'include', cache: 'no-store' })
      .then(async response => { if (!response.ok) throw new Error('Could not load applicant details.'); return response.json(); })
      .then(value => { if (alive) setDetail(value as Detail); })
      .catch(cause => { if (alive) setError(cause instanceof Error ? cause.message : 'Applicant details are unavailable.'); });
    return () => { alive = false; };
  }, [selectedId]);

  const filtered = useMemo(() => rows.filter(row =>
    (filter === 'all' || row.stage === filter) &&
    `${row.full_name} ${row.primary_stack} ${row.seniority_claimed}`.toLowerCase().includes(query.toLowerCase())), [rows, filter, query]);
  const counts = useMemo(() => stages.reduce<Record<string, number>>((acc, stage) => { acc[stage] = rows.filter(row => row.stage === stage).length; return acc; }, {}), [rows]);

  async function move(stage: string) {
    if (!selected) return;
    setBusy(true); setError('');
    try {
      const response = await fetch(api(`/v1/president/applications/${selected.id}/stage`), {
        method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ stage, reason }),
      });
      const body = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(body.error || body.message || 'Stage override failed.');
      setReason(''); setTargetStage(''); await refresh();
      const updated = await fetch(api(`/v1/president/applications/${selected.id}`), { credentials: 'include', cache: 'no-store' });
      if (updated.ok) setDetail(await updated.json() as Detail);
    } catch (cause) { setError(cause instanceof Error ? cause.message : 'Stage override failed.'); }
    finally { setBusy(false); }
  }

  async function scheduleInterview(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!selected) return;
    setBusy(true); setError('');
    try {
      const response = await fetch(api(`/v1/president/applications/${selected.id}/interviews`), {
        method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ interview_type: interviewType, scheduled_at: new Date(scheduledAt).toISOString(), duration_min: duration, meeting_url: meetingURL }),
      });
      const body = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(body.error || body.message || 'Interview could not be scheduled.');
      setEmailStatus(body.email_status === 'sent' ? 'Interview email sent.' : 'Interview saved. Configure RESEND_API_KEY and ELCODERS_EMAIL_FROM to send the applicant email.');
      setScheduledAt(''); setMeetingURL(''); await refresh();
      const updated = await fetch(api(`/v1/president/applications/${selected.id}`), { credentials: 'include', cache: 'no-store' });
      if (updated.ok) setDetail(await updated.json() as Detail);
    } catch (cause) { setError(cause instanceof Error ? cause.message : 'Interview could not be scheduled.'); }
    finally { setBusy(false); }
  }

  return <section className="ph-panel ph-recruitment">
    <div className="ph-panel-head"><strong>EL CODERS · Recruitment pipeline</strong><span className="ph-mono">{rows.length} records · live</span></div>
    {error && <div className="ph-error-banner" role="alert">{error}</div>}
    <div className="ph-pipeline-tools"><input aria-label="Search applicants" placeholder="Search name, stack, or seniority" value={query} onChange={event => setQuery(event.target.value)} />
      <select aria-label="Filter by stage" value={filter} onChange={event => setFilter(event.target.value)}><option value="all">All stages</option>{stages.map(stage => <option key={stage} value={stage}>{stage.replaceAll('_',' ')}</option>)}</select>
      <button className="ph-refresh" type="button" onClick={() => void refresh()}>Refresh</button></div>
    <div className="ph-stage-counts">{stages.slice(0,6).map(stage => <button type="button" key={stage} className={filter===stage?'selected':''} onClick={() => setFilter(filter===stage?'all':stage)}><span>{stage.replaceAll('_',' ')}</span><b>{counts[stage] || 0}</b></button>)}</div>
    <div className="ph-recruitment-grid"><div className="ph-applicant-list" aria-label="Applicants">
      {filtered.length ? filtered.map(row => <button className={`ph-applicant ${selectedId===row.id?'selected':''}`} key={row.id} onClick={() => setSelectedId(row.id)}>
        <strong>{row.full_name}</strong><span>{row.seniority_claimed} · {row.primary_stack}</span><small>{row.stage.replaceAll('_',' ')} · {row.overall_score == null ? 'Not scored' : `Score ${row.overall_score}`} · {new Date(row.created_at).toLocaleDateString()}</small>
      </button>) : <p className="ph-empty">No applicants match this view.</p>}
    </div>{selected ? <article className="ph-applicant-detail">
      <div className="ph-detail-head"><div><h2>{selected.full_name}</h2><p>{selected.seniority_claimed} · {selected.primary_stack} · Applied {new Date(selected.created_at).toLocaleString()}</p></div><span className="ph-chip">{selected.stage.replaceAll('_',' ')}</span></div>
      <p className="ph-mono">Application {selected.id}</p>
      {detail && <><div className="ph-candidate-facts"><div><span>Email</span><a href={`mailto:${detail.application.email}`}>{detail.application.email}</a></div><div><span>Phone</span><b>{detail.application.phone || 'Not provided'}</b></div><div><span>Location</span><b>{[detail.application.city,detail.application.country].filter(Boolean).join(', ') || 'Not provided'}</b></div><div><span>Experience</span><b>{detail.application.years_experience == null ? 'Not provided' : `${detail.application.years_experience} years`}</b></div><div><span>GitHub</span>{detail.application.github_url ? <a href={detail.application.github_url} target="_blank" rel="noreferrer">Open profile</a> : <b>Not provided</b>}</div><div><span>Portfolio / LinkedIn</span>{detail.application.portfolio_url || detail.application.linkedin_url ? <a href={detail.application.portfolio_url || detail.application.linkedin_url} target="_blank" rel="noreferrer">Open profile</a> : <b>Not provided</b>}</div><div><span>Resume</span>{detail.application.resume_url ? <a href={detail.application.resume_url} target="_blank" rel="noreferrer">View resume</a> : <b>Not available</b>}</div></div><div className="ph-score-row">{[['Screening',detail.application.screening_score],['Technical',detail.application.technical_score],['Culture',detail.application.culture_fit_score],['Overall',detail.application.overall_score]].map(([label,score])=><div key={String(label)}><span>{label}</span><b>{score ?? '—'}</b></div>)}</div>{detail.application.resume_text && <details className="ph-resume-text"><summary>Extracted resume text</summary><pre>{detail.application.resume_text}</pre></details>}</>}
      <label className="ph-field">Decision reason<input value={reason} maxLength={1000} onChange={event => setReason(event.target.value)} placeholder="Required for President stage override" /></label>
      <div className="ph-stage-actions"><label className="ph-field">Override stage<select value={targetStage || selected.stage} onChange={event => setTargetStage(event.target.value)}>{stages.map(stage => <option key={stage} value={stage}>{stage.replaceAll('_',' ')}</option>)}</select></label>
      <button className="ph-refresh" type="button" disabled={busy || !targetStage || targetStage===selected.stage || reason.trim().length < 5} onClick={() => void move(targetStage)}>Record stage override</button><span>President overrides are written to the stage audit with this reason.</span></div>
      <form className="ph-interview-form" onSubmit={scheduleInterview}><h3>Schedule an interview</h3><div className="ph-form-grid">
        <label className="ph-field">Type<select value={interviewType} onChange={event => setInterviewType(event.target.value)}><option value="initial">Initial</option><option value="technical">Technical</option><option value="final">Final</option></select></label>
        <label className="ph-field">Date and time<input type="datetime-local" required value={scheduledAt} onChange={event => setScheduledAt(event.target.value)} /></label>
        <label className="ph-field">Duration (minutes)<input type="number" min={15} max={240} step={15} value={duration} onChange={event => setDuration(Number(event.target.value))} /></label>
        <label className="ph-field">Meeting URL<input type="url" value={meetingURL} onChange={event => setMeetingURL(event.target.value)} placeholder="Optional" /></label>
      </div><button className="ph-button" disabled={busy}>{busy?'Saving…':'Schedule interview'}</button><p className="ph-note">The interview is saved to Supabase. {emailStatus || 'Applicant email is sent through the configured Resend provider.'}</p></form>
      {!!detail?.interviews.length && <section className="ph-history"><h3>Interviews</h3>{detail.interviews.map(interview => <div key={interview.id}><b>{interview.interview_type.replaceAll('_',' ')} · {interview.status}</b><span>{new Date(interview.scheduled_at).toLocaleString()} · {interview.duration_min} min</span>{interview.meeting_url&&<a href={interview.meeting_url} target="_blank" rel="noreferrer">Meeting link</a>}</div>)}</section>}
      {!!detail?.stages.length && <section className="ph-history"><h3>Stage history</h3>{detail.stages.map(item => <div key={item.id}><b>{item.from_stage || 'created'} → {item.to_stage}</b><span>{new Date(item.changed_at).toLocaleString()}</span><p>{item.notes}</p></div>)}</section>}
    </article> : <div className="ph-empty">Select an applicant to review the pipeline record.</div>}</div>
  </section>;
}
