"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState } from "react";

type NavItem = { href: string; label: string };
type NavGroup = { label: string; items: NavItem[] };

export function AppShell({
  brand,
  brandHref,
  groups,
  accent = "blue",
  user,
  children,
}: {
  brand: string;
  brandHref: string;
  groups: NavGroup[];
  accent?: "blue" | "green" | "purple" | "gold";
  user: { name: string; meta: string };
  children: React.ReactNode;
}) {
  const pathname = usePathname();
  const [open, setOpen] = useState(false);

  async function signOut() {
    await fetch(`${process.env.NEXT_PUBLIC_API_URL || 'http://localhost:10000'}/v1/elites/auth/logout`, { method: 'POST', credentials: 'include' }).catch(() => undefined);
    window.location.assign('/login');
  }

  const isActive = (href: string) => {
    if (href === brandHref) return pathname === href;
    return pathname === href || pathname.startsWith(href + "/");
  };

  return (
    <div className={`app app-${accent}`}>
      <aside className={`app-side ${open ? "is-open" : ""}`}>
        <div className="app-side-top">
          <Link className="brand" href={brandHref} aria-label={`${brand} home`}>
            <span className="brand-mark" aria-hidden="true">E</span>
            <span>
              <span className="brand-name">ELI<span>TES</span></span>
              <span className="brand-tag">{brand}</span>
            </span>
          </Link>
          <button className="side-close" type="button" onClick={() => setOpen(false)} aria-label="Close menu">×</button>
        </div>

        <nav className="side-nav" aria-label="App navigation">
          {groups.map((g) => (
            <div className="side-group" key={g.label}>
              <p className="side-group-label">{g.label}</p>
              <ul>
                {g.items.map((it) => (
                  <li key={it.href}>
                    <Link className={`side-link ${isActive(it.href) ? "is-active" : ""}`} href={it.href} onClick={() => setOpen(false)}>
                      <span className="side-link-dot" aria-hidden="true" />
                      {it.label}
                    </Link>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </nav>

        <div className="side-user">
          <span className={`side-user-avatar av-${accent}`} aria-hidden="true">{user.name.split(" ").map(n=>n[0]).slice(0,2).join("")}</span>
          <div className="side-user-meta">
            <p className="side-user-name">{user.name}</p>
            <p className="side-user-role">{user.meta}</p>
          </div>
        </div>
      </aside>

      <div className="app-main">
        <header className="app-topbar">
          <button className="mobile-toggle" type="button" aria-label="Open menu" onClick={() => setOpen(true)}>
            <span /><span /><span />
          </button>
          <div className="app-topbar-left">
            <p className="app-topbar-crumb">{brand}</p>
          </div>
          <div className="app-topbar-right">
            <Link className="btn btn-soft btn-sm app-notifications-link" href="/learn/notifications" aria-label="Notifications">Notifications</Link>
            <Link className="btn btn-soft btn-sm" href="/">Public site</Link>
            <button className="btn btn-soft btn-sm app-signout" type="button" onClick={() => void signOut()}>Sign out</button>
          </div>
        </header>
        <div className="app-content">{children}</div>
      </div>
      {open ? <button className="side-overlay" aria-label="Close menu" onClick={() => setOpen(false)} /> : null}
    </div>
  );
}
