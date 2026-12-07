import type { Metadata } from "next";
import { Start } from "@/components/resume/Start";

export const metadata: Metadata = { title: "Resume review" };

export default function ResumePage() {
  return <Start />;
}
