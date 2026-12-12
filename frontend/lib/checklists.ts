// Document checklists. Item ids are stored when a signed-in student ticks them,
// so never rename an id; add new ones instead.

export type ChecklistItem = { id: string; label: string; note?: string };
export type ChecklistPhase = { title: string; items: ChecklistItem[] };
export type Checklist = { key: "uk" | "au"; name: string; flag: string; source: { name: string; url: string }; phases: ChecklistPhase[] };

export const checklists: Checklist[] = [
  {
    key: "uk",
    name: "United Kingdom: Student visa",
    flag: "gb",
    source: { name: "GOV.UK: Student visa", url: "https://www.gov.uk/student-visa/documents-youll-need-to-apply" },
    phases: [
      {
        title: "For your offer and CAS",
        items: [
          { id: "offer-letter", label: "Unconditional offer letter from the university" },
          { id: "academic-docs", label: "Academic certificates and transcripts", note: "Original documents, plus certified translations if not in English." },
          { id: "english-test", label: "English test result", note: "The test your university accepts, e.g. IELTS for UKVI, PTE or the university's own test." },
          { id: "deposit-receipt", label: "Tuition deposit payment receipt" },
          { id: "bank-statement", label: "Bank statement showing course fees and living costs", note: "Held for 28 days in a row. Use our funding calculator." },
          { id: "precas-interview", label: "Pre-CAS (credibility) interview passed" },
          { id: "cas", label: "Confirmation of Acceptance for Studies (CAS) received" },
        ],
      },
      {
        title: "For your visa application",
        items: [
          { id: "passport", label: "Valid passport", note: "With a blank page for your visa." },
          { id: "tb-test", label: "Tuberculosis (TB) test certificate", note: "Required for applicants from Nepal; use an approved clinic." },
          { id: "funds-evidence", label: "Financial evidence ready", note: "Bank statements or loan letter matching your CAS." },
          { id: "sponsor-docs", label: "Sponsor documents", note: "Relationship proof and income sources, if someone else is paying." },
          { id: "atas", label: "ATAS certificate, if your course needs one" },
          { id: "ihs-paid", label: "Immigration Health Surcharge (IHS) paid" },
          { id: "visa-fee", label: "Visa application fee paid" },
          { id: "biometrics", label: "Biometrics appointment booked and attended" },
        ],
      },
      {
        title: "Before you fly",
        items: [
          { id: "accommodation", label: "Accommodation arranged" },
          { id: "travel-booked", label: "Flights booked and travel insurance arranged" },
        ],
      },
    ],
  },
  {
    key: "au",
    name: "Australia: Student visa (subclass 500)",
    flag: "au",
    source: { name: "Department of Home Affairs: Student visa", url: "https://immi.homeaffairs.gov.au/visas/getting-a-visa/visa-listing/student-500" },
    phases: [
      {
        title: "For your offer and CoE",
        items: [
          { id: "offer-letter", label: "Offer letter accepted" },
          { id: "academic-docs", label: "Academic certificates and transcripts" },
          { id: "english-test", label: "English test result (IELTS, PTE, TOEFL or other accepted test)" },
          { id: "tuition-paid", label: "Tuition deposit paid" },
          { id: "coe", label: "Confirmation of Enrolment (CoE) received" },
        ],
      },
      {
        title: "For your visa application",
        items: [
          { id: "passport", label: "Valid passport" },
          { id: "gs-answers", label: "Genuine Student (GS) answers written", note: "Your own words about your study plans; practise them in interview practice." },
          { id: "funds-evidence", label: "Evidence of funds for tuition, living costs and travel" },
          { id: "oshc", label: "Overseas Student Health Cover (OSHC) bought" },
          { id: "health-exam", label: "Health examination done, if asked" },
          { id: "police-check", label: "Police certificate, if asked" },
          { id: "visa-fee", label: "Visa application fee paid" },
          { id: "biometrics", label: "Biometrics given, if asked" },
        ],
      },
      {
        title: "Before you fly",
        items: [
          { id: "accommodation", label: "Accommodation arranged" },
          { id: "travel-booked", label: "Flights booked" },
        ],
      },
    ],
  },
];
