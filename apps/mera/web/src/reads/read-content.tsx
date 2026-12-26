import { Button, Message } from "@marekbleschke/ui";
import type { ReactNode } from "react";
import type { Read } from "./reads";

// A screen's content once its data is read, and until then how the reading is going. A later read
// that fails leaves the content: useSaves deals with it.
export function ReadContent<Data>({ read, loading, failure, children }: {
  read: Read<Data>;
  loading: string;
  failure: string;
  children: (data: Data) => ReactNode;
}) {
  if (read.data !== undefined) return children(read.data);
  if (!read.isFailed) return <Message kind="status">{loading}</Message>;
  return <Message kind="error" actions={<Button onClick={read.retry}>Spróbuj ponownie</Button>}>{failure} Sprawdź połączenie z Merą.</Message>;
}
