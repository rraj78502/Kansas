"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import Icon from "./Icon";
import Brand from "./Brand";
import { displayIntl, telHref } from "@/lib/format";
import { nav } from "@/lib/site";

/** whatsapp: the WhatsApp number (digits), shown when no office phone is set. */
type Props = { address: string; email: string; phone: string; whatsapp: string };

export default function Header({ address, email, phone, whatsapp }: Props) {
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
            <span className="topbar-hide-sm">
              <Icon name="pin" size={15} /> {address}
            </span>
            {phone ? (
              <a href={telHref(phone)}>
                <Icon name="viber" size={15} /> {phone}
              </a>
            ) : (
              whatsapp && (
                <a href={`https://wa.me/${whatsapp}`} target="_blank" rel="noopener noreferrer">
                  <Icon name="whatsapp" size={15} /> {displayIntl(whatsapp)}
                </a>
              )
            )}
            <a href={`mailto:${email}`} className={phone || whatsapp ? "topbar-hide-sm" : undefined}>
              <Icon name="mail" size={15} /> {email}
            </a>
          </div>
          <div className="topbar-links">
            <Link href="/account">
              <Icon name="user" size={15} /> Student login
            </Link>
            <Link href="/contact#enquiry" className="topbar-hide-sm">
              Book Free Counselling <Icon name="arrow" size={14} />
            </Link>
          </div>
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
                <Link href={item.href} aria-current={pathname === item.href || (item.href !== "/" && pathname.startsWith(item.href + "/")) ? "page" : undefined}>
                  {item.label}
                </Link>
              </li>
            ))}
            <li className="nav-cta">
              <Link className="btn btn-primary" href="/visa-check">
                Free Visa Check
              </Link>
            </li>
          </ul>
        </nav>
      </header>
    </>
  );
}
