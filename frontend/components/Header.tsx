"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import Icon from "./Icon";
import Brand from "./Brand";
import { nav, site } from "@/lib/site";

export default function Header() {
  const pathname = usePathname();
  const [open, setOpen] = useState(false);
  const [scrolled, setScrolled] = useState(false);

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 8);
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);

  useEffect(() => {
    setOpen(false);
  }, [pathname]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [open]);

  return (
    <>
      <a className="skip-link" href="#main">
        Skip to content
      </a>
      <div className="topbar">
        <div className="container">
          <div className="topbar-info">
            <span>
              <Icon name="pin" size={15} /> {site.address}
            </span>
            <a href={`mailto:${site.email}`} className="topbar-hide-sm">
              <Icon name="mail" size={15} /> {site.email}
            </a>
          </div>
          <Link href="/visa#enquiry">Free Visa Enquiry &rarr;</Link>
        </div>
      </div>
      <header className={`site-header${scrolled ? " scrolled" : ""}`}>
        <nav className="container nav" aria-label="Main">
          <Brand />
          <button
            className="nav-toggle"
            aria-label="Toggle menu"
            aria-expanded={open}
            aria-controls="nav-links"
            onClick={() => setOpen((o) => !o)}
          >
            <span />
            <span />
            <span />
          </button>
          <ul className={`nav-links${open ? " open" : ""}`} id="nav-links">
            {nav.map((item) => (
              <li key={item.href}>
                <Link href={item.href} aria-current={pathname === item.href ? "page" : undefined}>
                  {item.label}
                </Link>
              </li>
            ))}
            <li className="nav-cta">
              <Link className="btn btn-primary" href="/contact#enquiry">
                Book Free Counselling
              </Link>
            </li>
          </ul>
        </nav>
      </header>
    </>
  );
}
