import type { MetadataRoute } from "next";
import { getContent } from "@/lib/content";
import { siteUrl } from "@/lib/site";

// Dates each page's code last changed (git), set at build time in next.config.ts.
const codeDates: Record<string, string> = JSON.parse(process.env.PAGE_DATES || "{}");

const latest = (...dates: (string | null | undefined)[]) => {
  const times = dates.filter(Boolean).map((d) => new Date(d!).getTime()).filter((t) => !Number.isNaN(t));
  return times.length ? new Date(Math.max(...times)) : new Date();
};

export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  const { pages, guides, students, settingsUpdatedAt, features } = await getContent();
  const newestStudent = students.map((s) => s.updatedAt).sort().at(-1);
  const newestGuide = guides.map((g) => g.updatedAt).sort().at(-1);

  const entry = (path: string, priority: number, changeFrequency: "weekly" | "monthly" | "yearly", ...dataDates: (string | null | undefined)[]) => ({
    url: path === "/" ? siteUrl : `${siteUrl}${path}`,
    lastModified: latest(codeDates[path], ...dataDates),
    changeFrequency,
    priority,
  });

  return [
    // Company details, the hero and success stories are edited in the admin panel.
    entry("/", 1, "weekly", settingsUpdatedAt, newestStudent),
    entry("/about", 0.8, "monthly", settingsUpdatedAt),
    entry("/abroad", 0.9, "monthly"),
    entry("/visa", 0.9, "monthly", settingsUpdatedAt),
    entry("/contact", 0.8, "monthly", settingsUpdatedAt),
    entry("/tools", 0.7, "monthly"),
    entry("/tools/funding-calculator", 0.8, "monthly"),
    entry("/tools/document-checklist", 0.8, "monthly"),
    entry("/guides", 0.7, "weekly", newestGuide),
    ...guides.map((g) => entry(`/guides/${g.slug}`, 0.7, "monthly", g.updatedAt)),
    ...(features.chat ? [entry("/counsellor", 0.5, "monthly")] : []),
    entry("/account/signup", 0.4, "yearly"),
    ...pages.map((p) => entry(`/p/${p.slug}`, 0.4, "yearly", p.updatedAt)),
  ];
}
