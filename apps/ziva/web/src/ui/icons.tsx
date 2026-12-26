// Small line icons, drawn in the current text colour. Each is decorative: the
// control it sits in carries the name.
const stroke = { fill: "none", stroke: "currentColor", strokeWidth: 2, strokeLinecap: "round", strokeLinejoin: "round" } as const;

// A stack of cards: a variant group.
export function GroupIcon({ className = "size-5" }: { className?: string }) {
  return <svg aria-hidden="true" viewBox="0 0 20 20" className={className} {...stroke}><rect x="3" y="7" width="11" height="10" rx="1.5" /><path d="M6 4.5h9.5A1.5 1.5 0 0 1 17 6v8" /></svg>;
}
