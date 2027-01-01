import { Computer } from "./computer";

export function Logo({ className = "" }: { className?: string }) {
  return (
    <span className={`inline-flex items-center gap-2 font-semibold tracking-tight ${className}`}>
      <Computer className="h-5 w-auto text-white" />
      MyPC
    </span>
  );
}
