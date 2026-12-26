import { FieldTexts, useFieldIds } from "./fieldShell";
import { NumberInput } from "./numberInput";

type OpenValueProps = {
  label: string;
  unit?: string;
  text: string;
  isWrong: boolean;
  error?: string;
  autoFocus?: boolean;
  onType: (text: string) => void;
  onLeave: () => void;
  onEnter: () => void;
  onEscape: () => void;
};

// Marks a field whose text couldn't be saved, so that a popup isn't sent without it.
export const wrongValue = "data-ui-wrong-value";

// The open field of an EditableValue. Not exported to apps.
export function OpenValue({ label, unit, text, isWrong, error, autoFocus, onType, onLeave, onEnter, onEscape }: OpenValueProps) {
  const { ids, described } = useFieldIds({ unit, error });
  return (
    <div className="grid w-40 max-w-full gap-1 text-right wrap-anywhere">
      <NumberInput ids={ids} unit={unit} aria-label={label} autoFocus={autoFocus} value={text} {...described} aria-invalid={isWrong || undefined} {...{ [wrongValue]: isWrong || undefined }}
        onFocus={(event) => event.currentTarget.select()}
        onType={onType}
        onBlur={onLeave}
        onKeyDown={(event) => {
          if (event.nativeEvent.isComposing || (event.key !== "Enter" && event.key !== "Escape")) return;
          // The key is used here: it neither submits a form nor closes a popup.
          event.preventDefault();
          if (event.key === "Enter") onEnter();
          else onEscape();
        }} />
      <FieldTexts ids={ids} error={error} />
    </div>
  );
}
