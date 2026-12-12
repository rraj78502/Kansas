"use client";

import { createContext, useCallback, useContext, useEffect, useState } from "react";
import { studentApi, type StudentAccount } from "@/lib/student";

type Ctx = { student: StudentAccount | null; setStudent: (s: StudentAccount) => void; reload: () => void };
const AccountContext = createContext<Ctx>({ student: null, setStudent: () => {}, reload: () => {} });

export function useAccount() {
  return useContext(AccountContext);
}

/** Loads the signed-in student; signed-out visitors are sent to /account/login. */
export default function AccountProvider({ children }: { children: React.ReactNode }) {
  const [student, setStudent] = useState<StudentAccount | null>(null);
  const load = useCallback(() => {
    studentApi<{ student: StudentAccount }>("/me")
      .then((d) => {
        if (!d.student.phone && !d.student.impersonatedBy) {
          // Google sign-ups add a mobile number before using the portal.
          const here = window.location.pathname + window.location.search;
          window.location.replace(`/account/complete?next=${encodeURIComponent(here)}`);
          return;
        }
        setStudent(d.student);
      })
      .catch(() => {});
  }, []);
  useEffect(load, [load]);
  if (!student) {
    return (
      <div className="account-loading" aria-busy="true">
        <span className="spinner" /> Loading your account…
      </div>
    );
  }
  return <AccountContext.Provider value={{ student, setStudent, reload: load }}>{children}</AccountContext.Provider>;
}
