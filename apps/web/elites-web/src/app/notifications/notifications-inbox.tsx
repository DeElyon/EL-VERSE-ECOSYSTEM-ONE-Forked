'use client';

import { useCallback, useEffect, useMemo, useState } from 'react';

type Notification = { id: string; title: string; body: string; read: boolean; created_at: string };
const api = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:10000';

export function NotificationsInbox() {
  const [items, setItems] = useState<Notification[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState('');
  const unread = useMemo(() => items.filter((item) => !item.read).length, [items]);

  const load = useCallback(async () => {
    setError('');
    try {
      const response = await fetch(`${api}/v1/notifications/me`, { credentials: 'include', cache: 'no-store' });
      if (response.status === 401) throw new Error('Sign in to view your notifications.');
      if (!response.ok) throw new Error('Notifications could not be loaded. Try again.');
      const data: unknown = await response.json();
      if (!Array.isArray(data)) throw new Error('The notification response was invalid.');
      setItems(data as Notification[]);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Notifications could not be loaded.');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void load(); }, [load]);

  async function markRead(item: Notification) {
    if (item.read) return;
    setBusy(item.id);
    setError('');
    try {
      const response = await fetch(`${api}/v1/notifications/${encodeURIComponent(item.id)}/read`, { method: 'PATCH', credentials: 'include' });
      if (response.status === 401) throw new Error('Your session expired. Sign in again.');
      if (!response.ok) throw new Error('This notification could not be marked as read.');
      setItems((current) => current.map((entry) => entry.id === item.id ? { ...entry, read: true } : entry));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'This notification could not be updated.');
    } finally {
      setBusy(null);
    }
  }

  return (
    <main className="el-notifications" aria-labelledby="notifications-title">
      <header className="el-notifications-hero">
        <div>
          <p className="el-notifications-eyebrow">Your learning, in sync</p>
          <h1 id="notifications-title">Notifications<span>.</span></h1>
          <p>Updates about your courses, sessions, and ELITES account.</p>
        </div>
        <div className="el-notifications-count" aria-label={`${unread} unread notifications`}><strong>{unread}</strong><span>Unread</span></div>
      </header>
      <section className="el-notifications-panel" aria-label="Your notifications" aria-busy={loading || !!busy}>
        <div className="el-notifications-panel-head"><div><span className="el-notifications-live-dot" />Activity</div><button type="button" onClick={() => { setLoading(true); void load(); }}>Refresh</button></div>
        {error && <div className="el-notifications-error" role="alert">{error}</div>}
        {loading ? <div className="el-notifications-state" role="status">Loading your updates…</div> : items.length === 0 && !error ? (
          <div className="el-notifications-state el-notifications-empty"><span aria-hidden="true">✦</span><h2>You’re all caught up.</h2><p>New course, session, and account updates will appear here.</p></div>
        ) : (
          <ul className="el-notifications-list">{items.map((item) => (
            <li className={`el-notification-row${item.read ? '' : ' is-unread'}`} key={item.id}>
              <span className="el-notification-mark" aria-hidden="true">{item.read ? '✓' : '✦'}</span>
              <div className="el-notification-copy"><div className="el-notification-heading"><h2>{item.title}</h2><time dateTime={item.created_at}>{new Date(item.created_at).toLocaleString()}</time></div><p>{item.body}</p></div>
              {!item.read && <button className="el-notification-action" type="button" disabled={busy === item.id} onClick={() => void markRead(item)}>{busy === item.id ? 'Saving…' : 'Mark read'}</button>}
            </li>
          ))}</ul>
        )}
      </section>
      <p className="el-notifications-note">Only you can access the notifications in this inbox.</p>
    </main>
  );
}
