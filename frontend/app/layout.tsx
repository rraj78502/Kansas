import type { Metadata, Viewport } from "next";
import { Plus_Jakarta_Sans } from "next/font/google";
import { getContent } from "@/lib/content";
import { ogImage } from "@/lib/seo";
import { siteUrl } from "@/lib/site";
import "./globals.css";
import "./portal.css";

const font = Plus_Jakarta_Sans({ subsets: ["latin"], display: "swap" });

export async function generateMetadata(): Promise<Metadata> {
  const { company } = (await getContent()).settings;
  return {
    metadataBase: new URL(siteUrl),
    title: {
      default: `${company.shortName} | Study Abroad & Visa Consultancy in Bhaktapur, Nepal`,
      template: `%s | ${company.shortName}`,
    },
    description: `${company.name} helps Nepali students study in the UK, USA, Australia, Canada and India, with free counselling and end-to-end student visa support from ${company.address}.`,
    keywords: [
      "study abroad Nepal",
      "education consultancy Bhaktapur",
      "student visa Nepal",
      "study in Australia from Nepal",
      "study in UK",
      "study in Canada",
      "study in USA",
      "Lokanthali consultancy",
    ],
    applicationName: company.shortName,
    // Each page sets its own canonical URL (see lib/seo.ts); a canonical here
    // would make every page that forgot one point at the home page.
    openGraph: { type: "website", siteName: company.shortName, locale: "en_NP", url: siteUrl, images: [ogImage] },
    twitter: { card: "summary_large_image", images: [ogImage.url] },
    robots: { index: true, follow: true, googleBot: { index: true, follow: true, "max-image-preview": "large", "max-snippet": -1 } },
    formatDetection: { telephone: false },
  };
}

export const viewport: Viewport = {
  themeColor: "#0e7490",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body className={font.className}>
        <noscript>
          <style>{`.reveal{opacity:1!important;transform:none!important}`}</style>
        </noscript>
        {children}
      </body>
    </html>
  );
}
