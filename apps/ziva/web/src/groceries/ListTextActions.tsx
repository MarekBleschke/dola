import { Button, Message } from "@marekbleschke/ui";
import { useState } from "react";
import { groceryListText, hasItems, type GroceryListTextInput } from "./groceryListText";

// Whether the browser offers its share sheet for plain text.
function canShareText() {
  if (typeof navigator.share !== "function") return false;
  return typeof navigator.canShare !== "function" || navigator.canShare({ title: "", text: "" });
}

function reason(error: unknown, fallback: string) {
  return error instanceof Error && error.message ? error.message : fallback;
}

// The ways a grocery list leaves ziva as text, all on this device: nothing here
// contacts the server, so they work offline.
export function ListTextActions({ list }: { list: GroceryListTextInput }) {
  const [result, setResult] = useState<{ copied: true } | { error: string }>();
  const [shareable] = useState(canShareText);
  const empty = !hasItems(list);
  async function share() {
    setResult(undefined);
    try {
      await navigator.share({ title: list.name, text: groceryListText(list) });
    } catch (error) {
      // Closing the share sheet without choosing anything isn't a failure.
      if (error instanceof DOMException && error.name === "AbortError") return;
      setResult({ error: reason(error, "Couldn't share the list.") });
    }
  }
  async function copy() {
    setResult(undefined);
    try {
      if (!("clipboard" in navigator)) throw new Error("This browser doesn't allow copying here.");
      await navigator.clipboard.writeText(groceryListText(list));
      setResult({ copied: true });
    } catch (error) {
      setResult({ error: reason(error, "Couldn't copy the list.") });
    }
  }
  return <div className="grid gap-2">
    {shareable && <Button disabled={empty} onClick={() => void share()}>Share list</Button>}
    <Button disabled={empty} onClick={() => void copy()}>Copy list</Button>
    {empty && <Message kind="status">{shareable ? "The list has no items to share or copy." : "The list has no items to copy."}</Message>}
    {result && "copied" in result && <Message kind="status">List copied.</Message>}
    {result && "error" in result && <Message kind="error">{result.error}</Message>}
  </div>;
}
