import type { Metadata } from "next";
import { Dashboard } from "./dashboard";

export const metadata: Metadata = { title: "Devices · MyPC" };

// The dashboard is a live client view; the static shell renders instantly and
// data streams in over Supabase (the proxy has already checked the session).
export default function DashboardPage() {
  return <Dashboard />;
}
