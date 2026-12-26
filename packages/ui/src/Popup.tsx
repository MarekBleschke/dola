import { Dialog } from "@base-ui/react/dialog";
import { createContext, useContext, useEffect, useEffectEvent, useRef, useState, type ReactNode, type RefObject } from "react";
import { createPortal } from "react-dom";
import { IconButton } from "./Button";
import { CloseIcon } from "./icons";
import { wrongValue } from "./openValue";
import { typingFields } from "./typingFields";

export type PopupProps = {
  title: string;
  // The spoken label of the ×.
  closeLabel: string;
  // The user asked to close it without saving, with the × or Escape. The app then
  // stops rendering it. A press outside never asks.
  onClose: () => void;
  children?: ReactNode;
  // The field to focus when opening, when a popup starts with typing.
  initialFocus?: RefObject<HTMLElement | null>;
  // The buttons at the bottom: the main one first, then Cancel, then any deletion.
  actions?: ReactNode;
  // Makes the popup a form, sent by Enter in a field or by a submit button in actions.
  // While an EditableValue in it is wrong, the focus goes there instead.
  onSubmit?: () => void;
};

// Tells the app about every popup while it is open, the MonthPicker's own included, so that the
// browser's Back can close it. Called with what closes the popup as its × does, when it opens.
// What it returns is called once the popup is gone. Keep the function the same between renders.
export const PopupOpened = createContext<((close: () => void) => () => void) | undefined>(undefined);

// Where the open popup shows its PopupTop: undefined outside a popup, null until it is there.
const TopPlace = createContext<HTMLElement | null | undefined>(undefined);

// Keeps its children, such as a search field, under the popup's title while the rest scrolls.
// The popup then takes its full height, so that they stay put as the results change. Outside
// a popup they show in place.
export function PopupTop({ children }: { children: ReactNode }) {
  const place = useContext(TopPlace);
  if (place === undefined) return children;
  return place && createPortal(<div data-ui-popup-top className="grid gap-2 pb-3">{children}</div>, place);
}

// A popup that opens later comes later in the page.
function isOnTop(popup: Element | null) {
  return [...document.querySelectorAll("[data-ui-popup] [role=dialog]")].at(-1) === popup;
}

const bodyLook = "grid gap-3.5";

// Open for as long as it is rendered: a sheet on phones, a centred dialog on wide screens.
export function Popup({ title, closeLabel, onClose, children, actions, onSubmit, initialFocus }: PopupProps) {
  const popup = useRef<HTMLDivElement>(null);
  const [topPlace, setTopPlace] = useState<HTMLElement | null>(null);
  // Read while rendering, before the focus moves in.
  const [opener] = useState(() => document.activeElement);
  const onOpened = useContext(PopupOpened);
  const close = useEffectEvent(() => onClose());
  useEffect(() => onOpened?.(() => close()), [onOpened]);
  const body = <>{children}{actions && <div className="flex flex-wrap items-center gap-2 *:data-ui-inline-confirm:ml-auto">{actions}</div>}</>;
  return (
    <Dialog.Root open disablePointerDismissal onOpenChange={(_, details) => {
      // Something inside, such as an edited value, may have used the key, or it is for
      // a popup above this one. Base UI counts the key as used unless it is cancelled.
      if (details.reason === "escape-key" && !details.event.defaultPrevented && isOnTop(popup.current)) onClose();
      else {
        details.cancel();
        // What used it may listen further out, as the sortable list does.
        if (details.event.defaultPrevented) details.allowPropagation();
      }
    }}>
      <Dialog.Portal data-ui-popup>
        <Dialog.Backdrop forceRender className="fixed inset-0 min-h-dvh bg-ui-overlay supports-[-webkit-touch-callout:none]:absolute" />
        <Dialog.Viewport className="fixed inset-0 flex items-end justify-center sm:items-center sm:p-6">
          <Dialog.Popup ref={popup} initialFocus={initialFocus ?? popup} finalFocus={!opener?.matches(typingFields)}
            onKeyDown={(event) => {
              // Base UI stops arrow keys at the dialog. A sortable grip needs them
              // to reach dnd-kit's keyboard sensor on the document.
              if ((event.key === "ArrowUp" || event.key === "ArrowDown") &&
                event.target instanceof Element && event.target.closest("[data-ui-sorting-grip]")) {
                event.preventBaseUIHandler();
              }
            }}
            className="max-h-[90dvh] w-full has-data-ui-popup-top:min-h-[90dvh] overflow-y-auto overscroll-contain rounded-t-2xl border-t border-ui-line bg-ui-panel px-4 pb-[max(1rem,env(safe-area-inset-bottom))] text-ui-content shadow-lg outline-none wrap-anywhere motion-safe:transition-transform motion-safe:duration-200 max-sm:data-starting-style:translate-y-full sm:max-h-full sm:max-w-md sm:has-data-ui-popup-top:min-h-[min(40rem,100%)] sm:rounded-2xl sm:border sm:pb-4">
            <div className="sticky top-0 z-10 bg-ui-panel">
              <div className="-mr-2 flex items-center justify-between gap-3 py-2.5">
                <Dialog.Title className="text-ui-title font-semibold">{title}</Dialog.Title>
                <IconButton label={closeLabel} icon={<CloseIcon />} onClick={onClose} />
              </div>
              <div ref={setTopPlace} />
            </div>
            <TopPlace value={topPlace}>
            {onSubmit
              ? <form noValidate className={bodyLook} onSubmit={(event) => {
                  event.preventDefault();
                  // React would pass it on to a form this popup was opened from.
                  event.stopPropagation();
                  const wrong = event.currentTarget.querySelector<HTMLElement>(`[${wrongValue}]`);
                  if (wrong) wrong.focus();
                  else onSubmit();
                }}>{body}</form>
              : <div className={bodyLook}>{body}</div>}
            </TopPlace>
          </Dialog.Popup>
        </Dialog.Viewport>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
