// Search-engine and social-sharing helpers: per-page metadata and schema.org
// structured data (JSON-LD).
import type { Metadata } from "next";
import type { OpeningHours, Settings, Student } from "./content";
import { siteUrl } from "./site";

export const ogImage = { url: "/og-image.png", width: 1200, height: 630, alt: "Kansas Study Consulting: study abroad from Nepal" };
const siteName = "Kansas Study Consulting";

type PageMetaInput = {
  /** Page title. Gets " | Kansas Study Consulting" added unless absolute is set. */
  title: string;
  absolute?: boolean;
  description: string;
  /** Path such as "/visa"; used for the canonical URL and og:url. */
  path: string;
  type?: "website" | "article";
  noindex?: boolean;
  publishedTime?: string;
  modifiedTime?: string;
};

/** Title, description, canonical URL, Open Graph and Twitter Card tags for one page.
 *  Next.js replaces (not merges) openGraph and twitter from the layout, so each
 *  page gets the full set here. */
export function pageMeta(m: PageMetaInput): Metadata {
  const fullTitle = m.absolute ? m.title : `${m.title} | ${siteName}`;
  const url = m.path === "/" ? siteUrl : `${siteUrl}${m.path}`;
  return {
    title: m.absolute ? { absolute: m.title } : m.title,
    description: m.description,
    alternates: { canonical: m.path },
    openGraph: {
      type: m.type ?? "website",
      url,
      siteName,
      locale: "en_NP",
      title: fullTitle,
      description: m.description,
      images: [ogImage],
      ...(m.type === "article" && { publishedTime: m.publishedTime, modifiedTime: m.modifiedTime }),
    },
    twitter: { card: "summary_large_image", title: fullTitle, description: m.description, images: [ogImage.url] },
    ...(m.noindex && { robots: { index: false, follow: true } }),
  };
}

export const orgId = `${siteUrl}/#organization`;
export const businessId = `${siteUrl}/#localbusiness`;

/** "Lokanthali, Bhaktapur, Nepal" -> locality Lokanthali, region Bhaktapur. */
function postalAddress(address: string) {
  const parts = address
    .split(",")
    .map((p) => p.trim())
    .filter((p) => p && !/^nepal$/i.test(p));
  return {
    "@type": "PostalAddress",
    streetAddress: address,
    ...(parts[0] && { addressLocality: parts[0] }),
    ...(parts[1] && { addressRegion: parts[1] }),
    addressCountry: "NP",
  };
}

const dayNames: Record<string, string> = {
  Mo: "Monday",
  Tu: "Tuesday",
  We: "Wednesday",
  Th: "Thursday",
  Fr: "Friday",
  Sa: "Saturday",
  Su: "Sunday",
};

function openingHoursSpec(hours: OpeningHours[]) {
  return hours.map((h) => ({
    "@type": "OpeningHoursSpecification",
    dayOfWeek: h.days.map((d) => `https://schema.org/${dayNames[d]}`),
    opens: h.opens,
    closes: h.closes,
  }));
}

/** Organization, LocalBusiness and WebSite, linked by @id, for every page. */
export function siteGraph(settings: Settings) {
  const { company, social } = settings;
  const sameAs = Object.values(social).filter((u) => u.startsWith("http"));
  const address = postalAddress(company.address);
  const hours = company.openingHours ?? [];
  return {
    "@context": "https://schema.org",
    "@graph": [
      {
        "@type": ["Organization", "EducationalOrganization"],
        "@id": orgId,
        name: company.name,
        legalName: company.legalName,
        alternateName: company.shortName,
        url: siteUrl,
        logo: { "@type": "ImageObject", url: `${siteUrl}/logo.png`, width: 640, height: 581 },
        email: company.email,
        ...(company.phone && { telephone: company.phone }),
        address,
        areaServed: { "@type": "Country", name: "Nepal" },
        ...(sameAs.length > 0 && { sameAs }),
      },
      {
        "@type": "LocalBusiness",
        "@id": businessId,
        name: company.shortName,
        url: siteUrl,
        image: `${siteUrl}/logo.png`,
        email: company.email,
        ...(company.phone && { telephone: company.phone }),
        address,
        ...(hours.length > 0 && { openingHoursSpecification: openingHoursSpec(hours) }),
        ...(company.mapQuery && { hasMap: `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(company.mapQuery)}` }),
        parentOrganization: { "@id": orgId },
        ...(sameAs.length > 0 && { sameAs }),
      },
      {
        "@type": "WebSite",
        "@id": `${siteUrl}/#website`,
        url: siteUrl,
        name: company.shortName,
        publisher: { "@id": orgId },
        inLanguage: "en",
      },
    ],
  };
}

/** Reviews: only success stories with the student's own words. */
export function reviewsGraph(students: Student[]) {
  const reviews = students
    .filter((s) => s.quote?.trim())
    .map((s) => ({
      "@type": "Review",
      author: { "@type": "Person", name: s.name },
      reviewBody: s.quote!.trim(),
      itemReviewed: { "@id": orgId },
      ...(s.updatedAt && { datePublished: s.updatedAt.slice(0, 10) }),
    }));
  return reviews.length ? { "@context": "https://schema.org", "@graph": reviews } : null;
}

export function faqGraph(faqs: { q: string; a: string }[]) {
  return {
    "@context": "https://schema.org",
    "@type": "FAQPage",
    mainEntity: faqs.map((f) => ({ "@type": "Question", name: f.q, acceptedAnswer: { "@type": "Answer", text: f.a } })),
  };
}

export function breadcrumbGraph(items: { name: string; path: string }[]) {
  return {
    "@context": "https://schema.org",
    "@type": "BreadcrumbList",
    itemListElement: items.map((it, i) => ({
      "@type": "ListItem",
      position: i + 1,
      name: it.name,
      item: it.path === "/" ? siteUrl : `${siteUrl}${it.path}`,
    })),
  };
}

/** Script tag body, safe against "</script>" in content. */
export const jsonLd = (data: unknown) => ({ __html: JSON.stringify(data).replace(/</g, "\\u003c") });
