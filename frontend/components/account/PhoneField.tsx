"use client";

import { normalizePhone, phoneError, phoneHint } from "@/lib/student";

type Props = { value: string; onChange: (v: string) => void; error?: string; onError: (e: string) => void; autoFocus?: boolean };

/** Mobile number input that checks the format when the field is left. */
export default function PhoneField({ value, onChange, error, onError, autoFocus }: Props) {
  return (
    <label>
      Mobile number
      <input
        type="tel"
        inputMode="tel"
        autoComplete="tel"
        value={value}
        autoFocus={autoFocus}
        placeholder="98XXXXXXXX"
        maxLength={24}
        onChange={(e) => {
          onChange(e.target.value);
          if (error && normalizePhone(e.target.value)) onError("");
        }}
        onBlur={() => value.trim() && !normalizePhone(value) && onError(phoneError)}
        aria-invalid={!!error}
        aria-describedby="phone-hint"
        required
      />
      <small id="phone-hint">{phoneHint}</small>
      {error && <span className="field-error">{error}</span>}
    </label>
  );
}
