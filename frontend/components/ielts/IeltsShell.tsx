"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import Icon from "@/components/Icon";
import { studentApi, type StudentAccount } from "@/lib/student";
import ImpersonateBar from "@/components/account/ImpersonateBar";

type Theme = "light" | "dark";
type Shell = {
  student: StudentAccount | null;
  loaded: boolean;
  setCenter: (n: ReactNode) => void;
  theme: Theme;
};
const ShellContext = createContext<Shell>({ student: null, loaded: false, setCenter: () => {}, theme: "light" });
export const useShell = () => useContext(ShellContext);

const THEME_KEY = "kansas-ielts-theme";

export default function IeltsShell({ children }: { children: ReactNode }) {
  const [theme, setTheme] = useState<Theme>("light");
  const [student, setStudent] = useState<StudentAccount | null>(null);
  const [loaded, setLoaded] = useState(false);
  const [center, setCenterState] = useState<ReactNode>(null);
  const pathname = usePathname();

  useEffect(() => {
    try {
      const saved = localStorage.getItem(THEME_KEY);
      if (saved === "dark" || saved === "light") setTheme(saved);
      else if (window.matchMedia("(prefers-color-scheme: dark)").matches) setTheme("dark");
    } catch {
      // storage blocked: stay light
    }
    // IELTS practice is for signed-in students only.
    const here = () => encodeURIComponent(window.location.pathname + window.location.search);
    studentApi<{ student: StudentAccount }>("/me", { quiet: true })
      .then((d) => {
        if (!d.student.phone && !d.student.impersonatedBy) {
          window.location.replace(`/account/complete?next=${here()}`);
          return;
        }
        setStudent(d.student);
      })
      .catch(() => window.location.replace(`/account/login?next=${here()}`))
      .finally(() => setLoaded(true));
  }, []);

  const toggleTheme = () => {
    const next = theme === "light" ? "dark" : "light";
    setTheme(next);
    try {
      localStorage.setItem(THEME_KEY, next);
    } catch {
      // not saved; fine for this visit
    }
  };
  const setCenter = useCallback((n: ReactNode) => setCenterState(n), []);
  const inTest = /^\/ielts\/practice\/[^/]+\/\d+\/\d+\//.test(pathname);

  return (
    <ShellContext.Provider value={{ student, loaded, setCenter, theme }}>
      <div className={`ielts${inTest ? " ielts-in-test" : ""}`} data-theme={theme}>
        <a href="#ielts-main" className="skip-link">
          Skip to content
        </a>
        <ImpersonateBar student={student} />
        <header className="ielts-top">
          <Link href="/ielts" className="ielts-logo" aria-label="Kansas IELTS Practice home">
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src="/logo-mark.png" alt="" width={40} height={28} />
            <span>
              <strong>Kansas</strong> IELTS Practice
            </span>
          </Link>
          {!inTest && (
            <nav className="ielts-links" aria-label="IELTS">
              <Link href="/ielts/practice" aria-current={pathname === "/ielts/practice" ? "page" : undefined}>
                Academic
              </Link>
              <Link href="/ielts/practice/general-training" aria-current={pathname === "/ielts/practice/general-training" ? "page" : undefined}>
                General Training
              </Link>
              <Link href="/ielts/vocabulary" aria-current={pathname === "/ielts/vocabulary" ? "page" : undefined}>
                Vocabulary
              </Link>
            </nav>
          )}
          <div className="ielts-center">{inTest ? center : null}</div>
          <div className="ielts-right">
            <button
              className="ielts-icon-btn"
              onClick={toggleTheme}
              title={`Current theme: ${theme === "light" ? "Light" : "Dark"} mode. Click to switch.`}
              aria-label={`Switch to ${theme === "light" ? "dark" : "light"} mode`}
            >
              <Icon name={theme === "light" ? "moon" : "sun"} size={18} />
            </button>
            <AccountMenu student={student} loaded={loaded} />
          </div>
        </header>
        <div id="ielts-main" className="ielts-main">
          {student ? (
            children
          ) : (
            <div className="ielts-loading" aria-busy="true">
              <span className="spinner" /> {loaded ? "Taking you to sign in…" : "Loading…"}
            </div>
          )}
        </div>
      </div>
    </ShellContext.Provider>
  );
}

function AccountMenu({ student, loaded }: { student: StudentAccount | null; loaded: boolean }) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const pathname = usePathname();
  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent | KeyboardEvent) => {
      if (e instanceof KeyboardEvent ? e.key === "Escape" : !ref.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    document.addEventListener("keydown", close);
    return () => {
      document.removeEventListener("mousedown", close);
      document.removeEventListener("keydown", close);
    };
  }, [open]);

  if (!loaded) return <span className="ielts-avatar ghost" aria-hidden="true" />;
  if (!student)
    return (
      <Link className="ielts-btn ielts-btn-small" href={`/account/login?next=${encodeURIComponent(pathname)}`}>
        Sign in
      </Link>
    );
  async function logout() {
    await studentApi("/logout", { method: "POST", body: {}, quiet: true }).catch(() => {});
    window.location.assign("/ielts");
  }
  return (
    <div className="ielts-menu" ref={ref}>
      <button className="ielts-avatar" onClick={() => setOpen(!open)} aria-expanded={open} aria-haspopup="menu" aria-label="Your account">
        {(student.name || student.email)[0]?.toUpperCase()}
      </button>
      {open && (
        <div className="ielts-menu-pop" role="menu">
          <div className="ielts-menu-who">
            <strong>{student.name || "Student"}</strong>
            <span>{student.email}</span>
          </div>
          <Link role="menuitem" href="/account" onClick={() => setOpen(false)}>
            <Icon name="dashboard" size={16} /> My account
          </Link>
          <Link role="menuitem" href="/account/profile" onClick={() => setOpen(false)}>
            <Icon name="user" size={16} /> Account settings
          </Link>
          <Link role="menuitem" href="/ielts/vocabulary#starred" onClick={() => setOpen(false)}>
            <Icon name="star" size={16} /> Starred words
          </Link>
          <button role="menuitem" onClick={logout}>
            <Icon name="logout" size={16} /> Sign out
          </button>
        </div>
      )}
    </div>
  );
}

/** Footer for the IELTS landing and library pages. */
export function IeltsFooter() {
  return (
    <footer className="ielts-footer">
      <p>
        Free IELTS practice by <Link href="/">Kansas Study Consulting</Link>. All tests are written by our team in the IELTS format; they are not official IELTS
        or Cambridge material, and scores are estimates.
      </p>
      <nav aria-label="More">
        <Link href="/about">About</Link>
        <Link href="/contact">Contact</Link>
        <Link href="/tools">Free tools</Link>
      </nav>
    </footer>
  );
}
