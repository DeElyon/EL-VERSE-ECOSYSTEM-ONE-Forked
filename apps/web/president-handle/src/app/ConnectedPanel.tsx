'use client';

import { useCallback, useEffect, useState } from 'react';

const api = (path: string) => `${process.env.NEXT_PUBLIC_API_URL || 'http://localhost:10000'}${path}`;
type Row = Record<string, unknown>;

const panels: Record<string, { endpoint: string; title: string; fields: string[] }> = {
  Arms: { endpoint: '/v1/president/arms', title: 'Arm operations', fields: ['arm', 'users', 'active_users', 'revenue_today'] },
  Roles: { endpoint: '/v1/president/promotions', title: 'Pending role promotions', fields: ['arm', 'subject_user_id', 'current_role', 'target_role', 'reason', 'requested_at'] },
};

export default function ConnectedPanel({ name }: { name: string }) {
  const config = panels[name];
  const [rows, setRows] = useState<Row[]>([]);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);
  const refresh = useCallback(async () => {
    setLoading(true);
    try {
      const response = await fetch(api(config.endpoint), { credentials: 'include', cache: 'no-store' });
      if (!response.ok) throw new Error(`Could not load ${name.toLowerCase()} (${response.status}).`);
      const data: unknown = await response.json();
      if (!Array.isArray(data)) throw new Error('The President API returned an unexpected response.');
      setRows(data as Row[]);
      setError('');
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'President API unavailable.');
    } finally { setLoading(false); }
  }, [config.endpoint, name]);
  useEffect(() => { void refresh(); }, [refresh]);
  return <section className="ph-panel">
    <div className="ph-panel-head"><strong>{config.title}</strong><button className="ph-refresh" onClick={() => void refresh()} disabled={loading}>Refresh</button></div>
    {error ? <div className="ph-error-banner" role="alert">{error}</div> : loading ? <div className="ph-empty" role="status">Loading {name.toLowerCase()}…</div> : rows.length ? <div className="ph-data-list">{rows.map((row, index) => <article className="ph-data-row" key={String(row.id ?? row.arm ?? index)}>{config.fields.map(field => <div key={field}><span>{field.replaceAll('_', ' ')}</span><b>{String(row[field] ?? '—')}</b></div>)}</article>)}</div> : <div className="ph-empty">No {name.toLowerCase()} records.</div>}
  </section>;
}
