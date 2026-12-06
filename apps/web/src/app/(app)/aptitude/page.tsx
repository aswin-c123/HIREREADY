import type { Metadata } from "next";
import { Home } from "@/components/practice/Home";

export const metadata: Metadata = { title: "Aptitude" };

export default function AptitudePage() {
  return <Home mod="aptitude" />;
}
