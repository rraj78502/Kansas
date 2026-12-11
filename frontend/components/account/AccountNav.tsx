"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { studentApi } from "@/lib/student";
import Icon from "../Icon";
import { useAccount } from "./AccountProvider";

const links = [
  { href: "/account", label: "Overview", icon: "dashboard" },
  { href: "/account/practice", label: "Interview practice", icon: "mic" },
  { href: "/account/progress", label: "Progress", icon: "trend" },
  { href: "/tools/document-checklist", label: "Checklist", icon: "check" },
  { href: "/account/academics", label: "Academics", icon: "graduation" },
  { href: "/account/profile", label: "Profile", icon: "user" },
] as const;

export default function AccountNav() {
  const pathname = usePathname();
  const { student } = useAccount();
  async function logout() {
    await studentApi("/logout", {
      method: "POST",
      body: {},
      quiet: true,
    }).catch(() => {});
    window.location.assign("/");
  }
  async function stopImpersonating() {
    await studentApi("/logout", {
      method: "POST",
      body: {},
      quiet: true,
    }).catch(() => {});
    window.location.assign(`/admin/student-accounts/${student?.id ?? ""}`);
  }
  return (
    <>
      {student?.impersonatedBy && (
        <div className="impersonate-bar" role="status">
          <div className="container">
            <span>
              <Icon name="key" size={16} /> You&apos;re signed in as{" "}
              <strong>{student.name || student.email}</strong> ({student.email}
              ). Anything you change is saved to their account.
            </span>
            <button className="btn btn-light" onClick={stopImpersonating}>
              Back to admin
            </button>
          </div>
        </div>
      )}
      <div className="account-bar">
        <div className="container">
          <div className="account-who">
            {student?.picture ? (
              // eslint-disable-next-line @next/next/no-img-element
              <img
                src={student.picture}
                alt=""
                width={36}
                height={36}
                referrerPolicy="no-referrer"
              />
            ) : (
              <span className="avatar-fallback">
                {student?.name?.[0] ?? "?"}
              </span>
            )}
            <div>
              <strong>{student?.name || "Student"}</strong>
              <span>{student?.email}</span>
            </div>
          </div>
          <nav aria-label="Account">
            {links.map((l) => {
              const active =
                l.href === "/account"
                  ? pathname === "/account"
                  : pathname.startsWith(l.href);
              return (
                <Link
                  key={l.href}
                  href={l.href}
                  aria-current={active ? "page" : undefined}
                >
                  <Icon name={l.icon} size={16} /> {l.label}
                </Link>
              );
            })}
            <button className="link-btn" onClick={logout}>
              <Icon name="logout" size={16} /> Sign out
            </button>
          </nav>
        </div>
      </div>
    </>
  );
}
