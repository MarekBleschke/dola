import { Message } from "@marekbleschke/ui";

type Props = {
  // Back or Forward was held back, and the user hasn't pressed anything since.
  isHeldBack: boolean;
  // Mera still doesn't have every change.
  busy: boolean;
};

// Says why Back or Forward stayed on the screen, and then when the user can leave. Over the content,
// as the user can be anywhere on the screen and nothing may move under a press.
export function HeldBackNotice({ isHeldBack, busy }: Props) {
  return (
    <div className={isHeldBack ? "pointer-events-none fixed inset-x-3 bottom-[max(1rem,env(safe-area-inset-bottom))] z-50 mx-auto max-w-lg rounded-xl border border-ui-line bg-ui-panel px-4 py-1 shadow-lg" : "absolute"}>
      <Message kind="status">
        {isHeldBack && (busy ? "Zmiana nie jest jeszcze zapisana, więc zostajesz na tym ekranie." : "Możesz już opuścić ekran.")}
      </Message>
    </div>
  );
}
