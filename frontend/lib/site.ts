// Static structure of the site. Company details, students and footer pages
// are edited in the admin panel; see lib/content.ts.

export const siteUrl = process.env.NEXT_PUBLIC_SITE_URL ?? "https://kansas.edu.np";

export type SocialKey = "facebook" | "messenger" | "whatsapp" | "viber" | "linkedin" | "instagram" | "tiktok" | "youtube";

export const nav = [
  { href: "/", label: "Home" },
  { href: "/about", label: "About Us" },
  { href: "/abroad", label: "Abroad" },
  { href: "/visa", label: "Visa" },
  { href: "/tools", label: "Free Tools" },
  { href: "/blog", label: "Blog" },
  { href: "/contact", label: "Contact Us" },
] as const;

export type CountryCode = "gb" | "us" | "au" | "gb-eng" | "in" | "ca";

export type Country = {
  code: CountryCode;
  name: string;
  short: string;
  flag: string;
  intro: string;
  points: string[];
};

export const countries: Country[] = [
  {
    code: "gb",
    flag: "🇬🇧",
    name: "United Kingdom",
    short: "UK",
    intro: "World-renowned universities and shorter, focused degree programmes.",
    points: ["One-year master's programmes", "Graduate Route work options", "Multiple intakes a year"],
  },
  {
    code: "us",
    flag: "🇺🇸",
    name: "USA",
    short: "USA",
    intro: "The widest choice of universities, courses and research opportunities.",
    points: ["Flexible, credit-based study", "Scholarships and assistantships", "Optional Practical Training (OPT)"],
  },
  {
    code: "au",
    flag: "🇦🇺",
    name: "Australia",
    short: "Australia",
    intro: "High quality of life with globally ranked universities and colleges.",
    points: ["Part-time work during study", "Post-study work visa pathways", "Large Nepali student community"],
  },
  {
    code: "gb-eng",
    flag: "🏴󠁧󠁢󠁥󠁮󠁧󠁿",
    name: "England",
    short: "England",
    intro: "Historic university cities from London to Manchester, Birmingham and beyond.",
    points: ["Russell Group universities", "Strong industry links", "Rich cultural experience"],
  },
  {
    code: "in",
    flag: "🇮🇳",
    name: "India",
    short: "India",
    intro: "Affordable, close to home and strong in engineering, medicine and IT.",
    points: ["Low tuition and living costs", "Familiar culture and food", "Easy travel from Nepal"],
  },
  {
    code: "ca",
    flag: "🇨🇦",
    name: "Canada",
    short: "Canada",
    intro: "Welcoming, safe and known for practical, career-focused programmes.",
    points: ["Co-op and work-integrated study", "Post-graduation work permit", "Pathways to permanent residency"],
  },
];

export const countryByCode = Object.fromEntries(countries.map((c) => [c.code, c])) as Record<CountryCode, Country>;

export const courses = [
  "Information Technology",
  "Business Administration (MBA)",
  "Nursing & Health",
  "Engineering",
  "Accounting & Finance",
  "Social Work",
  "Arts & Education",
  "Hospitality & Tourism",
];

export const visaTypes = [
  {
    slug: "student",
    title: "Student Visa",
    text: "From university offer to CAS, I-20 or CoE, we prepare your file, finances and statement of purpose.",
  },
  {
    slug: "business",
    title: "Business Visa",
    text: "Documentation and appointment support for meetings, conferences and short business trips abroad.",
  },
  {
    slug: "working",
    title: "Working Visa",
    text: "Guidance on skilled-worker and post-study work routes, eligibility checks and employer documents.",
  },
  {
    slug: "job",
    title: "Job Visa",
    text: "Help with job-offer based applications, contract verification and the full lodgement process.",
  },
] as const;

export const processSteps = [
  { title: "Complete Online Form", text: "Tell us your goals, academics and preferred country in a few minutes." },
  { title: "Documents & Payments", text: "We list exactly what you need and you pay securely via Fonepay, eSewa or Khalti." },
  { title: "Direct Interview Guidance", text: "One-to-one mock interviews so you walk in prepared and confident." },
  { title: "Receive Visa", text: "We track your application until the visa is in your hands, then help you fly." },
];

export const visaHighlights = [
  { title: "Direct Interviews", text: "Face-to-face preparation with counsellors who know each embassy's questions." },
  { title: "Faster Processing", text: "Complete, checked files the first time, so there are no avoidable delays." },
  { title: "Visa Assistance", text: "Support at every step, from forms and biometrics to pre-departure." },
  { title: "Cost-Effective", text: "Transparent fees with no hidden charges, and guidance on scholarships." },
];

export const flagUrl = (code: CountryCode, width = 640) => `https://flagcdn.com/w${width}/${code}.png`;

/** Visa page FAQ. The same text is shown on the page and given to search
 *  engines as FAQPage structured data, so keep answers factual. */
export type Faq = { q: string; a: string; link?: { href: string; label: string } };

export const visaFaqs: Faq[] = [
  {
    q: "Which countries do you help with student visas?",
    a: "We help Nepali students with student visas for the United Kingdom, the USA, Australia, Canada and India, from choosing a course and university to lodging the visa application.",
    link: { href: "/abroad", label: "Compare study destinations" },
  },
  {
    q: "Is the first consultation free?",
    a: "Yes. Your first consultation is free, at our office in Lokanthali, Bhaktapur, or by sending an enquiry online.",
    link: { href: "/contact", label: "Book a free consultation" },
  },
  {
    q: "What documents do I need for a student visa?",
    a: "It depends on the country, but most applications need a valid passport, an offer from your university (a CAS for the UK, an I-20 for the USA or a CoE for Australia), academic certificates and transcripts, English test results and proof that you can pay your fees and living costs. We give you a checklist for your exact visa.",
    link: { href: "/tools/document-checklist", label: "Open the free document checklist" },
  },
  {
    q: "How much money do I need to show for a student visa?",
    a: "Each country sets its own rules. You usually need to show your unpaid tuition fees plus a set amount for living costs, held for a minimum period. Our free funding calculator works this out for UK and Australian student visas, in Nepali rupees too.",
    link: { href: "/tools/funding-calculator", label: "Use the funding calculator" },
  },
  {
    q: "How long does a student visa take?",
    a: "Processing times are set by each embassy or immigration department and change through the year. Apply as soon as you have your CAS, I-20 or CoE; we check the current official processing times for your country when we prepare your file.",
  },
  {
    q: "Do you help with visa interviews?",
    a: "Yes. We run one-to-one mock interviews so you know the kind of questions to expect, such as UK pre-CAS and credibility interviews and the US F-1 interview, and can answer them clearly and honestly.",
  },
  {
    q: "Can you guarantee my visa?",
    a: "No one can honestly guarantee a visa: the decision is always made by the embassy or immigration authority. What we do is make sure your application is complete, accurate and well prepared, which gives you the best chance.",
  },
];
