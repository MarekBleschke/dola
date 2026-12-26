import type { ComponentProps } from "react";
import { PasteListContent } from "./PasteListContent";
import { Popup } from "@marekbleschke/ui";

export function PasteList(props: ComponentProps<typeof PasteListContent>) {
  return <Popup title="Paste a list" closeLabel="Close" onClose={props.onClose}>
    <PasteListContent {...props} />
  </Popup>;
}
