import { useState } from "react";
import { Button, EditableValue, IconButton, InlineDelete, List, ListSection, Popup, Row, SortableList, SortableRow, TickCircle, TrashIcon, type SortableTexts } from "../src";
import { englishAmount } from "./formats";
import { checkAmount, Opener } from "./popups";

type Item = { id: number; name: string; detail?: string; amount?: number | null; notes?: string };

const textsFor = (items: Item[], noun: string): SortableTexts<number> => {
  const named = (ids: number[]) => ids.length === 1 ? items.find(({ id }) => id === ids[0])?.name : `${ids.length} ${noun}`;
  return {
    instructions: "Press space to lift. Move with the arrow keys, press space to drop, or Escape to cancel.",
    lifted: (ids) => `Lifted ${named(ids)}.`,
    over: (ids, place, count) => `${named(ids)}: place ${place} of ${count}.`,
    dropped: (ids, place, count) => `Dropped ${named(ids)} at place ${place} of ${count}.`,
    cancelled: (ids) => `${named(ids)} stays where it was.`,
  };
};

// An app's own list, with what it last heard shown under it so that a test can see it.
function useItems(start: Item[]) {
  const [items, setItems] = useState(start);
  const [heard, setHeard] = useState<string[]>([]);
  function reorder(ids: number[], moved: number[]) {
    setItems(ids.flatMap((id) => items.filter((item) => item.id === id)));
    setHeard([...heard, moved.join(" ")]);
  }
  return { items, setItems, ids: items.map(({ id }) => id), reorder, note: <p className="text-ui-small text-ui-muted">Moved: {heard.join(", ") || "nothing"}</p> };
}

const bills: Item[] = [
  // An id of 0 has to work like any other.
  { id: 0, name: "Council tax", detail: "Due on the 5th", amount: 140 },
  { id: 1, name: "Electricity", amount: 62.5, notes: "From last month’s meter reading" },
  { id: 2, name: "Broadband", detail: "Until June", amount: null },
  { id: 3, name: "Insurance for the car, the house and everything that is in both of them", detail: "Yearly", amount: 123456789012.34 },
  { id: 4, name: "Swimming", amount: 35 },
];

export function BillsExample() {
  const { items, setItems, ids, reorder, note } = useItems(bills);
  const [opened, setOpened] = useState("nothing");
  return (
    <div className="w-full">
      <ListSection title="Regular bills" notes="5 a month">
        <SortableList ids={ids} onReorder={reorder} texts={textsFor(items, "bills")}>
          {items.map(({ id, name, detail, amount = null, notes }) => (
            <SortableRow key={id} id={id} gripLabel={`Move: ${name}`} name={name} detail={detail} notes={notes} openLabel={`Open: ${name}`} onOpen={() => setOpened(name)}
              value={<EditableValue label={name} value={amount} format={englishAmount} unit="£" check={checkAmount} onSave={(next) => setItems(items.map((item) => item.id === id ? { ...item, amount: next } : item))} />} />
          ))}
        </SortableList>
      </ListSection>
      {note}
      <p className="text-ui-small text-ui-muted">Opened: {opened}</p>
    </div>
  );
}

const groceries: Item[] = [
  { id: 1, name: "Apples", detail: "Week 12" },
  { id: 2, name: "Bread" },
  { id: 3, name: "Cheese", detail: "Week 12" },
  { id: 7, name: "Garlic", detail: "Shakshuka" },
  { id: 4, name: "Dill" },
  { id: 5, name: "Eggs", detail: "Week 12" },
  { id: 6, name: "Flour" },
];

// A grocery list, where checking and selecting are separate. A checked row moves like any
// other until it goes to the cart. Only the rows picked in select mode are a group.
export function GroceryExample({ label, startsSelecting = false }: { label: string; startsSelecting?: boolean }) {
  const { items, ids, reorder, note } = useItems(groceries);
  const [isSelecting, setIsSelecting] = useState(startsSelecting);
  const [picked, setPicked] = useState(startsSelecting ? [2, 5] : []);
  // The one checked last comes first.
  const [checked, setChecked] = useState([3, 7]);
  const [inCart, setInCart] = useState([7]);
  const shown = items.filter(({ id }) => !inCart.includes(id));
  const selected = picked.filter((id) => !checked.includes(id));
  const waiting = checked.filter((id) => !inCart.includes(id));

  function check(id: number) {
    setChecked(checked.includes(id) ? checked.filter((other) => other !== id) : [id, ...checked]);
    setInCart(inCart.filter((other) => other !== id));
  }
  const pick = (id: number) => setPicked(selected.includes(id) ? selected.filter((other) => other !== id) : [...selected, id]);

  // The list knows only the rows it shows. Placing the moved ones after the row above them
  // leaves those in the cart where they are.
  function place(shownIds: number[], moved: number[]) {
    const above = shownIds[shownIds.findIndex((id) => moved.includes(id)) - 1];
    const rest = ids.filter((id) => !moved.includes(id));
    const at = above === undefined ? 0 : rest.indexOf(above) + 1;
    reorder([...rest.slice(0, at), ...shownIds.filter((id) => moved.includes(id)), ...rest.slice(at)], moved);
  }

  return (
    <div className="w-full">
      <div className="flex flex-wrap items-center gap-2 pb-2">
        {isSelecting
          ? <><span className="flex-1 font-semibold">{selected.length} selected</span><Button onClick={() => setIsSelecting(false)}>Done</Button></>
          : <><Button disabled={!waiting.length} onClick={() => setInCart(checked)}>{`Move ${waiting.length} checked to the cart`}</Button><Button onClick={() => { setPicked([]); setIsSelecting(true); }}>Select</Button></>}
      </div>
      <SortableList label={label} ids={shown.map(({ id }) => id)} onReorder={place} onUnchangedDrop={isSelecting ? place : undefined} allowDropOnDisabledRows group={isSelecting ? selected : undefined} texts={textsFor(items, "groceries")}>
        {shown.map(({ id, name, detail }) => {
          if (!isSelecting) return <SortableRow key={id} id={id} trailingGrip gripLabel={`Move: ${name}`} name={name} muted={checked.includes(id)} detail={detail} before={<Tick label={`${name} in the cart`} isOn={checked.includes(id)} onChange={() => check(id)} />} />;
          const isSelected = selected.includes(id);
          const isChecked = checked.includes(id);
          return (
            <SortableRow key={id} id={id} trailingGrip gripLabel={isSelected ? `Move: ${name}` : undefined} name={name} detail={isChecked ? "In the cart" : detail}
              openLabel={`${isSelected ? "Let go" : "Pick"}: ${name}`} onOpen={isChecked ? undefined : () => pick(id)}
              before={<SelectMark label={`Select ${name}`} isOn={isSelected} disabled={isChecked} onChange={() => pick(id)} />} />
          );
        })}
      </SortableList>
      {inCart.length > 0 && <>
        <p className="pt-4 pb-1 font-semibold">In the cart ({inCart.length})</p>
        <List label={`${label}: in the cart`}>
          {checked.flatMap((id) => items.filter((item) => item.id === id && inCart.includes(id))).map(({ id, name, detail }) => <Row key={id} name={name} detail={detail} before={<Tick label={`${name} in the cart`} isOn onChange={() => check(id)} />} />)}
        </List>
      </>}
      {note}
    </div>
  );
}

// What an app may put before a name. A round one with a checkmark is a check.
export function Tick({ label, isOn, onChange }: { label: string; isOn: boolean; onChange: () => void }) {
  return <TickCircle label={label} checked={isOn} onChange={onChange} />;
}

// Square and without a checkmark, so that it can't be taken for a check.
function SelectMark({ label, isOn, disabled, onChange }: { label: string; isOn: boolean; disabled: boolean; onChange: () => void }) {
  return (
    <label className="relative grid size-ui-control shrink-0 place-items-center has-enabled:cursor-pointer">
      <input type="checkbox" aria-label={label} checked={isOn} disabled={disabled} onChange={onChange} className="size-6 appearance-none rounded border-2 border-ui-line-strong checked:border-ui-main focus-visible:outline-2 focus-visible:outline-offset-2 disabled:opacity-30" />
      {isOn && <span className="pointer-events-none absolute size-3 rounded-xs bg-ui-main" />}
    </label>
  );
}

export function SwitchedOffExample({ isWholeList }: { isWholeList: boolean }) {
  const { items, ids, reorder, note } = useItems([{ id: 1, name: "Monday" }, { id: 2, name: "Tuesday" }, { id: 3, name: "Wednesday" }].map((item) => ({ ...item, name: `${item.name}${isWholeList ? "’s lunch" : "’s dinner"}` })));
  return (
    <div className="w-full">
      <SortableList label={isWholeList ? "Lunches" : "Dinners"} disabled={isWholeList} ids={ids} onReorder={reorder} texts={textsFor(items, "meals")}>
        {items.map(({ id, name }) => <SortableRow key={id} id={id} disabled={id === 2} gripLabel={`Move: ${name}`} name={name} />)}
      </SortableList>
      {note}
    </div>
  );
}

// Longer than a phone's screen, in a popup opened from a row, with more under the list.
export function PopupListExample() {
  const { items, ids, reorder, note } = useItems(Array.from({ length: 24 }, (_, index) => ({ id: index + 1, name: `Step ${index + 1}` })));
  return (
    <Opener label="Order the steps">
      {(close) => (
        <Popup title="Steps" closeLabel="Close" onClose={close} actions={<Button kind="main" onClick={close}>Done</Button>}>
          <SortableList label="Steps" ids={ids} onReorder={reorder} texts={textsFor(items, "steps")}>
            {items.map(({ id, name }) => <SortableRow key={id} id={id} gripLabel={`Move: ${name}`} name={name} />)}
          </SortableList>
          {note}
          {Array.from({ length: 12 }, (_, index) => <p key={index}>Something under the list, so that it can scroll past its end.</p>)}
        </Popup>
      )}
    </Opener>
  );
}

export const rowActions = (name: string) => <InlineDelete label={`Delete: ${name}`} icon={<TrashIcon />} question="Delete?" confirmLabel={`Yes, delete ${name}`} cancelLabel={`Keep ${name}`} onDelete={() => undefined} />;

// A press in a popup that a row opened isn't a press on the row.
export function RowPopupExample() {
  const [open, setOpen] = useState(false);
  const { items, ids, reorder, note } = useItems([{ id: 1, name: "Passport" }, { id: 2, name: "Tickets" }]);
  return (
    <div className="w-full">
      <SortableList label="Packing" ids={ids} onReorder={reorder} texts={textsFor(items, "things")}>
        {items.map(({ id, name }) => (
          <SortableRow key={id} id={id} gripLabel={`Move: ${name}`} name={name}
            actions={id === 1 && <><IconButton label="About the passport" icon={<TrashIcon />} onClick={() => setOpen(true)} />{open && <Popup title="Passport" closeLabel="Close" onClose={() => setOpen(false)}>It is in the drawer.</Popup>}</>} />
        ))}
      </SortableList>
      {note}
    </div>
  );
}
