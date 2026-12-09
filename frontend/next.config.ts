import type { NextConfig } from "next";

// The Go API. Browser calls go to /api/* on the Next.js origin and are proxied
// here, so the backend never needs to be exposed publicly or handle CORS.
const backendUrl = process.env.BACKEND_URL ?? "http://localhost:8080";

const nextConfig: NextConfig = {
  output: "standalone",
  images: {
    remotePatterns: [{ protocol: "https", hostname: "flagcdn.com" }],
  },
  async rewrites() {
    // "fallback" so the site's own /api routes (NextAuth's /api/auth/*) win.
    return { beforeFiles: [], afterFiles: [], fallback: [{ source: "/api/:path*", destination: `${backendUrl}/api/:path*` }] };
  },
};

export default nextConfig;
