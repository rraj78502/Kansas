import Link from "next/link";
import Brand from "./Brand";
import Icon from "./Icon";
import NewsletterForm from "./NewsletterForm";
import PushToggle from "./PushToggle";
import { getPushConfig } from "@/lib/push";
import Social from "./Social";
import { displayIntl, mapLink, telHref } from "@/lib/format";
import type { SiteContent } from "@/lib/content";

// "2024–2026": the year set in admin settings up to the current year.
function copyrightYears(first: number): string {
  const now = new Date().getFullYear();
  return first && first < now ? `${first}–${now}` : String(now);
}

export default function Footer({ content }: { content: SiteContent }) {
  const { company, social, payments, whatsapp } = content.settings;
  const push = getPushConfig();
  const pages = (section: string) =>
    content.pages.filter((p) => p.section === section).map((p) => ({ href: `/p/${p.slug}`, label: p.title }));

  const companyLinks = [
    { href: "/about", label: "About Us" },
    { href: "/contact", label: "Contact Us" },
    { href: "/success-stories", label: "Success Stories" },
    { href: "/visa", label: "Our Services" },
    { href: "/visa-check", label: "Free Visa Check" },
    { href: "/pre-departure", label: "Pre-departure Support" },
    { href: "/blog", label: "Blog" },
    { href: "/guides", label: "Guides" },
    { href: "/tools", label: "Free Tools" },
    ...(content.features.chat ? [{ href: "/counsellor", label: "Ask our AI assistant" }] : []),
    ...pages("company"),
  ];
  const related = pages("related");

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
            <Social links={social} />
          </div>
          <div>
            <h2>Explore</h2>
            <ul>
              {companyLinks.map((l) => (
                <li key={l.href}>
                  <Link href={l.href}>{l.label}</Link>
                </li>
              ))}
            </ul>
            {related.length > 0 && (
              <>
                <h3 className="footer-subhead">Related Links</h3>
                <ul>
                  {related.map((l) => (
                    <li key={l.href}>
                      <Link href={l.href}>{l.label}</Link>
                    </li>
                  ))}
                </ul>
              </>
            )}
          </div>
          <div>
            <h2>Visit Us</h2>
            <ul className="footer-contact">
              <li>
                <Icon name="pin" size={16} />
                <span>
                  {company.address}
                  <br />
                  <a className="footer-directions" href={mapLink(company.mapQuery || company.address)} target="_blank" rel="noopener noreferrer">
                    Get directions <Icon name="external" size={13} />
                  </a>
                </span>
              </li>
              {company.phone && (
                <li>
                  <Icon name="viber" size={16} />
                  <a href={telHref(company.phone)}>{company.phone}</a>
                </li>
              )}
              {whatsapp.number && (
                <li>
                  <Icon name="whatsapp" size={16} />
                  <a href={`https://wa.me/${whatsapp.number}`} target="_blank" rel="noopener noreferrer">
                    {displayIntl(whatsapp.number)} <small>(WhatsApp)</small>
                  </a>
                </li>
              )}
              <li>
                <Icon name="mail" size={16} />
                <a href={`mailto:${company.email}`}>{company.email}</a>
              </li>
              {company.officeHours && (
                <li>
                  <Icon name="clock" size={16} />
                  <span>{company.officeHours}</span>
                </li>
              )}
            </ul>
            <Link className="instructor-link" href="/contact#enquiry">
              Book free counselling <Icon name="arrow" size={14} />
            </Link>
          </div>
          <div>
            <h2>Newsletter</h2>
            <p>Get scholarship alerts, intake dates and visa updates in your inbox.</p>
            <NewsletterForm />
            {push && content.features.push && <PushToggle config={push} />}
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
