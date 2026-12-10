import Link from "next/link";
import Brand from "./Brand";
import Icon from "./Icon";
import NewsletterForm from "./NewsletterForm";
import PushToggle from "./PushToggle";
import { getPushConfig } from "@/lib/push";
import Social from "./Social";
import { telHref } from "@/lib/format";
import type { SiteContent } from "@/lib/content";

// "2024–2026": the year set in admin settings up to the current year.
function copyrightYears(first: number): string {
  const now = new Date().getFullYear();
  return first && first < now ? `${first}–${now}` : String(now);
}

export default function Footer({ content }: { content: SiteContent }) {
  const { company, social, payments } = content.settings;
  const push = getPushConfig();
  const pages = (section: string) =>
    content.pages.filter((p) => p.section === section).map((p) => ({ href: `/p/${p.slug}`, label: p.title }));

  const companyLinks = [
    { href: "/about", label: "About Us" },
    { href: "/contact", label: "Contact Us" },
    { href: "/success-stories", label: "Success Stories" },
    { href: "/visa", label: "Our Services" },
    { href: "/visa-check", label: "Free Visa Check" },
    { href: "/blog", label: "Blog" },
    { href: "/guides", label: "Guides" },
    { href: "/tools", label: "Free Tools" },
    ...(content.features.chat ? [{ href: "/counsellor", label: "Ask our AI assistant" }] : []),
    ...pages("company"),
  ];
  const related = [...(payments.length ? [{ href: "#payments", label: "Payment Option" }] : []), ...pages("related")];

  return (
    <>
      <footer className="site-footer">
        <div className="container footer-grid">
          <div>
            <Brand />
            <p>
              {company.legalName}
              {company.tagline && <> &mdash; {company.tagline}</>}
            </p>
            <p className="footer-contact">
              <span>
                <Icon name="pin" size={16} /> {company.address}
              </span>
              {company.phone && (
                <a href={telHref(company.phone)}>
                  <Icon name="viber" size={16} /> {company.phone}
                </a>
              )}
              <a href={`mailto:${company.email}`}>
                <Icon name="mail" size={16} /> {company.email}
              </a>
            </p>
            {social.facebook && (
              <a className="fb-page-link" href={social.facebook} target="_blank" rel="noopener noreferrer">
                <Icon name="facebook" size={18} /> Follow us on Facebook
              </a>
            )}
            <Social links={social} />
          </div>
          <div>
            <h2>Company</h2>
            <ul>
              {companyLinks.map((l) => (
                <li key={l.href}>
                  <Link href={l.href}>{l.label}</Link>
                </li>
              ))}
            </ul>
          </div>
          {related.length > 0 && (
            <div>
              <h2>Related Links</h2>
              <ul>
                {related.map((l) => (
                  <li key={l.href}>
                    <Link href={l.href}>{l.label}</Link>
                  </li>
                ))}
              </ul>
            </div>
          )}
          <div>
            <h2>Newsletter</h2>
            <p>Get scholarship alerts, intake dates and visa updates in your inbox.</p>
            <NewsletterForm />
            {push && <PushToggle config={push} />}
            {payments.length > 0 && (
              <>
                <h3 id="payments" className="payments-title">
                  We Accept
                </h3>
                <div className="payments">
                  {payments.map((p) => (
                    <span key={p} className={`pay-badge ${p.toLowerCase()}`}>
                      {p}
                    </span>
                  ))}
                </div>
              </>
            )}
            <Link className="instructor-link" href="/contact?subject=Becoming%20an%20instructor#enquiry">
              Become an Instructor <Icon name="arrow" size={14} />
            </Link>
          </div>
        </div>
        <div className="container footer-bottom">
          <span>
            &copy; {copyrightYears(company.copyrightYear)} {company.legalName.replace(/\.$/, "")}. All rights reserved.
          </span>
        </div>
      </footer>
    </>
  );
}
