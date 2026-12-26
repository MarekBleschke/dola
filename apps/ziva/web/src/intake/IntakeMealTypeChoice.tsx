import { Dropdown } from "@marekbleschke/ui";
import type { IntakeDay } from "./intakeData";

type MealTypeGroup = IntakeDay["mealTypes"][number];

export function MealTypeChoice({ value, mealTypes, error, disabled, onChange }: { value: number; mealTypes: MealTypeGroup[]; error?: string; disabled: boolean; onChange: (mealTypeId: number) => void }) {
  return <Dropdown label="Meal type" value={value} error={error} disabled={disabled}
    options={mealTypes.map((group) => ({ value: group.mealTypeId, label: group.name }))} onChange={onChange} />;
}
