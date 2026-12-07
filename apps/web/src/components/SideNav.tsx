"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";

const icons: Record<string, ReactNode> = {
  dashboard: <><rect x="3" y="3" width="7" height="7" rx="1" /><rect x="14" y="3" width="7" height="7" rx="1" /><rect x="3" y="14" width="7" height="7" rx="1" /><rect x="14" y="14" width="7" height="7" rx="1" /></>,
  aptitude: <><rect x="4" y="2" width="16" height="20" rx="2" /><path d="M8 6h8M8 11h.01M12 11h.01M16 11h.01M8 15h.01M12 15h.01M16 15h.01M8 19h8" /></>,
  core: <><path d="M2 4h6a4 4 0 0 1 4 4v12a3 3 0 0 0-3-3H2z" /><path d="M22 4h-6a4 4 0 0 0-4 4v12a3 3 0 0 1 3-3h7z" /></>,
  dsa: <><circle cx="6" cy="6" r="3" /><circle cx="18" cy="6" r="3" /><circle cx="12" cy="18" r="3" /><path d="M6 9v1a2 2 0 0 0 2 2h8a2 2 0 0 0 2-2V9M12 12v3" /></>,
  arena: <><path d="M14.5 17.5 3 6V3h3l11.5 11.5M13 19l6-6M16 16l4 4M19 21l2-2" /><path d="M9.5 6.5 13 3h3v3l-3.5 3.5M5 14l4 4M7 17l-3 3M3 19l2 2" /></>,
  resume: <><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z" /><path d="M14 2v6h6M16 13H8M16 17H8" /></>,
  interview: <><rect x="9" y="2" width="6" height="12" rx="3" /><path d="M19 10v2a7 7 0 0 1-14 0v-2M12 19v3" /></>,
};

const items = [
  { key: "dashboard", label: "Dashboard", href: "/dashboard" },
  { key: "aptitude", label: "Aptitude", href: "/aptitude" },
  { key: "core", label: "Core CS", href: "/core-cs" },
  { key: "dsa", label: "DSA roadmap", href: "/dsa" },
  { key: "arena", label: "1v1 arena" },
  { key: "resume", label: "Resume review", href: "/resume" },
  { key: "interview", label: "Mock interview", href: "/interview" },
];

export function SideNav() {
  const path = usePathname();
  return (
    <nav className="nav" aria-label="Modules" style={{ display: "flex", flexDirection: "column", gap: 2 }}>
      {items.map((it) => {
        const icon = <svg className="ico" viewBox="0 0 24 24" aria-hidden="true">{icons[it.key]}</svg>;
        if (!it.href) {
          return (
            <span key={it.key} className="soon" title="Opens in a later release">
              {icon}
              {it.label}
            </span>
          );
        }
        const current = path === it.href || path.startsWith(it.href + "/");
        return (
          <Link key={it.key} href={it.href} aria-current={current ? "page" : undefined}>
            {icon}
            {it.label}
          </Link>
        );
      })}
    </nav>
  );
}
