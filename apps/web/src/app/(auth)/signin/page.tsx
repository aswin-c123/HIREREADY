import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { auth } from "@/auth";
import { AuthForm } from "@/components/AuthForm";
import { signInAction } from "../actions";

export const metadata: Metadata = { title: "Sign in" };

export default async function SignInPage({ searchParams }: PageProps<"/signin">) {
  if (await auth()) redirect("/dashboard");
  const { next } = await searchParams;
  return <AuthForm mode="signin" action={signInAction} next={typeof next === "string" ? next : undefined} />;
}
