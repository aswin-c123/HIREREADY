import type { Metadata } from "next";
import { Setup } from "@/components/interview/Setup";

export const metadata: Metadata = { title: "New mock interview" };

export default function NewInterviewPage() {
  return <Setup />;
}
