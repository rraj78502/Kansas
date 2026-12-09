import Footer from "@/components/Footer";
import Header from "@/components/Header";
import { getContent } from "@/lib/content";
import JsonLd from "@/components/JsonLd";
import { siteGraph } from "@/lib/seo";

export default async function SiteLayout({ children }: { children: React.ReactNode }) {
  const content = await getContent();
  const { company } = content.settings;

  return (
    <>
      <JsonLd data={siteGraph(content.settings)} />
      <Header address={company.address} email={company.email} phone={company.phone} />
      <main id="main">{children}</main>
      <Footer content={content} />
    </>
  );
}
