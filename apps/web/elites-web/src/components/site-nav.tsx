"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState } from "react";

const links = [
  { href: "/", label: "Home" },
  { href: "/#tracks", label: "Tracks" },
  { href: "/#mentors", label: "Mentors" },
  { href: "/#ranks", label: "Rank system" },
  { href: "/learn", label: "Learn" },
  { href: "/learn/mentor-ai", label: "Mentor AI" },
];

export function SiteNav() {
  const pathname = usePathname();
  const [open, setOpen] = useState(false);

  return (
    <header className="site-nav">
      <div className="nav-inner">
        <Link className="brand" href="/" aria-label="ELITES home">
          <img className="brand-logo" src="/assets/elites-logo.jpeg" alt="" />
          <span>
            <span className="brand-name">ELI<span>TES</span></span>
            <span className="brand-tag">Tech Academy</span>
          </span>
        </Link>

        <button
          className="mobile-toggle"
          aria-label="Open menu"
          aria-expanded={open}
          aria-controls="nav-links"
          onClick={() => setOpen((v) => !v)}
          type="button"
        >
          <span />
          <span />
          <span />
        </button>

        <nav className={`nav-links ${open ? "is-open" : ""}`} id="nav-links" aria-label="Primary">
          {links.map((l) => {
            const active = l.href === "/" ? pathname === "/" : pathname.startsWith(l.href) && !l.href.includes("#");
            return (
              <Link
                key={l.href}
                href={l.href}
                className="nav-link"
                aria-current={active ? "page" : undefined}
                onClick={() => setOpen(false)}
              >
                {l.label}
              </Link>
            );
          })}
        </nav>

        <div className="nav-actions">
          <Link className="nav-login" href="/login">Log in</Link>
          <Link className="nav-login" href="/register/tutor">Teach</Link>
          <Link className="btn btn-primary btn-learner btn-sm" href="/register">Join as learner</Link>
        </div>
      </div>
    </header>
  );
}
