import type { Metadata } from "next";
import { Home } from "@/components/practice/Home";

export const metadata: Metadata = { title: "Core CS" };

export default function CoreCSPage() {
  return <Home mod="core-cs" />;
}
