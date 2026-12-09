// Options for the free visa eligibility check. Keys must match
// backend/internal/api/visacheck.go.
export const vcOptions = {
  qualification: [
    ["see", "SEE / SLC"],
    ["plus2", "+2 / A-Level"],
    ["diploma", "Diploma"],
    ["bachelor", "Bachelor's degree"],
    ["master", "Master's degree"],
    ["other", "Other"],
  ],
  englishTest: [
    ["none", "Not taken yet"],
    ["ielts", "IELTS"],
    ["pte", "PTE Academic"],
    ["toefl", "TOEFL iBT"],
    ["duolingo", "Duolingo English Test"],
  ],
  country: [
    ["uk", "United Kingdom"],
    ["au", "Australia"],
    ["ca", "Canada"],
    ["us", "USA"],
    ["in", "India"],
  ],
  level: [
    ["bachelor", "Bachelor's"],
    ["master", "Master's"],
    ["diploma", "Diploma"],
  ],
  budget: [
    ["lt20", "Under NPR 20 lakh"],
    ["20-35", "NPR 20–35 lakh"],
    ["35-50", "NPR 35–50 lakh"],
    ["gt50", "Over NPR 50 lakh"],
    ["unsure", "Not sure yet"],
  ],
  intake: [
    ["3m", "Within 3 months"],
    ["6m", "In 3–6 months"],
    ["12m", "In 6–12 months"],
    ["later", "More than a year from now"],
    ["unsure", "Not sure yet"],
  ],
  heardFrom: [
    ["facebook", "Facebook"],
    ["instagram", "Instagram"],
    ["tiktok", "TikTok"],
    ["youtube", "YouTube"],
    ["google", "Google search"],
    ["friend", "Friend or family"],
    ["walkin", "Walked past the office"],
    ["other", "Other"],
  ],
} as const satisfies Record<string, readonly (readonly [string, string])[]>;
