import type { Metadata } from "next";
import { Exams } from "@/components/practice/Exams";

export const metadata: Metadata = { title: "Mock exams" };

export default function ExamsPage() {
  return <Exams mod="aptitude" />;
}
