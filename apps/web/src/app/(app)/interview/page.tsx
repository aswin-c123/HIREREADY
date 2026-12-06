import type { Metadata } from "next";
import { InterviewHome } from "@/components/interview/Home";

export const metadata: Metadata = { title: "Mock interview" };

export default function InterviewPage() {
  return <InterviewHome />;
}
