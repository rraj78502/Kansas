import "server-only";
import type { CountryCode, SocialKey } from "./site";

// Editable website content, served by the Go API (GET /api/content) and
// edited in the admin panel. Mirrors backend/internal/content/settings.go.

export type Settings = {
  company: {
    name: string;
    legalName: string;
    shortName: string;
    tagline: string;
    email: string;
    phone: string;
    address: string;
    mapQuery: string;
    officeHours: string;
    openingHours: OpeningHours[];
    copyrightYear: number;
  };
  social: Record<SocialKey, string>;
  payments: string[];
  home: {
    heroEyebrow: string;
    heroTitle: string;
    heroHighlight: string;
    heroLead: string;
    yearsExperience: number;
    agents: number;
    stats: Stat[];
  };
  about: { headline: string; subheading: string; description: string; highlights: string[] };
  whatsapp: { number: string; message: string };
};
export type Stat = { value: number; suffix: string; label: string };
export type BlogPost = {
  id: number;
  slug: string;
  title: string;
  summary: string;
  metaDescription: string;
  body: string;
  image: string;
  imageAlt: string;
  tags: string[];
  published: boolean;
  publishedAt: string | null;
  createdAt: string;
  updatedAt: string;
};

export type Student = { id: number; name: string; country: CountryCode; course: string; photo: string; quote?: string; updatedAt?: string };
export type Weekday = "Mo" | "Tu" | "We" | "Th" | "Fr" | "Sa" | "Su";
export type OpeningHours = { days: Weekday[]; opens: string; closes: string };
export type PageLink = { slug: string; title: string; section: "company" | "related"; updatedAt?: string };
export type Tools = {
  uk: { londonMonthly: number; outsideMonthly: number; maxMonths: number; holdDays: number; sourceUrl: string; verifiedOn: string };
  au: { living: number; partner: number; child: number; sourceUrl: string; verifiedOn: string };
  rates: { gbp: number; aud: number; asOf: string };
};
export type GuideLink = {
  slug: string;
  title: string;
  summary: string;
  topic: string;
  verifiedOn: string | null;
  updatedAt: string;
  minutes: number;
};
export type Features = { chat: boolean; practice: boolean; emailSignup: boolean; push?: boolean };
export type SiteContent = {
  settings: Settings;
  settingsUpdatedAt?: string | null;
  students: Student[];
  pages: PageLink[];
  tools: Tools;
  guides: GuideLink[];
  guideTopics: Record<string, string>;
  /** Public services, managed in the admin (Services). */
  services?: string[];
  features: Features;
  recentPosts: BlogPost[];
};
export type Guide = {
  guide: GuideLink & { body: string; changeNote: string };
  sources: { name: string; url: string }[];
  topicName: string;
};
export type Page = { slug: string; title: string; body: string; updatedAt: string };

const backend = process.env.BACKEND_URL ?? "http://localhost:8080";

/** Cache tag the API asks us to refresh after an admin edits content. */
export const CONTENT_TAG = "content";

// Used only if the API can't be reached (e.g. while building without it).
const fallback: SiteContent = {
  settings: {
    company: {
      name: "Kansas National and International Study Consulting Service",
      legalName: "Kansas National and International Study Consulting Service Pvt. Ltd.",
      shortName: "Kansas Study Consulting",
      tagline: "Guiding Nepali students to study abroad with honest advice and end-to-end visa support.",
      email: "info.kansasconsulting@gmail.com",
      phone: "",
      address: "Lokanthali, Bhaktapur, Nepal",
      mapQuery: "Lokanthali, Bhaktapur, Nepal",
      officeHours: "",
      openingHours: [],
      copyrightYear: 2024,
    },
    social: { facebook: "", messenger: "", whatsapp: "", viber: "", linkedin: "", instagram: "", tiktok: "", youtube: "" },
    payments: ["Fonepay", "eSewa", "Khalti"],
    home: {
      heroEyebrow: "Study abroad consultancy · Bhaktapur",
      heroTitle: "Your future,",
      heroHighlight: "anywhere in the world",
      heroLead:
        "Honest counselling, the right university and complete visa support for students heading to the UK, USA, Australia, Canada and India.",
      yearsExperience: 25,
      agents: 200,
      stats: [
        { value: 500, suffix: "+", label: "Students Counselled" },
        { value: 150, suffix: "+", label: "Visas Granted" },
        { value: 5, suffix: "", label: "Study Destinations" },
        { value: 25, suffix: "+", label: "Partner Universities" },
      ],
    },
    whatsapp: { number: "9779769327855", message: "Hi, I'm interested in studying abroad. Can I get free counselling?" },
    about: {
      headline: "WE MAKE A DIFFERENCE",
      subheading: "Study abroad counselling in Lokanthali, Bhaktapur",
      description:
        "We help Nepali students choose the right country, course and university, prepare their documents and funds, and get ready for the visa interview, with honest advice at every step.",
      highlights: [
        "25+ Years of experience in visa and immigration services",
        "Free, honest counselling for every student",
        "Support from application to arrival",
      ],
    },
  },
  students: [],
  pages: [],
  recentPosts: [],
  tools: {
    uk: { londonMonthly: 1570, outsideMonthly: 1203, maxMonths: 9, holdDays: 28, sourceUrl: "https://www.gov.uk/student-visa/money", verifiedOn: "2026-12-09" },
    au: { living: 29710, partner: 10394, child: 4449, sourceUrl: "https://immi.homeaffairs.gov.au/visas/getting-a-visa/visa-listing/student-500", verifiedOn: "" },
    rates: { gbp: 0, aud: 0, asOf: "" },
  },
  guides: [],
  guideTopics: {},
  features: { chat: false, practice: false, emailSignup: false, push: false },
};

async function fetchJSON<T>(path: string): Promise<T | null> {
  try {
    const res = await fetch(`${backend}${path}`, {
      // Re-check every 5 minutes as a safety net; saves in the admin panel
      // refresh it immediately through /revalidate.
      next: { revalidate: 300, tags: [CONTENT_TAG] },
      signal: AbortSignal.timeout(5000),
    });
    if (res.status === 404) return null;
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    return (await res.json()) as T;
  } catch (err) {
    console.error(`content: ${path}:`, err);
    throw err;
  }
}

export async function getContent(): Promise<SiteContent> {
  try {
    const data = await fetchJSON<Partial<SiteContent>>("/api/content");
    if (!data) return fallback;
    // Fill anything an older API doesn't send yet.
    const settings = { ...fallback.settings, ...data.settings } as Settings;
    settings.home = { ...fallback.settings.home, ...settings.home };
    settings.home.stats ??= fallback.settings.home.stats;
    settings.whatsapp ??= fallback.settings.whatsapp;
    settings.social = { ...fallback.settings.social, ...settings.social };
    return { ...fallback, ...data, settings };
  } catch {
    return fallback;
  }
}

/** A published footer page, or null if it doesn't exist or isn't published. */
export async function getPage(slug: string): Promise<Page | null> {
  if (!/^[a-z0-9-]{1,60}$/.test(slug)) return null;
  try {
    return await fetchJSON<Page>(`/api/pages/${slug}`);
  } catch {
    return null;
  }
}

/** A published guide, or null. */
export async function getGuide(slug: string): Promise<Guide | null> {
  if (!/^[a-z0-9-]{1,80}$/.test(slug)) return null;
  try {
    return await fetchJSON<Guide>(`/api/guides/${slug}`);
  } catch {
    return null;
  }
}

/** Published blog posts (without bodies), newest first. */
export async function getBlogPosts(tag = ""): Promise<BlogPost[]> {
  if (tag && !/^[a-z0-9-]{1,30}$/.test(tag)) return [];
  try {
    return (await fetchJSON<{ items: BlogPost[] }>(`/api/blog${tag ? `?tag=${tag}` : ""}`))?.items ?? [];
  } catch {
    return [];
  }
}

/** A published blog post, or null. */
export async function getBlogPost(slug: string): Promise<{ post: BlogPost; minutes: number } | null> {
  if (!/^[a-z0-9-]{1,80}$/.test(slug)) return null;
  try {
    return await fetchJSON<{ post: BlogPost; minutes: number }>(`/api/blog/${slug}`);
  } catch {
    return null;
  }
}
