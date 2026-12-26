import { keepPreviousData, queryOptions, useQuery, useQueryClient } from "@tanstack/react-query";
import { Message, TextField } from "@marekbleschke/ui";
import { useEffect, useRef, useState } from "react";
import { api } from "../api/client";
import { useReloadHold } from "../useReloadHold";
import { newRow, type IngredientRow } from "./recipeDraft";

const typingPause = 150;

// Parsing depends on nothing but the line, so an answer never goes stale, and
// Enter reuses the one the preview already fetched.
function parsedLine(line: string) {
  return queryOptions({
    queryKey: ["parsed-ingredient", line],
    networkMode: "always",
    queryFn: async () => {
      const { data, error } = await api.POST("/ingredients/parse", { body: { line } });
      if (error) throw error;
      return data;
    },
    staleTime: Infinity,
    retry: false,
  });
}

function useSettled(value: string) {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), typingPause);
    return () => clearTimeout(timer);
  }, [value]);
  return settled;
}

function PreviewField({ label, children }: { label: string; children: string | number }) {
  return (
    <div className="flex gap-1">
      <dt className="text-ui-muted">{label}</dt>
      <dd className="font-medium">{children}</dd>
    </div>
  );
}

// Pasting several lines into quick add hands them to onPasteList, to review as
// a pasted list, the way the grocery list's quick add does.
export function IngredientQuickAdd({ onAdd, onPasteList }: { onAdd: (row: IngredientRow) => void; onPasteList: (text: string) => void }) {
  const queryClient = useQueryClient();
  const [line, setLine] = useState("");
  const [enterFailed, setEnterFailed] = useState(false);
  const settled = useSettled(line.trim());
  const parsed = useQuery({
    ...parsedLine(settled),
    enabled: settled !== "",
    placeholderData: keepPreviousData,
  });
  // One line at a time, so rows land in the order they were entered however
  // quickly the next line follows.
  const adding = useRef(Promise.resolve());

  const blank = line.trim() === "";
  // A line that was typed and not yet added to the recipe is lost by a reload.
  useReloadHold(!blank);
  const preview = blank ? undefined : parsed.data;

  function add() {
    if (blank) return;
    const entered = line;
    setLine("");
    setEnterFailed(false);
    adding.current = adding.current.then(async () => {
      try {
        const { ingredient, warnings } = await queryClient.fetchQuery(parsedLine(entered.trim()));
        onAdd(
          newRow({
            amount: String(ingredient.amount),
            unit: ingredient.unit ?? "",
            name: ingredient.name,
            warnings: warnings.map(({ message }) => message),
          }),
        );
      } catch {
        setLine((current) => (current === "" ? entered : current));
        setEnterFailed(true);
      }
    });
  }

  return (
    <div className="text-ui-small">
      <TextField label="Quick add" placeholder="500ml milk" value={line} onChange={(value) => {
        setLine(value);
        setEnterFailed(false);
      }}
        onPaste={(event) => {
          const pasted = event.clipboardData.getData("text/plain");
          if (!/[\r\n]/.test(pasted.trim())) return;
          event.preventDefault();
          onPasteList(pasted);
        }}
        onEnter={add}
      />
      <div aria-live="polite">
        <div role="group" aria-label="Stored as">
          {preview && (
            <dl className="mt-1 flex gap-3">
              <PreviewField label="Amount">{preview.ingredient.amount}</PreviewField>
              {preview.ingredient.unit && <PreviewField label="Unit">{preview.ingredient.unit}</PreviewField>}
              <PreviewField label="Name">{preview.ingredient.name}</PreviewField>
            </dl>
          )}
        </div>
        {preview?.warnings.map(({ code, message }) => (
          <p key={code} className="mt-1 text-ui-caution">
            {message}
          </p>
        ))}
      </div>
      {(enterFailed || (parsed.isError && !blank)) && (
        <Message kind="error">
          Couldn't read that line.
        </Message>
      )}
    </div>
  );
}
