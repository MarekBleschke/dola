import { Button, Checkbox, EditableValue, Popup } from "@marekbleschke/ui";
import { plnFormat, plnUnit, unreadableRowAmount } from "../amounts/amount";

// What the user changed in a row.
type Choice = { grosz?: number; isChosen?: boolean };

// Planned amounts offered for entries that have none yet.
export type Suggestions = { rows: { id: string; name: string; offeredGrosz: number; choice: Choice }[] };

export const planFillTitle = "Uzupełnij według planu";

// The user changes and chooses the amounts, which are then saved together. They are the
// screen's, so that they outlive the popup.
export function SuggestionsPopup({ suggestions: { rows: offered }, onChange, onConfirm, onClose }: {
  suggestions: Suggestions;
  onChange: (id: string, choice: Choice) => void;
  onConfirm: (amounts: { entryId: string; amountGrosz: number }[]) => void;
  onClose: () => void;
}) {
  // Every planned amount is chosen until the user says otherwise.
  const rows = offered.map(({ id, name, offeredGrosz, choice }) => ({ id, name, grosz: offeredGrosz, isChosen: true, ...choice }));
  const chosen = rows.filter(({ isChosen }) => isChosen);
  return (
    <Popup title={planFillTitle} closeLabel="Zamknij" onClose={onClose}
      onSubmit={() => {
        if (chosen.length > 0) onConfirm(chosen.map(({ id, grosz }) => ({ entryId: id, amountGrosz: grosz })));
      }}
      actions={<>
        <Button kind="main" type="submit" disabled={chosen.length === 0}>Zatwierdź wybrane sugestie</Button>
        <Button onClick={onClose}>Anuluj</Button>
      </>}>
      <p className="text-ui-small text-ui-muted">Kwoty planowane. Możesz zmienić kwoty przed zatwierdzeniem.</p>
      <div>
        {rows.map(({ id, name, grosz, isChosen }) => (
          <div key={id} className="flex items-center gap-2 border-b border-ui-line py-0.5">
            <div className="min-w-0 flex-1"><Checkbox label={name} checked={isChosen} onChange={(checked) => onChange(id, { isChosen: checked })} /></div>
            <EditableValue label={`Kwota: ${name}`} value={grosz} format={plnFormat} unit={plnUnit}
              check={(value) => typeof value === "number" ? undefined : unreadableRowAmount} onSave={(value) => onChange(id, { grosz: value ?? grosz })} />
          </div>
        ))}
      </div>
    </Popup>
  );
}
