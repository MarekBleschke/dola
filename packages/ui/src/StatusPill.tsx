import { CheckIcon, WarningIcon } from "./icons";

const kinds = {
  ok: "bg-ui-selected text-ui-content",
  caution: "bg-ui-caution-tint text-ui-caution",
  // Red on the selected colour is too faint in the dark theme.
  danger: "bg-ui-surface text-ui-danger ring-1 ring-ui-line ring-inset",
};

export type StatusPillProps = {
  // A state, such as "Complete" or "Missing: Rent".
  children: string;
  // caution needs attention but blocks nothing. danger is a problem.
  kind: keyof typeof kinds;
};

export function StatusPill({ children, kind }: StatusPillProps) {
  return (
    <span className={`inline-flex max-w-full items-center gap-1.5 rounded-2xl py-0.5 pr-2.5 pl-2 text-ui-small ${kinds[kind]}`}>
      {kind === "ok" ? <CheckIcon size="small" /> : <WarningIcon size="small" />}
      <span className="min-w-0 wrap-anywhere">{children}</span>
    </span>
  );
}
