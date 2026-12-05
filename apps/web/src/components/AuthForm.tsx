"use client";

import Link from "next/link";
import { useActionState } from "react";
import type { FormState } from "@/app/(auth)/actions";
import { LogoMark } from "./Logo";

type Props = {
  mode: "signin" | "register";
  action: (s: FormState, fd: FormData) => Promise<FormState>;
  next?: string;
};

export function AuthForm({ mode, action, next }: Props) {
  const [state, formAction, pending] = useActionState(action, {});
  const reg = mode === "register";
  const f = state.fields ?? {};

  return (
    <main style={{ minHeight: "100vh", display: "grid", placeItems: "center", padding: 32 }}>
      <div style={{ width: "100%", maxWidth: 400 }}>
        <Link href="/" style={{ display: "inline-flex", alignItems: "center", gap: 8, fontSize: 18, fontWeight: 600, marginBottom: 32 }}>
          <LogoMark size={22} />
          HireReady
        </Link>
        <h1 style={{ fontSize: 28, marginBottom: 8 }}>{reg ? "Create your account" : "Sign in"}</h1>
        <p className="ink2" style={{ marginBottom: 24 }}>
          {reg ? "Your dashboard starts at zero in every module." : "Pick up where you left off."}
        </p>

        <button type="button" className="btn" style={{ width: "100%" }} disabled aria-describedby="google-note">
          <svg className="ico" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="9" /><path d="M12 12h8M12 3v18" /></svg>
          Continue with Google
        </button>
        <p id="google-note" className="muted" style={{ fontSize: 13, marginTop: 6 }}>Google sign-in opens once it is configured.</p>

        <div className="muted" style={{ display: "flex", alignItems: "center", gap: 12, margin: "20px 0", fontSize: 13 }}>
          <span style={{ flex: 1, height: 1, background: "var(--color-rule)" }} />
          or with email
          <span style={{ flex: 1, height: 1, background: "var(--color-rule)" }} />
        </div>

        <form
          action={formAction}
          onSubmit={(e) => {
            const tz = e.currentTarget.elements.namedItem("timezone");
            if (tz instanceof HTMLInputElement) tz.value = Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
          }}
          noValidate style={{ display: "flex", flexDirection: "column", gap: 16 }}>
          {next && <input type="hidden" name="next" value={next} />}
          {reg && <input type="hidden" name="timezone" defaultValue="UTC" />}
          {reg && (
            <div className="field">
              <label htmlFor="name">Name</label>
              <input id="name" name="name" className="input" autoComplete="name" defaultValue={state.values?.name} aria-invalid={!!f.name} aria-describedby={f.name ? "name-err" : undefined} required />
              {f.name && <span id="name-err" className="bad" style={{ fontSize: 13 }}>{f.name}</span>}
            </div>
          )}
          <div className="field">
            <label htmlFor="email">Email</label>
            <input id="email" name="email" type="email" className="input" autoComplete="email" defaultValue={state.values?.email} aria-invalid={!!f.email} aria-describedby={f.email ? "email-err" : undefined} required />
            {f.email && <span id="email-err" className="bad" style={{ fontSize: 13 }}>{f.email}</span>}
          </div>
          <div className="field">
            <label htmlFor="password">Password</label>
            <input id="password" name="password" type="password" className="input" autoComplete={reg ? "new-password" : "current-password"} aria-invalid={!!f.password} aria-describedby={f.password ? "password-err" : reg ? "password-hint" : undefined} required minLength={reg ? 8 : undefined} />
            {f.password ? (
              <span id="password-err" className="bad" style={{ fontSize: 13 }}>{f.password}</span>
            ) : reg ? (
              <span id="password-hint" className="muted" style={{ fontSize: 13 }}>At least 8 characters.</span>
            ) : null}
          </div>
          {state.error && (
            <p role="alert" className="bad" style={{ fontSize: 14 }}>{state.error}</p>
          )}
          <button type="submit" className="btn btn-primary btn-lg" disabled={pending} aria-busy={pending}>
            {pending && <span className="spinner" aria-hidden="true" />}
            {reg ? (pending ? "Creating account" : "Create account") : pending ? "Signing in" : "Sign in"}
          </button>
        </form>

        <p className="ink2" style={{ marginTop: 24, fontSize: 14 }}>
          {reg ? "Already have an account? " : "New here? "}
          <Link href={reg ? "/signin" : "/register"} className="tlink" style={{ color: "var(--color-ink)", textDecoration: "underline" }}>
            {reg ? "Sign in" : "Create an account"}
          </Link>
        </p>
      </div>
    </main>
  );
}
