import type { Metadata, Viewport } from "next";
import { Plus_Jakarta_Sans } from "next/font/google";
import { site } from "@/lib/site";
import "./globals.css";

const font = Plus_Jakarta_Sans({ subsets: ["latin"], display: "swap" });

export const metadata: Metadata = {
  metadataBase: new URL(site.url),
  title: {
    default: `${site.shortName} | Study Abroad & Visa Consultancy in Bhaktapur, Nepal`,
    template: `%s | ${site.shortName}`,
  },
  description:
    "Kansas National and International Study Consulting Service helps Nepali students study in the UK, USA, Australia, Canada and India, with free counselling and end-to-end student visa support from Lokanthali, Bhaktapur.",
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
  applicationName: site.shortName,
  alternates: { canonical: "/" },
  openGraph: {
    type: "website",
    siteName: site.name,
    locale: "en_NP",
    url: site.url,
  },
  twitter: { card: "summary_large_image" },
  robots: { index: true, follow: true },
};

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
