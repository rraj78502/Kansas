"use client";

import ChangePasswordForm from "@/components/admin/ChangePasswordForm";
import { useAdmin } from "@/components/admin/AdminShell";

export default function AccountPage() {
  const { user } = useAdmin();
  return (
    <>
      <div className="admin-head">
        <div>
          <h1>My account</h1>
          <p>
            Signed in as {user.name} ({user.email}) · Role: <strong>{user.role}</strong>
          </p>
        </div>
      </div>
      <ChangePasswordForm />
    </>
  );
}
