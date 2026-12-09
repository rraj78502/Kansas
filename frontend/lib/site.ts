// Business content in one place. Edit here; every page reads from this file.

export const site = {
  name: "Kansas National and International Study Consulting Service",
  legalName: "Kansas National and International Study Consulting Service Pvt. Ltd.",
  shortName: "Kansas Study Consulting",
  url: process.env.NEXT_PUBLIC_SITE_URL ?? "https://kansas.edu.np",
  domain: "kansas.edu.np",
  email: "info.kansasconsulting@gmail.com",
  address: "Lokanthali, Bhaktapur, Nepal",
  copyrightYear: 2024,
  mapEmbed: "https://www.google.com/maps?q=Lokanthali,+Bhaktapur,+Nepal&output=embed",
  // TODO: replace "#" with the real profile / chat links.
  social: {
    facebook: "#",
    messenger: "#",
    whatsapp: "#",
    viber: "#",
    linkedin: "#",
    instagram: "#",
  },
  payments: ["Fonepay", "eSewa", "Khalti"],
} as const;

export type SocialKey = keyof typeof site.social;

export const nav = [
  { href: "/", label: "Home" },
  { href: "/about", label: "About Us" },
  { href: "/abroad", label: "Abroad" },
  { href: "/visa", label: "Visa" },
  { href: "/contact", label: "Contact Us" },
] as const;

/**
 * A student shown under "VISA Granted". `photo` is a path under /public; leave
 * it out to show a coloured circle with the student's initials instead.
 */
export type Student = { name: string; country: CountryCode; course: string; photo?: string };

export const students: Student[] = [
  { name: "Samjhana Niroula", country: "au", course: "Master in Information Technology", photo: "/students/samjhana-niroula.jpg" },
  { name: "Taniya Gautam", country: "gb", course: "Master in Business Administration", photo: "/students/taniya-gautam.jpg" },
  { name: "Urmila Ghimire", country: "ca", course: "PLC Nursing", photo: "/students/urmila-ghimire.jpg" },
  { name: "Lekhnath Niroula", country: "us", course: "Civil Engineering", photo: "/students/lekhnath-niroula.jpg" },
  { name: "Govinda Bhandari", country: "au", course: "Social Work", photo: "/students/govinda-bhandari.jpg" },
  { name: "Anup Parsai", country: "gb", course: "Master of Philosophy", photo: "/students/anup-parsai.jpg" },
  { name: "Rusa Khadka", country: "ca", course: "Art Education", photo: "/students/rusa-khadka.jpg" },
  { name: "Isha Niraula", country: "us", course: "Diploma in Accounting", photo: "/students/isha-niraula.jpg" },
  { name: "Nabin Upadhaya", country: "au", course: "Master of Health Economics, Management and Policy", photo: "/students/nabin-upadhaya.jpg" },
  { name: "Shrawan Thakur", country: "gb", course: "Network Engineering", photo: "/students/shrawan-thakur.jpg" },
  { name: "Anil Dong", country: "ca", course: "Master in Information Technology", photo: "/students/anil-dong.jpg" },
  { name: "Abdes Ray", country: "us", course: "Network Engineering", photo: "/students/abdes-ray.jpg" },
];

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
