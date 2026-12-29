"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { createContext, useCallback, useContext, useEffect, useState } from "react";
import Icon, { type IconName } from "@/components/Icon";
import ChangePasswordForm from "@/components/admin/ChangePasswordForm";
import { adminApi, can, type AdminUser, type Stats } from "@/lib/admin";

type Ctx = { user: AdminUser; newCount: number | null; refreshCounts: () => void; refreshTasks: () => void };
const AdminContext = createContext<Ctx | null>(null);

export function useAdmin() {
  const ctx = useContext(AdminContext);
  if (!ctx) throw new Error("useAdmin must be used inside AdminShell");
  return ctx;
}

/** perm is the permission a link needs ("" = everyone, "a|b" = either). */
export type NavLink = { href: string; label: string; icon: IconName; badge?: boolean; taskBadge?: boolean; perm: string };
export const groups: { title?: string; links: NavLink[] }[] = [
  {
    links: [
      { href: "/admin", label: "Dashboard", icon: "dashboard", perm: "" },
      { href: "/admin/enquiries", label: "Enquiries", icon: "inbox", badge: true, perm: "enquiries.manage" },
      { href: "/admin/campaigns", label: "Campaigns", icon: "send", perm: "campaigns.manage" },
      { href: "/admin/messages", label: "Messages", icon: "mail", perm: "messages.send|messages.templates" },
      { href: "/admin/automations", label: "Automations", icon: "zap", perm: "automations.manage" },
      { href: "/admin/check-ins", label: "Reception", icon: "users", perm: "checkins.manage|checkins.setup" },
      { href: "/admin/tasks", label: "Tasks", icon: "check", taskBadge: true, perm: "tasks.use|tasks.all" },
      { href: "/admin/interests", label: "Interests", icon: "star", perm: "enquiries.manage" },
      { href: "/admin/applications", label: "Applications", icon: "briefcase", perm: "applications.manage" },
      { href: "/admin/visa", label: "Visa", icon: "badge", perm: "visas.view|visas.manage" },
      { href: "/admin/departures", label: "Departures", icon: "plane", perm: "departures.manage|enquiries.manage" },
      { href: "/admin/briefings", label: "Briefings", icon: "users", perm: "departures.manage" },
      { href: "/admin/quotations", label: "Quotations", icon: "wallet", perm: "quotations.manage" },
      { href: "/admin/invoices", label: "Invoices", icon: "file", perm: "invoices.manage" },
      { href: "/admin/partners", label: "Partners", icon: "building", perm: "partners.view|partners.manage|invoices.manage" },
      { href: "/admin/lead-forms", label: "Lead forms", icon: "link", perm: "enquiries.manage" },
      { href: "/admin/courses", label: "Course finder", icon: "globe", perm: "courses.manage" },
      { href: "/admin/universities", label: "Universities", icon: "building", perm: "courses.manage" },
      { href: "/admin/reports", label: "Reports", icon: "columns", perm: "reports.view" },
      { href: "/admin/analytics", label: "Analytics", icon: "trend", perm: "dashboard.view" },
      { href: "/admin/subscribers", label: "Subscribers", icon: "mail", perm: "subscribers.manage" },
    ],
  },
  {
    title: "Website",
    links: [
      { href: "/admin/settings", label: "Company settings", icon: "building", perm: "settings.manage" },
      { href: "/admin/services", label: "Services", icon: "tool", perm: "settings.manage" },
      { href: "/admin/quote-templates", label: "Quote templates", icon: "file", perm: "settings.manage" },
      { href: "/admin/exchange-rates", label: "Exchange rates", icon: "globe", perm: "settings.manage" },
      { href: "/admin/students", label: "Success stories", icon: "graduation", perm: "content.manage" },
      { href: "/admin/pages", label: "Pages", icon: "file", perm: "content.manage" },
      { href: "/admin/notifications", label: "Notifications", icon: "bell", perm: "notifications.send" },
      { href: "/admin/blog", label: "Blog", icon: "file", perm: "content.manage" },
      { href: "/admin/guides", label: "Guides", icon: "book", perm: "content.manage" },
      { href: "/admin/country-guides", label: "Country guides", icon: "globe", perm: "departures.manage|content.manage" },
      { href: "/admin/document-checklists", label: "Document checklists", icon: "file", perm: "documents.view|settings.manage" },
      { href: "/admin/document-types", label: "Document types", icon: "file", perm: "documents.view|settings.manage" },
      { href: "/admin/departure-tasks", label: "Pre-departure tasks", icon: "check", perm: "departures.manage|settings.manage" },
    ],
  },
  {
    title: "Student portal",
    links: [
      { href: "/admin/student-accounts", label: "Student accounts", icon: "user", perm: "students.view" },
      { href: "/admin/questions", label: "Interview questions", icon: "mic", perm: "questions.manage" },
      { href: "/admin/ielts", label: "IELTS tests", icon: "headphones", perm: "ielts.manage" },
      { href: "/admin/chats", label: "AI chats", icon: "chat", perm: "chats.view" },
      { href: "/admin/ai", label: "AI & tool figures", icon: "sparkle", perm: "settings.manage" },
    ],
  },
  {
    title: "Access",
    links: [
      { href: "/admin/users", label: "Staff", icon: "users", perm: "staff.manage" },
      { href: "/admin/roles", label: "Roles & permissions", icon: "key", perm: "staff.manage" },
      { href: "/admin/files", label: "Files", icon: "download", perm: "files.manage" },
      { href: "/admin/account", label: "My account", icon: "key", perm: "" },
    ],
  },
];

/** The permission a page needs: that of the longest nav link its path starts with. */
function pagePerm(pathname: string): string {
  let best: NavLink | null = null;
  for (const g of groups)
    for (const l of g.links)
      if ((l.href === "/admin" ? pathname === "/admin" : pathname === l.href || pathname.startsWith(l.href + "/")) && (!best || l.href.length > best.href.length))
        best = l;
  return best?.perm ?? "";
}

export default function AdminShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const [user, setUser] = useState<AdminUser | null>(null);
  const [newCount, setNewCount] = useState<number | null>(null);
  const [menuOpen, setMenuOpen] = useState(false);

  const [taskCount, setTaskCount] = useState(0);
  const refreshCounts = useCallback(() => {
    adminApi<Stats>("/stats")
      .then((s) => setNewCount(s.newEnquiries))
      .catch(() => {});
  }, []);
  const refreshTasks = useCallback(() => {
    adminApi<{ counts: { overdue: number; today: number } }>("/tasks/summary")
      .then((s) => setTaskCount(s.counts.overdue + s.counts.today))
      .catch(() => {});
  }, []);

  const loadMe = useCallback(() => {
    adminApi<{ user: AdminUser }>("/auth/me")
      .then((r) => {
        setUser(r.user);
        if (!r.user.mustChangePassword && can(r.user, "enquiries.manage")) refreshCounts();
        if (!r.user.mustChangePassword && can(r.user, "tasks.use|tasks.all")) refreshTasks();
      })
      .catch(() => {}); // 401 redirects to the login page
  }, [refreshCounts, refreshTasks]);
  useEffect(loadMe, [loadMe]);

  useEffect(() => setMenuOpen(false), [pathname]);

  async function logout() {
    await adminApi("/auth/logout", { method: "POST", body: {} }).catch(() => {});
    window.location.assign("/admin/login");
  }

  if (!user) return <div className="loading">Loading…</div>;

  // Someone else chose this password (a new account or a reset): replace it before anything else.
  if (user.mustChangePassword)
    return (
      <div className="admin-first-login">
        <ChangePasswordForm
          title="Choose your own password"
          intro={
            <p className="muted">
              Welcome, {user.name}. You signed in with a temporary password, so please choose a new one before you continue. You&apos;re signed in as{" "}
              <strong>{user.role}</strong>.
            </p>
          }
          onDone={loadMe}
        />
        <button className="btn btn-light btn-sm" onClick={logout}>
          Log out
        </button>
      </div>
    );

  const allowed = can(user, pagePerm(pathname));
  const visible = groups.map((g) => ({ ...g, links: g.links.filter((l) => can(user, l.perm)) })).filter((g) => g.links.length);

  const isActive = (href: string) => (href === "/admin" ? pathname === "/admin" : pathname.startsWith(href));

  return (
    <AdminContext.Provider value={{ user, newCount, refreshCounts, refreshTasks }}>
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
            {visible.map((g, i) => (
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
                    {l.taskBadge && taskCount ? (
                      <span className="count" aria-label={`${taskCount} due today or overdue`}>
                        {taskCount}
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
                <small>
                  {user.email} · {user.role}
                </small>
              </div>
              <span className="admin-avatar" aria-hidden="true">
                {user.name.charAt(0).toUpperCase()}
              </span>
              <button className="btn btn-light btn-sm" onClick={logout}>
                <Icon name="logout" size={16} /> Log out
              </button>
            </div>
          </header>
          <div className="admin-content">
            {allowed ? (
              children
            ) : (
              <div className="panel">
                <h1>No access</h1>
                <p>Your role ({user.role}) doesn&apos;t include this part of the admin panel. Ask an admin if you need it.</p>
                <Link className="btn btn-primary" href="/admin">
                  Go to dashboard
                </Link>
              </div>
            )}
          </div>
        </div>
      </div>
    </AdminContext.Provider>
  );
}
