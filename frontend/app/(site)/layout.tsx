import Footer from "@/components/Footer";
import Header from "@/components/Header";
import { getContent } from "@/lib/content";
import { siteUrl } from "@/lib/site";

export default async function SiteLayout({ children }: { children: React.ReactNode }) {
  const content = await getContent();
  const { company, social } = content.settings;
  const jsonLd = {
    "@context": "https://schema.org",
    "@type": "EducationalOrganization",
    name: company.legalName,
    url: siteUrl,
    email: company.email,
    ...(company.phone && { telephone: company.phone }),
    address: { "@type": "PostalAddress", streetAddress: company.address, addressCountry: "NP" },
    areaServed: "NP",
    sameAs: Object.values(social).filter((u) => u.startsWith("http")),
  };

  return (
    <>
      <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: JSON.stringify(jsonLd).replace(/</g, "\\u003c") }} />
      <Header address={company.address} email={company.email} phone={company.phone} />
      <main id="main">{children}</main>
      <Footer content={content} />
    </>
  );
}
