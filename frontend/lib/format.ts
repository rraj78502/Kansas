/** tel: link from a displayed phone number. */
export const telHref = (phone: string) => `tel:${phone.replace(/[^\d+]/g, "")}`;

export const mapEmbedUrl = (query: string) =>
  `https://www.google.com/maps?q=${encodeURIComponent(query)}&output=embed`;

/** "9779769327855" → "+977 976-9327855" (Nepali mobile); other numbers get a leading "+". */
export function displayIntl(digits: string): string {
  const d = digits.replace(/\D/g, "");
  if (!d) return "";
  const m = d.match(/^977(\d{3})(\d{7})$/);
  return m ? `+977 ${m[1]}-${m[2]}` : `+${d}`;
}

/** Google Maps search link for the office. */
export const mapLink = (query: string) => `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(query)}`;
