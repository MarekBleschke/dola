import { Button, Message, Popup, TextField } from "@marekbleschke/ui";
import { useRef, useState } from "react";
import { useReloadHold } from "../useReloadHold";
import { useOfflineStatus } from "../offline/offline";

export function PlanNameSheet({ title, name = "", action, onSave, onClose, saveProblem }: { title: string; name?: string; action: string; onSave: (name: string) => Promise<unknown>; onClose: () => void; saveProblem?: string | null }) {
  const field = useRef<HTMLInputElement>(null);
  const [typed, setTyped] = useState(name);
  const [pending, setPending] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const { offline } = useOfflineStatus();
  useReloadHold(typed !== name || pending);
  async function submit() {
    if (offline || pending || !typed.trim()) return;
    setPending(true);
    try { await onSave(typed.trim()); } catch (error) { setProblem(error instanceof Error ? error.message : "Couldn't save this plan."); }
    finally { setPending(false); }
  }
  return <Popup title={title} closeLabel="Close" onClose={onClose} initialFocus={field} onSubmit={() => void submit()}
    actions={<><Button type="submit" kind="main" disabled={offline || pending || !typed.trim()}>{action}</Button><Button onClick={onClose}>Cancel</Button></>}>
    <TextField ref={field} label="Plan name" value={typed} onChange={setTyped} />
    {offline && <p className="text-ui-small text-ui-muted">Editing needs the server.</p>}
    {(problem || saveProblem) && <Message kind="error">{problem || saveProblem}</Message>}
  </Popup>;
}
