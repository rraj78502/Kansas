import type { MetadataRoute } from "next";
import { siteUrl } from "@/lib/site";

// Every crawler may index the public site. Only private areas are closed:
// the admin panel, the API, and students' signed-in pages.
export default function robots(): MetadataRoute.Robots {
  return {
    rules: {
      userAgent: "*",
      allow: ["/", "/account/signup", "/api/uploads/"],
      disallow: ["/admin", "/api/", "/revalidate", "/account/", "/q/", "/check-in/", "/unsubscribe/"],
    },
    sitemap: `${siteUrl}/sitemap.xml`,
    host: siteUrl,
  };
}
