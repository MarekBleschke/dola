import { Button, List, Message, Row, TextArea } from "@marekbleschke/ui";
import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { formatAmount } from "../numbers";
import { useReloadHold } from "../useReloadHold";

export type PastedRow = { name: string; amount?: number | null; unit?: string | null; warnings: { message: string }[] };

// Pasting a list, wherever it is pasted: text goes in, one thing per line, is
// read for a review, and only then added. Grocery lists and recipes both use it,
// each with its own reading and adding.
export function PasteReview<Row extends PastedRow>({ noun, initialText, placeholder, note, cancelLabel, preview, add, onClose }: {
  noun: { one: string; many: string };
  initialText: string;
  placeholder: string;
  note?: string;
  cancelLabel: string;
  preview: (text: string) => Promise<Row[]>;
  add: (text: string, rows: Row[]) => void | Promise<void>;
  onClose: () => void;
}) {
  const [text, setText] = useState(initialText);
  useReloadHold(text.trim() !== "");
  const read = useMutation({ networkMode: "always", retry: false, mutationFn: () => preview(text) });
  const save = useMutation({ networkMode: "always", retry: false, mutationFn: async (rows: Row[]) => { await add(text, rows); }, onSuccess: onClose });
  const rows = read.data;
  const cancel = <Button onClick={onClose}>{cancelLabel}</Button>;

  return <div className="shared-ui grid gap-3 text-ui-body text-ui-content">
    {rows ? <>
      <div className="max-h-[50dvh] overflow-y-auto">
        <List label={`${capitalized(noun.many)} to add`}>
          {rows.map((row, index) => <Row key={index} name={row.name}
            before={row.amount != null && <span className="text-ui-small text-ui-muted tabular-nums">{formatAmount(row.amount, row.unit ?? undefined)} </span>}
            notes={row.warnings.length > 0 && row.warnings.map((warning, warningIndex) => <p key={warningIndex} className="text-ui-danger">{warning.message}</p>)} />)}
        </List>
      </div>
      {note && <p className="text-ui-small text-ui-muted">{note}</p>}
      <div className="flex gap-2">
        <Button disabled={save.isPending} onClick={() => { save.reset(); read.reset(); }}>Back</Button>
        <Button kind="main" disabled={save.isPending || rows.length === 0} onClick={() => save.mutate(rows)}>Add {rows.length} {rows.length === 1 ? noun.one : noun.many}</Button>
        {cancel}
      </div>
      {save.isError && <Message kind="error">{save.error.message}</Message>}
    </> : <div role="form" aria-label="Paste a list" className="grid gap-3">
      <TextArea label="List text" placeholder={placeholder} value={text} onChange={(value) => { setText(value); read.reset(); }}
        hint={`One ${noun.one} per line. Bullets, checkboxes and numbering are removed.`} />
      <div className="flex gap-2">
        <Button disabled={read.isPending || !text.trim()} onClick={() => read.mutate()}>Preview</Button>
        {cancel}
      </div>
      {read.isError && <Message kind="error">{read.error.message}</Message>}
    </div>}
  </div>;
}

function capitalized(word: string) {
  return word.charAt(0).toUpperCase() + word.slice(1);
}
