import { execFileSync } from "node:child_process";
import type { NextConfig } from "next";

// The Go API. Browser calls go to /api/* on the Next.js origin and are proxied
// here, so the backend never needs to be exposed publicly or handle CORS.
const backendUrl = process.env.BACKEND_URL ?? "http://localhost:8080";

// When each page's code last changed, for <lastmod> in sitemap.xml. Content
// edited in the admin panel has its own dates; the sitemap uses the later one.
// Without git (e.g. a Docker build) the build time stands in.
const pageSources: Record<string, string[]> = {
  "/": ["app/(site)/page.tsx", "lib/site.ts"],
  "/about": ["app/(site)/about/page.tsx"],
  "/abroad": ["app/(site)/abroad/page.tsx", "lib/site.ts"],
  "/visa": ["app/(site)/visa/page.tsx", "lib/site.ts"],
  "/contact": ["app/(site)/contact/page.tsx"],
  "/tools": ["app/(site)/tools/page.tsx"],
  "/tools/funding-calculator": ["app/(site)/tools/funding-calculator/page.tsx", "components/FundingCalculator.tsx"],
  "/tools/document-checklist": ["app/(site)/tools/document-checklist/page.tsx", "components/DocumentChecklist.tsx", "lib/checklists.ts"],
  "/guides": ["app/(site)/guides/page.tsx"],
  "/counsellor": ["app/(site)/counsellor/page.tsx"],
  "/account/signup": ["app/(site)/account/signup/page.tsx"],
  "/visa-check": ["app/(site)/visa-check/page.tsx", "components/VisaCheckForm.tsx"],
  "/blog": ["app/(site)/blog/page.tsx"],
  "/success-stories": ["app/(site)/success-stories/page.tsx"],
};
const buildTime = new Date().toISOString();
function lastCommit(paths: string[]) {
  try {
    return execFileSync("git", ["log", "-1", "--format=%cI", "--", ...paths], { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"] }).trim() || buildTime;
  } catch {
    return buildTime;
  }
}
const pageDates = Object.fromEntries(Object.entries(pageSources).map(([route, paths]) => [route, lastCommit(paths)]));

const nextConfig: NextConfig = {
  output: "standalone",
  env: { PAGE_DATES: JSON.stringify(pageDates) },
  // Only /embed/* may be shown inside other websites (lead forms). Everything
  // else, the admin panel above all, refuses to be framed (clickjacking).
  async headers() {
    return [
      {
        source: "/((?!embed/).*)",
        headers: [
          { key: "X-Frame-Options", value: "SAMEORIGIN" },
          { key: "Content-Security-Policy", value: "frame-ancestors 'self'" },
        ],
      },
      { source: "/embed/:path*", headers: [{ key: "Content-Security-Policy", value: "frame-ancestors *" }] },
    ];
  },
  async rewrites() {
    // "fallback" so the site's own /api routes (NextAuth's /api/auth/*) win.
    return { beforeFiles: [], afterFiles: [], fallback: [{ source: "/api/:path*", destination: `${backendUrl}/api/:path*` }] };
  },
};

export default nextConfig;
