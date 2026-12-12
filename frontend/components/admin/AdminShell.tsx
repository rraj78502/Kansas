"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { createContext, useCallback, useContext, useEffect, useState } from "react";
import Icon, { type IconName } from "@/components/Icon";
import { adminApi, type AdminUser, type Stats } from "@/lib/admin";

type Ctx = { user: AdminUser; newCount: number | null; refreshCounts: () => void };
const AdminContext = createContext<Ctx | null>(null);

export function useAdmin() {
  const ctx = useContext(AdminContext);
  if (!ctx) throw new Error("useAdmin must be used inside AdminShell");
  return ctx;
}

type NavLink = { href: string; label: string; icon: IconName; badge?: boolean };
const groups: { title?: string; links: NavLink[] }[] = [
  {
    links: [
      { href: "/admin", label: "Dashboard", icon: "dashboard" },
      { href: "/admin/enquiries", label: "Enquiries", icon: "inbox", badge: true },
      { href: "/admin/courses", label: "Course finder", icon: "globe" },
      { href: "/admin/universities", label: "Universities", icon: "building" },
      { href: "/admin/analytics", label: "Analytics", icon: "trend" },
      { href: "/admin/subscribers", label: "Subscribers", icon: "mail" },
    ],
  },
  {
    title: "Website",
    links: [
      { href: "/admin/settings", label: "Company settings", icon: "building" },
      { href: "/admin/students", label: "Success stories", icon: "graduation" },
      { href: "/admin/pages", label: "Pages", icon: "file" },
      { href: "/admin/notifications", label: "Notifications", icon: "bell" },
      { href: "/admin/blog", label: "Blog", icon: "file" },
      { href: "/admin/guides", label: "Guides", icon: "book" },
    ],
  },
  {
    title: "Student portal",
    links: [
      { href: "/admin/student-accounts", label: "Student accounts", icon: "user" },
      { href: "/admin/questions", label: "Interview questions", icon: "mic" },
      { href: "/admin/ielts", label: "IELTS tests", icon: "headphones" },
      { href: "/admin/chats", label: "AI chats", icon: "chat" },
      { href: "/admin/ai", label: "AI & tool figures", icon: "sparkle" },
    ],
  },
  {
    title: "Access",
    links: [
      { href: "/admin/users", label: "Admin users", icon: "users" },
      { href: "/admin/files", label: "Files", icon: "download" },
      { href: "/admin/account", label: "My account", icon: "key" },
    ],
  },
];

export default function AdminShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const [user, setUser] = useState<AdminUser | null>(null);
  const [newCount, setNewCount] = useState<number | null>(null);
  const [menuOpen, setMenuOpen] = useState(false);

  const refreshCounts = useCallback(() => {
    adminApi<Stats>("/stats")
      .then((s) => setNewCount(s.newEnquiries))
      .catch(() => {});
  }, []);

  useEffect(() => {
    adminApi<{ user: AdminUser }>("/auth/me")
      .then((r) => setUser(r.user))
      .catch(() => {}); // 401 redirects to the login page
    refreshCounts();
  }, [refreshCounts]);

  useEffect(() => setMenuOpen(false), [pathname]);

  async function logout() {
    await adminApi("/auth/logout", { method: "POST", body: {} }).catch(() => {});
    window.location.assign("/admin/login");
  }

  if (!user) return <div className="loading">Loading…</div>;

  const isActive = (href: string) => (href === "/admin" ? pathname === "/admin" : pathname.startsWith(href));

  return (
    <AdminContext.Provider value={{ user, newCount, refreshCounts }}>
      <div className="admin-shell">
        <aside className={`admin-side${menuOpen ? " open" : ""}`}>
          <Link href="/admin" className="brand">
            <span className="brand-mark" aria-hidden="true">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src="/logo-mark.png" alt="" width={64} height={44} />
            </span>
            <span className="brand-text">
              <strong>KANSAS</strong>
              <small>Admin panel</small>
            </span>
          </Link>
          <nav className="admin-nav" aria-label="Admin">
            {groups.map((g, i) => (
              <div key={i} className="admin-nav-group">
                {g.title && <span className="admin-nav-title">{g.title}</span>}
                {g.links.map((l) => (
                  <Link key={l.href} href={l.href} aria-current={isActive(l.href) ? "page" : undefined}>
                    <Icon name={l.icon} />
                    {l.label}
                    {l.badge && newCount ? (
                      <span className="count" aria-label={`${newCount} new`}>
                        {newCount}
                      </span>
                    ) : null}
                  </Link>
                ))}
              </div>
            ))}
          </nav>
          <div className="admin-side-foot">
            <a href="/" target="_blank" rel="noopener">
              View website ↗
            </a>
          </div>
        </aside>
        {menuOpen && <div className="admin-backdrop" onClick={() => setMenuOpen(false)} />}
        <div className="admin-main">
          <header className="admin-top">
            <button className="btn btn-light btn-sm admin-menu-btn" onClick={() => setMenuOpen(true)} aria-label="Open menu">
              <Icon name="menu" size={18} />
            </button>
            <div className="admin-user">
              <div className="who">
                <strong>{user.name}</strong>
                <small>{user.email}</small>
              </div>
              <span className="admin-avatar" aria-hidden="true">
                {user.name.charAt(0).toUpperCase()}
              </span>
              <button className="btn btn-light btn-sm" onClick={logout}>
                <Icon name="logout" size={16} /> Log out
              </button>
            </div>
          </header>
          <div className="admin-content">{children}</div>
        </div>
      </div>
    </AdminContext.Provider>
  );
}
