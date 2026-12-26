"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense } from "react";
import InvoiceEditor from "@/components/admin/invoicing/InvoiceEditor";

export default function NewInvoicePage() {
  return (
    <Suspense fallback={<div className="loading">Loading…</div>}>
      <NewInvoice />
    </Suspense>
  );
}

function NewInvoice() {
  const params = useSearchParams();
  const router = useRouter();
  const applicationId = Number(params.get("application")) || null;
  const enquiryId = Number(params.get("enquiry")) || null;
  const partnerId = Number(params.get("partner")) || null;
  const kind = partnerId || (!applicationId && !enquiryId) ? "commission" : "client";
  return (
    <>
      <Link href="/admin/invoices" className="back-link">
        ← Invoices
      </Link>
      <div className="admin-head">
        <div>
          <h1>New invoice</h1>
          <p>
            It stays a draft until you issue it. {kind === "commission" && !applicationId && "To invoice a student, start from their application or enquiry."}
          </p>
        </div>
      </div>
      <InvoiceEditor
        initial={{
          kind,
          partnerId,
          applicationId,
          enquiryId,
          commissionId: null,
          scheduleIds: [],
          billTo: "",
          currency: kind === "client" ? "NPR" : "",
          dueDate: null,
          taxLabel: "",
          taxPercent: 0,
          discount: 0,
          notes: "",
          internalNote: "",
          items: [{ description: "", quantity: 1, unitAmount: 0 }],
        }}
        onSaved={(id) => router.push(`/admin/invoices/${id}`)}
      />
    </>
  );
}
