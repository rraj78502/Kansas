// What the student portal gets from /api/student/departures.

export type StudentTask = {
  key: string;
  section: string;
  label: string;
  help: string;
  dueDays: number | null;
  dueDate: string | null;
  required: boolean;
  done: boolean;
  byStaff: boolean;
};
export type StudentGuide = { country: string; section: string; body: string; sources: string; checkedOn: string | null };
export type StudentDeparture = {
  id: number;
  country: string;
  city: string;
  flightDate: string | null;
  flightDetails: string;
  arrivalDate: string | null;
  accommodation: string;
  airportPickup: string;
  enrolmentDate: string | null;
  university: string;
  course: string;
  intake: string | null;
  stage: string;
  briefing: { title: string; startsAt: string; place: string; attended: boolean } | null;
  requiredTotal: number;
  requiredDone: number;
  tasks: StudentTask[];
  guide: StudentGuide[];
};
