import type { ReactNode } from "react";
import { WarningIcon } from "./icons";

const looks = {
  status: "text-ui-muted",
  error: "text-ui-danger",
  caution: "text-ui-caution",
  empty: "flex-col py-6 text-center text-ui-muted",
};

export type MessageProps = {
  // status is how something is going. error is what is wrong and what to do next. caution
  // needs attention but blocks nothing. All three are announced. empty is what a list says in place of its rows.
  kind: keyof typeof looks;
  // Keep a status on the page with nothing in it until there is something to say, as
  // some screen readers miss one that comes with its text.
  children?: ReactNode;
  // Buttons, such as one that tries again.
  actions?: ReactNode;
};

const roles = { status: "status", error: "alert", caution: "alert", empty: undefined };

export function Message({ kind, children, actions }: MessageProps) {
  return (
    <div role={roles[kind]} className="w-full text-ui-label">
      {children && (
        <div className={`flex flex-wrap items-center gap-x-3 gap-y-2 py-2 ${looks[kind]}`}>
          <div className="flex min-w-0 items-start gap-2 wrap-anywhere">{(kind === "error" || kind === "caution") && <WarningIcon />}<div className="min-w-0">{children}</div></div>
          {actions}
        </div>
      )}
    </div>
  );
}
