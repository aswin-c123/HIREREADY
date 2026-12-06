import type { Metadata } from "next";
import { Home } from "./Home";

export const metadata: Metadata = { title: "Aptitude" };

export default function AptitudePage() {
  return <Home />;
}
