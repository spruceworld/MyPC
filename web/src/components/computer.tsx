/** White computer silhouette used for the logo and hero. */
export const COMPUTER_PATH =
  "M10 10h44a4 4 0 0 1 4 4v26a4 4 0 0 1-4 4H37v6h7a2.5 2.5 0 0 1 0 5H20a2.5 2.5 0 0 1 0-5h7v-6H10a4 4 0 0 1-4-4V14a4 4 0 0 1 4-4z";

export function Computer({ className = "" }: { className?: string }) {
  return (
    <svg viewBox="4 8 56 49" className={className} aria-hidden>
      <path d={COMPUTER_PATH} fill="currentColor" />
    </svg>
  );
}
