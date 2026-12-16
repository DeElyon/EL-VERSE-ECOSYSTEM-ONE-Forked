'use client';

import { FormEvent, useEffect, useState } from 'react';

const api = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:10000';
type Row = Record<string, any>;
async function request(path: string, init?: RequestInit): Promise<any> {
  const res = await fetch(`${api}${path}`, { credentials: 'include', ...init, headers: { 'Content-Type': 'application/json', ...(init?.headers || {}) } });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error || `Request failed (${res.status})`);
  return body;
}
function money(value: unknown, currency = 'NGN') {
  const num = Number(value);
  return Number.isFinite(num) ? new Intl.NumberFormat(undefined, { style: 'currency', currency, maximumFractionDigits: 0 }).format(num) : '—';
}
function Empty({ text }: { text: string }) { return <p className="muted">{text}</p>; }

export default function MarketplaceData({ route }: { route: string }) {
  const [rows, setRows] = useState<Row[]>([]), [data, setData] = useState<Row>({}), [error, setError] = useState(''), [loading, setLoading] = useState(true), [busy, setBusy] = useState(false);
  const parts = route.split('/');
  const id = parts.find((p, i) => i > 0 && /^[0-9a-f-]{36}$/i.test(p)) || '';
  let endpoint = '';
  if (route === 'talent') endpoint = '/v1/elspace/talent';
  else if (route.startsWith('talent/')) endpoint = `/v1/elspace/talent/${id}`;
  else if (route === 'freelancer/gigs') endpoint = '/v1/elspace/gigs';
  else if (route === 'client/gigs') endpoint = '/v1/elspace/client/gigs';
  else if (route === 'freelancer/proposals') endpoint = '/v1/elspace/freelancer/proposals';
  else if (route === 'freelancer/contracts') endpoint = '/v1/elspace/freelancer/contracts';
  else if (route === 'client/contracts') endpoint = '/v1/elspace/client/contracts';
  else if (route === 'freelancer/profile') endpoint = '/v1/elspace/freelancer/profile';
  else if (route === 'freelancer/dashboard') endpoint = '/v1/elspace/freelancer/dashboard';
  else if (route === 'client/dashboard') endpoint = '/v1/elspace/client/dashboard';
  else if (parts[0] === 'client' && parts[1] === 'gigs' && id && parts.length === 3) endpoint = `/v1/elspace/client/gigs/${id}/proposals`;
  else if (parts[0] === 'freelancer' && parts[1] === 'contracts' && id) endpoint = `/v1/elspace/freelancer/contracts/${id}`;
  else if (parts[0] === 'client' && parts[1] === 'contracts' && id) endpoint = `/v1/elspace/client/contracts/${id}`;
  else if (parts[0] === 'freelancer' && parts[1] === 'gigs' && id) endpoint = `/v1/elspace/gigs/${id}`;

  useEffect(() => {
    if (!endpoint) { setLoading(false); return; }
    setLoading(true); setError('');
    request(endpoint).then(result => {
      if (Array.isArray(result)) setRows(result);
      else if (result && Array.isArray(result.items)) { setRows(result.items); setData(result); }
      else if (result && result.id && route === 'freelancer/profile') setData(result);
      else if (result && result.contract) { setData(result); setRows([result.contract]); }
      else if (result && route.startsWith('freelancer/gigs/')) setData(result);
      else setData(result || {});
    }).catch(e => setError(e instanceof Error ? e.message : 'Could not load data')).finally(() => setLoading(false));
  }, [endpoint, route]);

  async function act(path: string, method = 'POST', body?: Row) {
    setBusy(true); setError('');
    try { await request(path, { method, body: body ? JSON.stringify(body) : undefined }); window.location.reload(); }
    catch (e) { setError(e instanceof Error ? e.message : 'Action failed'); }
    finally { setBusy(false); }
  }

  if (loading) return <p className="muted">Loading your marketplace data…</p>;
  if (error && !rows.length && !Object.keys(data).length) return <p className="auth-error" role="alert">{error}</p>;
  if (route === 'talent') return <div className="grid3">{rows.map(person => <article className="service" key={person.id}><p className="muted">{(person.skills || []).join(' · ')}</p><h2>{person.full_name}</h2><p>{person.country} · {money(person.hourly_rate_min)}–{money(person.hourly_rate_max)}/hr</p><a className="button secondary" href={`/talent/${person.id}`}>View profile</a></article>)}{!rows.length && <Empty text="No approved freelancer profiles are available yet."/>}</div>;
  if (route.startsWith('talent/') && data.id) return <article className="dash-block"><p className="muted">{(data.skills||[]).join(' · ')}</p><h2>{data.full_name}</h2><p>{data.country} · {money(data.hourly_rate_min)}–{money(data.hourly_rate_max)}/hr</p><p>{data.bio}</p>{data.portfolio_url&&<a href={data.portfolio_url} target="_blank" rel="noreferrer">Portfolio</a>}<a className="button" href="/login">Hire this freelancer</a></article>;
  if (route === 'freelancer/gigs') return <div className="grid3">{rows.map(gig => <article className="service" key={gig.id}><p className="muted">{gig.category} · {gig.budget_type}</p><h2>{gig.title}</h2><p>{money(gig.budget_min,gig.currency)}–{money(gig.budget_max,gig.currency)} · {gig.skills?.join(', ')}</p><a className="button secondary" href={`/freelancer/gigs/${gig.id}`}>View gig</a></article>)}{!rows.length && <Empty text="No open gigs found."/>}</div>;
  if (route === 'client/gigs') return <><a className="button" href="/client/gigs/new">Post a gig</a><div className="grid3" style={{marginTop:20}}>{rows.map(gig=><article className="service" key={gig.id}><p className="muted">{gig.category} · {gig.status}</p><h2>{gig.title}</h2><p>{money(gig.budget_min,gig.currency)}–{money(gig.budget_max,gig.currency)}</p><a href={`/client/gigs/${gig.id}`}>View proposals and gig</a></article>)}</div>{!rows.length&&<Empty text="You have not posted any gigs yet."/>}</>;
  if (route === 'freelancer/proposals') return <div className="grid3">{rows.map(proposal=><article className="service" key={proposal.id}><p className="muted">{proposal.status} · {proposal.created_at?.slice(0,10)}</p><h2>Proposal</h2><p>{money(proposal.bid_amount)} · {proposal.timeline_days} days</p>{proposal.status==='submitted'&&<button className="button secondary" disabled={busy} onClick={()=>act(`/v1/elspace/freelancer/proposals/${proposal.id}/withdraw`)}>Withdraw</button>}</article>)}{!rows.length&&<Empty text="Your submitted proposals will appear here."/>}</div>;
  if (route === 'freelancer/contracts' || route === 'client/contracts') return <div className="grid3">{rows.map(contract=><article className="service" key={contract.id}><p className="muted">{contract.status}</p><h2>Contract</h2><p>{money(contract.total_amount,contract.currency)}</p><a href={`/${parts[0]}/contracts/${contract.id}`}>Open contract</a></article>)}{!rows.length&&<Empty text="Contracts will appear here after a proposal is accepted."/>}</div>;
  if ((parts[0]==='client'&&parts[1]==='gigs'&&id&&parts.length===3)) return <section><div className="grid3">{rows.map(p=><article className="service" key={p.id}><p className="muted">{p.status}</p><h2>Freelancer proposal</h2><p>{p.cover_letter}</p><p>{money(p.bid_amount)} · {p.timeline_days} days</p>{p.status==='submitted'&&<button className="button secondary" disabled={busy} onClick={()=>act(`/v1/elspace/client/proposals/${p.id}/shortlist`,'POST')}>Shortlist</button>}<button className="button" disabled={busy||p.status==='accepted'} onClick={()=>act(`/v1/elspace/client/proposals/${p.id}/accept`,'POST')}>Accept proposal</button></article>)}</div>{!rows.length&&<Empty text="No proposals have arrived for this gig yet."/>}{error&&<p className="auth-error">{error}</p>}</section>;
  if (route.startsWith('freelancer/gigs/') && route.endsWith('/proposal')) return <ProposalForm gigID={id}/>;
  if (route.startsWith('freelancer/gigs/') && data.id) return <section className="dash-block"><p className="muted">{data.category} · {data.budget_type}</p><h2>{data.title}</h2><p>{data.description}</p><p>{money(data.budget_min,data.currency)}–{money(data.budget_max,data.currency)}</p><a className="button" href={`/freelancer/gigs/${data.id}/proposal`}>Submit proposal</a></section>;
  if (route === 'freelancer/profile') return <ProfileForm profile={data} onSave={async fields=>{await act('/v1/elspace/freelancer/profile','PATCH',fields)}} busy={busy}/>;
  if (route.endsWith('/contracts/'+id) && data.contract) return <section><div className="dash-block"><p className="muted">{data.contract.status} · {money(data.contract.total_amount,data.contract.currency)}</p><h2>Contract milestones</h2>{(data.milestones||[]).map((m:Row)=><article className="service" key={m.id}><h3>{m.title}</h3><p>{m.status} · {money(m.amount,data.contract.currency)}</p></article>)}</div>{data.escrow?.map((e:Row)=><p className="muted" key={e.id}>Escrow: {e.status} · {money(e.amount,e.currency)}</p>)}</section>;
  if (route.endsWith('/dashboard')) return <div className="grid3">{(roleDashboard(route,data)).map(x=><article className="stat" key={x[0]}><strong>{x[1]}</strong><span>{x[0]}</span></article>)}<div className="dash-block"><h2>Recent activity</h2><p className="muted">Live marketplace items are shown on your gigs and contracts pages.</p></div></div>;
  return <Empty text="This marketplace section is being loaded from your account."/>;
}

function roleDashboard(route:string,data:Row):[string,string][] {
  if(route.startsWith('freelancer')){const w=data.wallet||{};return [['Active contracts',String((data.items||[]).filter((x:Row)=>x.status==='active').length)],['Available balance',money(w.available)],['In escrow',money(w.in_escrow)]]}
  return [['Gigs',String((data.items||[]).length)],['Open gigs',String((data.items||[]).filter((x:Row)=>x.status==='open').length)],['Active contracts','—']];
}

function ProposalForm({gigID}:{gigID:string}) {
  const [busy,setBusy]=useState(false),[error,setError]=useState('');
  async function submit(e:FormEvent<HTMLFormElement>){e.preventDefault();setBusy(true);setError('');const fd=new FormData(e.currentTarget);try{await request('/v1/elspace/freelancer/proposals',{method:'POST',body:JSON.stringify({gigId:gigID,coverLetter:fd.get('coverLetter'),bid:Number(fd.get('bid')),timeline:Number(fd.get('timeline'))})});window.location.href='/freelancer/proposals'}catch(err){setError(err instanceof Error?err.message:'Could not submit proposal')}finally{setBusy(false)}}
  return <form className="auth-card" onSubmit={submit}><h2>Submit your proposal</h2><label className="field full">Cover letter<textarea name="coverLetter" minLength={200} required rows={7}/></label><div className="form-grid"><label className="field">Your bid<input name="bid" type="number" min="1" step="0.01" required/></label><label className="field">Timeline in days<input name="timeline" type="number" min="1" required/></label></div>{error&&<p className="auth-error">{error}</p>}<button className="button" disabled={busy}>{busy?'Submitting…':'Send proposal'}</button></form>;
}

function ProfileForm({profile,onSave,busy}:{profile:Row;onSave:(fields:Row)=>Promise<void>;busy:boolean}) {
  const meta=profile.metadata||{};
  async function save(e:FormEvent<HTMLFormElement>){e.preventDefault();const fd=new FormData(e.currentTarget);await onSave({bio:fd.get('bio'),country:fd.get('country'),timezone:fd.get('timezone'),portfolio_url:fd.get('portfolio_url'),headline:fd.get('headline'),hourly_rate_min:Number(fd.get('hourly_rate_min')),hourly_rate_max:Number(fd.get('hourly_rate_max')),skills:String(fd.get('skills')).split(',').map(x=>x.trim()).filter(Boolean)})}
  return <form className="auth-card" onSubmit={save}><h2>Edit freelancer profile</h2><div className="form-grid">{[['headline','Headline'],['country','Country'],['timezone','Timezone'],['portfolio_url','Portfolio URL'],['hourly_rate_min','Minimum hourly rate'],['hourly_rate_max','Maximum hourly rate'],['skills','Skills (comma separated)']].map(([key,label])=><label className="field" key={key}>{label}<input name={key} defaultValue={key==='skills'?(meta.skills||[]).join(', '):meta[key]||''}/></label>)}<label className="field full">Bio<textarea name="bio" minLength={100} rows={5} defaultValue={meta.bio||''}/></label></div><button className="button" disabled={busy}>{busy?'Saving…':'Save profile'}</button></form>;
}
