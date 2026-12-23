import type { CountryCode } from "./site";

/**
 * Photos from Unsplash (free Unsplash License), resized to WebP and served from /public/photos.
 * Credits are kept here; the licence does not require them on the page.
 */
export const countryPhoto: Record<CountryCode, { src: string; alt: string }> = {
  gb: { src: "/photos/uk.webp", alt: "Big Ben and the Houses of Parliament, London" }, // Marcin Nowak
  us: { src: "/photos/usa.webp", alt: "Manhattan skyline and the Brooklyn Bridge, New York" }, // Patrick Tomasso
  au: { src: "/photos/australia.webp", alt: "Sydney Opera House and Harbour Bridge" }, // Caleb
  in: { src: "/photos/india.webp", alt: "The Taj Mahal, Agra" }, // Jovyn Chamb
  ca: { src: "/photos/canada.webp", alt: "Toronto skyline and the CN Tower across Lake Ontario" }, // Berkay Gumustekin
};

export const heroPhoto = { src: "/photos/hero-graduate.webp", alt: "A graduate celebrating under a stone archway" }; // Patty Brito

const blogPhotos = {
  writing: "/photos/blog-writing.webp", // Annie Spratt
  passport: "/photos/blog-passport.webp", // Kit
  campus: "/photos/blog-campus.webp", // Brelyn Bashrum
};

const countryTags: Record<string, CountryCode> = {
  uk: "gb", "united-kingdom": "gb", usa: "us", us: "us", australia: "au", india: "in", canada: "ca",
};

/** Cover for a blog post that has no picture of its own, picked from its tags. */
export function blogFallbackPhoto(tags: string[]): string {
  const t = tags.map((x) => x.toLowerCase());
  if (t.some((x) => /sop|statement|essay|writing|ielts|personal/.test(x))) return blogPhotos.writing;
  if (t.some((x) => /visa|passport|immigration/.test(x)) && !t.some((x) => countryTags[x])) return blogPhotos.passport;
  const c = t.find((x) => countryTags[x]);
  if (c) return countryPhoto[countryTags[c]].src;
  return blogPhotos.campus;
}
