import type { Metadata } from "next";
import { Exams } from "./Exams";

export const metadata: Metadata = { title: "Mock exams" };

export default function ExamsPage() {
  return <Exams />;
}
