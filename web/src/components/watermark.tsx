/** Licensing mark, fixed at the bottom centre of every page. */
export function Watermark() {
  return (
    <div
      aria-label="© Aarit Poddar, @iblameaarit"
      className="pointer-events-none fixed inset-x-0 bottom-[max(0.5rem,env(safe-area-inset-bottom))] z-40 select-none text-center text-[11px] tracking-wide text-white/45"
    >
      © 2027 Aarit Poddar · @iblameaarit
    </div>
  );
}
