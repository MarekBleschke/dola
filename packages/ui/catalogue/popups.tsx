import { useState, type ReactNode } from "react";
import { Button, DeletePopup, Dropdown, EditableValue, InlineDelete, Menu, MoreIcon, NumberField, Popup, TextArea, TextField, type TypedNumber } from "../src";
import { englishAmount } from "./formats";

// Holds a value for an example, as an app's screen would.
export function Keep<Value>({ start, children }: { start: Value; children: (value: Value, set: (value: Value) => void) => ReactNode }) {
  const [value, setValue] = useState(start);
  return children(value, setValue);
}

// The app holds the typed text, so that it survives the field being hidden and shown again.
export function KeepTypedExample() {
  const [value, setValue] = useState<TypedNumber>(null);
  const [typed, setTyped] = useState<string>();
  const [shown, setShown] = useState(true);
  return (
    <>
      {shown && <NumberField label="Amount" value={value} onChange={setValue} typed={typed} onTyped={setTyped} format={englishAmount} unit="£"
        error={value === undefined ? "Enter an amount, such as 12.50" : undefined} />}
      <Button onClick={() => setShown(!shown)}>{shown ? "Hide the field" : "Show the field"}</Button>
    </>
  );
}

export function Opener({ label, children }: { label: string; children: (close: () => void) => ReactNode }) {
  return <Keep start={false}>{(open, setOpen) => <><Button onClick={() => setOpen(true)}>{label}</Button>{open && children(() => setOpen(false))}</>}</Keep>;
}

export const categories = [{ value: "home", label: "Home" }, { value: "car", label: "Car" }, { value: "other", label: "Other" }];

export const checkAmount = (value: TypedNumber) => value === undefined ? "Enter an amount, such as 12.50" : value === null ? "Enter an amount" : undefined;

// Every kind of control in one popup, and a second popup opened from it.
function EditBill({ onClose, onSave }: { onClose: () => void; onSave: (name: string) => void }) {
  const [name, setName] = useState("Rent");
  const [amount, setAmount] = useState<TypedNumber>(1200);
  const [category, setCategory] = useState<string | null>("home");
  const [paid, setPaid] = useState<number | null>(300);
  const [notes, setNotes] = useState("");
  const [asking, setAsking] = useState(false);
  const [tried, setTried] = useState(false);
  return (
    <Popup title="Edit: Rent" closeLabel="Close" onClose={onClose}
      onSubmit={() => { if (name && typeof amount === "number") onSave(name); else setTried(true); }}
      actions={<>
        <Button kind="main" type="submit">Save</Button>
        <Button onClick={onClose}>Cancel</Button>
        <InlineDelete label="Delete" question="Delete?" confirmLabel="Yes, delete Rent" cancelLabel="Keep Rent" onDelete={onClose} />
      </>}>
      <TextField label="Name" value={name} onChange={setName} error={tried && !name ? "Enter a name" : undefined} />
      <NumberField label="Amount" value={amount} onChange={setAmount} format={englishAmount} unit="£" hint="Applies from this month" error={tried ? checkAmount(amount) : undefined} />
      <Dropdown label="Category" value={category} onChange={setCategory} options={categories} />
      <div className="flex items-center justify-between">Paid so far<EditableValue label="Paid so far" value={paid} onSave={setPaid} format={englishAmount} unit="£" check={checkAmount} /></div>
      <TextArea label="Notes" value={notes} onChange={setNotes} />
      <Button onClick={() => setAsking(true)}>Delete the whole year</Button>
      {asking && <DeletePopup title="Delete all bills of 2026?" closeLabel="Close" deleteLabel="Delete the year" cancelLabel="Keep the year" onDelete={() => setAsking(false)} onClose={() => setAsking(false)}>This can’t be undone.</DeletePopup>}
    </Popup>
  );
}

// Saving puts the new name on the button, so that a test can see it.
export function EditBillExample() {
  const [name, setName] = useState("Rent");
  return <><Opener label="Edit the bill">{(close) => <EditBill onClose={close} onSave={(next) => { setName(next); close(); }} />}</Opener><span>Saved: {name}</span></>;
}

export function MenuExample() {
  const [open, setOpen] = useState(false);
  const [copies, setCopies] = useState(0);
  return (
    <>
      <Menu label="More for Week 12" icon={<MoreIcon />} actions={[
        { label: "Copy", onSelect: () => setCopies(copies + 1) },
        { label: "Share", onSelect: () => undefined, disabled: true },
        { label: "Delete", kind: "danger", onSelect: () => setOpen(true) },
      ]} />
      <span>Copies: {copies}</span>
      {open && <DeletePopup title="Delete Week 12?" closeLabel="Close" deleteLabel="Delete" cancelLabel="Cancel" onDelete={() => setOpen(false)} onClose={() => setOpen(false)}>Its grocery list goes too.</DeletePopup>}
    </>
  );
}
