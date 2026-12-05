"use server";

import { AuthError } from "next-auth";
import { internalAuth, signIn } from "@/auth";

export type FormState = { error?: string; fields?: Record<string, string>; values?: Record<string, string> };

function safeNext(v: FormDataEntryValue | null): string {
  const s = typeof v === "string" ? v : "";
  return s.startsWith("/") && !s.startsWith("//") ? s : "/dashboard";
}

async function signInWith(email: string, password: string, next: string): Promise<FormState | undefined> {
  try {
    await signIn("credentials", { email, password, redirectTo: next });
  } catch (e) {
    if (e instanceof AuthError) {
      const code = (e as AuthError & { code?: string }).code;
      if (code === "rate_limited") return { error: "Too many attempts. Wait 15 minutes, then try again.", values: { email } };
      return { error: "That email and password do not match.", values: { email } };
    }
    throw e; // the success redirect is thrown, and must propagate
  }
}

export async function signInAction(_: FormState, fd: FormData): Promise<FormState> {
  const email = String(fd.get("email") ?? "").trim();
  const password = String(fd.get("password") ?? "");
  if (!email || !password) return { error: "Enter your email and password.", values: { email } };
  return (await signInWith(email, password, safeNext(fd.get("next")))) ?? {};
}

export async function registerAction(_: FormState, fd: FormData): Promise<FormState> {
  const name = String(fd.get("name") ?? "").trim();
  const email = String(fd.get("email") ?? "").trim();
  const password = String(fd.get("password") ?? "");
  const timezone = String(fd.get("timezone") ?? "UTC") || "UTC";
  const values = { name, email };
  const fields: Record<string, string> = {};
  if (!name) fields.name = "Enter your name.";
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) fields.email = "Enter a valid email address.";
  if (password.length < 8) fields.password = "Use at least 8 characters.";
  if (password.length > 128) fields.password = "Use 128 characters or fewer.";
  if (Object.keys(fields).length) return { fields, values };

  let res: Response;
  try {
    res = await internalAuth("register", { name, email, password, timezone });
  } catch {
    return { error: "The server is not reachable right now. Try again in a minute.", values };
  }
  if (res.status === 409) return { fields: { email: "An account with this email already exists. Sign in instead." }, values };
  if (!res.ok) {
    const j = (await res.json().catch(() => ({}))) as { error?: { message?: string } };
    return { error: j.error?.message ?? "Could not create the account.", values };
  }
  return (await signInWith(email, password, "/dashboard")) ?? {};
}
