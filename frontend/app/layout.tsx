import type { Metadata, Viewport } from "next";
import { Plus_Jakarta_Sans } from "next/font/google";
import { getContent } from "@/lib/content";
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
    alternates: { canonical: "/" },
    openGraph: { type: "website", siteName: company.name, locale: "en_NP", url: siteUrl },
    twitter: { card: "summary_large_image" },
    robots: { index: true, follow: true },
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
