import type { MetadataRoute } from "next";
import { getContent } from "@/lib/content";
import { nav, siteUrl } from "@/lib/site";

export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  const { pages, guides } = await getContent();
  return [
    ...nav.map((item) => ({
      url: `${siteUrl}${item.href === "/" ? "" : item.href}`,
      changeFrequency: "monthly" as const,
      priority: item.href === "/" ? 1 : 0.8,
    })),
    ...["/tools/funding-calculator", "/tools/document-checklist", "/counsellor"].map((href) => ({
      url: `${siteUrl}${href}`,
      changeFrequency: "monthly" as const,
      priority: 0.7,
    })),
    ...guides.map((g) => ({ url: `${siteUrl}/guides/${g.slug}`, lastModified: g.updatedAt, changeFrequency: "monthly" as const, priority: 0.6 })),
    ...pages.map((p) => ({ url: `${siteUrl}/p/${p.slug}`, changeFrequency: "monthly" as const, priority: 0.5 })),
  ];
}
