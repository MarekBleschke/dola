import { useState, type ReactNode } from "react";
import * as ui from "../src";
import { englishAmount, englishNumber, polishAmount } from "./formats";
import { OpenValue } from "../src/openValue";
import { BillsExample, GroceryExample, PopupListExample, rowActions, RowPopupExample, SwitchedOffExample, Tick } from "./lists";
import { MenuBarExample, Screen } from "./screens";
import { categories, checkAmount, EditBillExample, Keep, KeepTypedExample, MenuExample, Opener } from "./popups";

const { Button, CalendarIcon, Checkbox, ChipGroup, CloseIcon, CopyIcon, DeletePopup, Dropdown, EditableValue, FillIcon, HandIcon, IconButton, InlineConfirm, InlineDelete, List, ListSection, Menu, Message, MonthPicker, MoreIcon, NumberField, PencilIcon, PlusIcon, Popup, Row, ScaleIcon, StatusPill, SummaryCard, TextArea, TextField, TextLink, TickCircle, TrashIcon, UndoIcon, ValueButton, WalletIcon } = ui;

function QuickEntryExample() {
  const [text, setText] = useState("");
  const [entered, setEntered] = useState("");
  return <TextField label="Quick entry" value={text} onChange={setText} onEnter={() => { setEntered(text); setText(""); }}
    hint={entered ? `Entered: ${entered}` : "Press Enter to add this line."} />;
}

const long = "A name so long that it can’t fit on one line of a phone, with Donaudampfschifffahrtsgesellschaftskapitänsmütze in it";
const ignore = () => undefined;
const months = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"].map((name, index) => ({ value: index + 1, label: name.slice(0, 3), spokenLabel: name }));
const checkPolish = (value: ui.TypedNumber) => value === undefined ? "Wpisz kwotę, np. 12,50" : undefined;

type Exported = keyof typeof ui;
type IconName = Extract<Exported, `${string}Icon`>;

// Every widget in every state, by state. Leaving out a widget the library exports
// is a type error. Icons list themselves, and PopupOpened shows nothing.
export const widgets: Record<Exclude<Exported, IconName | "PopupOpened">, Record<string, ReactNode>> = {
  NavigationLink: {
    Icon: <ui.NavigationLink href="#previous" label="Previous" icon={<ui.ChevronLeftIcon />} />,
    Label: <ui.NavigationLink href="#monday"><span>Mon</span>{" "}<span>14</span></ui.NavigationLink>,
    Current: <ui.NavigationLink href="#tuesday" current><span>Tue</span>{" "}<span>15</span></ui.NavigationLink>,
    Emphasized: <ui.NavigationLink href="#today" emphasized><span>Wed</span>{" "}<span>16</span><span className="sr-only">, today</span></ui.NavigationLink>,
  },
  Tabs: {
    "Two views": <ui.Tabs label="Account views" tabs={[
      { id: "balance", label: "Balance", content: "£1,250.00" },
      { id: "transactions", label: "Transactions", content: "No recent transactions." },
    ]} />,
    "Controlled view": <Keep start="transactions">{(value, set) => <ui.Tabs label="Saved account view" value={value} onChange={set} tabs={[
      { id: "balance", label: "Balance", content: "£1,250.00" },
      { id: "transactions", label: "Transactions", content: "No recent transactions." },
    ]} />}</Keep>,
  },
  TickCircle: {
    Unchecked: <Keep start={false}>{(checked, set) => <TickCircle label="Tomatoes in the cart" checked={checked} onChange={set} />}</Keep>,
    Checked: <Keep start={true}>{(checked, set) => <TickCircle label="Bread in the cart" checked={checked} onChange={set} />}</Keep>,
    Disabled: <TickCircle label="Milk in the cart" checked onChange={ignore} disabled />,
  },
  Button: {
    Plain: <Button>Cancel</Button>,
    Main: <Button kind="main">Save</Button>,
    Danger: <Button kind="danger">Delete</Button>,
    "With an icon": <><Button icon={<PlusIcon size="small" />}>New recipe</Button><Button kind="main" icon={<PlusIcon size="small" />}>Add</Button></>,
    "Editing a row": <Keep start="Rent">{(value, set) => <List><Row editor={<TextField label="Name" value={value} onChange={set} />} /></List>}</Keep>,
    "Link to a detail page": <List><Row name="Account" detail="Monthly transactions" link={{ href: "#accounts" }} /></List>,
    "Among small texts": <List><Row name="Savings" value="£1,250.00" secondValue={<Button kind="text" icon={<ScaleIcon size="small" />}>−£40.00</Button>} notes={<Button kind="text" icon={<UndoIcon size="small" />}>Use last month’s: £1,210.00</Button>} /></List>,
    "Chooses one of several": <Keep start="March">{(value, set) => <>{["February", "March", "April"].map((month) => <Button key={month} isPressed={month === value} onClick={() => set(month)}>{month}</Button>)}</>}</Keep>,
    Disabled: <><Button disabled>Cancel</Button><Button disabled kind="main">Save</Button><Button disabled kind="danger">Delete</Button><Button disabled kind="text">Use last month’s</Button><Button disabled isPressed>May</Button></>,
  },
  IconButton: {
    Plain: <><IconButton label="Edit: Rent" icon={<PencilIcon />} /><IconButton label="Close" icon={<CloseIcon />} /></>,
    Main: <IconButton kind="main" label="Add a bill" icon={<PlusIcon />} />,
    Danger: <IconButton kind="danger" label="Delete: Rent" icon={<TrashIcon />} />,
    "Shows and hides a part": <Keep start={true}>{(isOpen, set) => <><IconButton label="Show the note" icon={<CalendarIcon />} isExpanded={isOpen} onClick={() => set(!isOpen)} />{isOpen && "The note"}</>}</Keep>,
    Disabled: <><IconButton disabled label="Edit: Car" icon={<PencilIcon />} /><IconButton disabled kind="main" label="Add an expense" icon={<PlusIcon />} /><IconButton disabled kind="danger" label="Delete: Car" icon={<TrashIcon />} /></>,
  },
  TextField: {
    Empty: <Keep start="">{(value, set) => <TextField label="Name" value={value} onChange={set} />}</Keep>,
    "With suggestions": <Keep start="">{(value, set) => <TextField label="Unit" value={value} onChange={set} suggestions={["g", "kg", "ml", "l"]} />}</Keep>,
    Search: <Keep start="">{(value, set) => <TextField type="search" label="Search accounts" placeholder="Search accounts" hideLabel value={value} onChange={set} />}</Keep>,
    "Quick entry": <QuickEntryExample />,
    Date: <Keep start="2026-12-17">{(value, set) => <TextField type="date" label="Start date" value={value} onChange={set} />}</Keep>,
    Number: <Keep start="2.5">{(value, set) => <TextField type="number" step="any" label="Servings" value={value} onChange={set} />}</Keep>,
    "Numeric keyboard": <Keep start="00123">{(value, set) => <TextField label="Reference number" inputMode="numeric" value={value} onChange={set} />}</Keep>,
    "Filled, with a hint": <Keep start="Rent">{(value, set) => <TextField label="Name" value={value} onChange={set} hint="As on the bill" />}</Keep>,
    Error: <Keep start="">{(value, set) => <TextField label="Name" value={value} onChange={set} hint="As on the bill" error={value ? undefined : "Enter a name"} />}</Keep>,
    Disabled: <TextField disabled label="Name" value="Rent" onChange={ignore} />,
    Long: <Keep start={long}>{(value, set) => <TextField label={long} value={value} onChange={set} hint={long} error={long} />}</Keep>,
  },
  TextArea: {
    Empty: <Keep start="">{(value, set) => <TextArea label="Notes" value={value} onChange={set} />}</Keep>,
    "Filled, with a hint": <Keep start={"Due on the 10th.\nAsk about the deposit."}>{(value, set) => <TextArea label="Notes" value={value} onChange={set} hint="Only you see them" />}</Keep>,
    Error: <TextArea label="Notes" value="…" onChange={ignore} error="Shorten the notes to 500 characters" />,
    Disabled: <TextArea disabled label="Notes" value="Due on the 10th." onChange={ignore} />,
    Long: <Keep start={Array(6).fill(long).join("\n")}>{(value, set) => <TextArea label="Notes" value={value} onChange={set} />}</Keep>,
  },
  MonthPicker: {
    "Screen heading": <Keep start="2026-03">{(value, set) => <MonthPicker value={value} onChange={set} />}</Keep>,
    "Screen heading with arrows": <Keep start="2026-05">{(value, set) => <MonthPicker withArrows value={value} onChange={set} />}</Keep>,
    "With arrows, disabled": <MonthPicker withArrows disabled value="2027-09" onChange={ignore} />,
    "Empty form field": <Keep start="">{(value, set) => <MonthPicker field={{ label: "Buy in" }} value={value} onChange={set} />}</Keep>,
    "Filled, with a hint": <Keep start="2026-03">{(value, set) => <MonthPicker field={{ label: "Bought in", hint: "The month on the receipt" }} value={value} onChange={set} />}</Keep>,
    Error: <Keep start="">{(value, set) => <MonthPicker field={{ label: "Save from", error: value ? undefined : "Choose a month" }} value={value} onChange={set} />}</Keep>,
    Disabled: <MonthPicker disabled field={{ label: "Saved until" }} value="2026-12" onChange={ignore} />,
    "Can be cleared": <Keep start="2027-05">{(value, set) => <MonthPicker field={{ label: "Needed by (optional)", clearLabel: "Clear the month" }} value={value} onChange={set} />}</Keep>,
    "Can be cleared, disabled": <MonthPicker disabled field={{ label: "Finished by (optional)", clearLabel: "Clear this month" }} value="2027-05" onChange={ignore} />,
    Long: <Keep start="2026-09">{(value, set) => <MonthPicker field={{ label: long, hint: long, error: long, clearLabel: long }} value={value} onChange={set} />}</Keep>,
  },
  NumberField: {
    Empty: <Keep<ui.TypedNumber> start={null}>{(value, set) => <NumberField label="Servings" value={value} onChange={set} format={englishNumber} />}</Keep>,
    "With a unit": <Keep<ui.TypedNumber> start={1250}>{(value, set) => <NumberField label="Flour" value={value} onChange={set} format={englishNumber} unit="g" />}</Keep>,
    "English amount": <Keep<ui.TypedNumber> start={1234.5}>{(value, set) => <NumberField label="Amount" value={value} onChange={set} format={englishAmount} unit="£" hint="Applies from this month" error={checkAmount(value)} />}</Keep>,
    "Polish amount": <div lang="pl" className="w-full"><Keep<ui.TypedNumber> start={1234.5}>{(value, set) => <NumberField label="Kwota" value={value} onChange={set} format={polishAmount} unit="zł" error={checkPolish(value)} />}</Keep></div>,
    Error: <NumberField label="Amount" value={null} onChange={ignore} format={englishAmount} error="Enter an amount" />,
    "Marked without a text": <NumberField label="Amount" value={null} onChange={ignore} format={englishAmount} error />,
    "Typed text kept by the app": <KeepTypedExample />,
    "With an action, also on Enter": <Keep<ui.TypedNumber> start={80}>{(value, set) => <NumberField label="Every month" value={value} onChange={set} format={englishAmount} unit="£" onEnter={() => set(0)} actions={<IconButton label="Set to zero" icon={<FillIcon />} onClick={() => set(0)} />} />}</Keep>,
    Disabled: <NumberField disabled label="Amount" value={80} onChange={ignore} format={englishAmount} unit="£" />,
    Long: <Keep<ui.TypedNumber> start={123456789012.34}>{(value, set) => <NumberField label={long} value={value} onChange={set} format={englishAmount} unit="per month" />}</Keep>,
  },
  EditableValue: {
    Empty: <Keep<number | null> start={null}>{(value, set) => <EditableValue label="Water" value={value} onSave={set} format={englishAmount} unit="£" check={(next) => next === undefined ? checkAmount(next) : undefined} />}</Keep>,
    "English amount": <Keep<number | null> start={1234.5}>{(value, set) => <EditableValue label="Rent" value={value} onSave={set} format={englishAmount} unit="£" check={checkAmount} />}</Keep>,
    "Polish amount": <div lang="pl"><Keep<number | null> start={1234.5}>{(value, set) => <EditableValue label="Czynsz" value={value} onSave={set} format={polishAmount} unit="zł" check={checkPolish} />}</Keep></div>,
    // Still, as a real one opens only when tapped.
    Error: <OpenValue label="Phone" unit="£" text="12..5" isWrong error="Enter an amount, such as 12.50" onType={ignore} onLeave={ignore} onEnter={ignore} onEscape={ignore} />,
    Disabled: <EditableValue disabled label="Gas" check={checkAmount} value={80} onSave={ignore} format={englishAmount} unit="£" />,
    Long: <Keep<number | null> start={123456789012.34}>{(value, set) => <EditableValue label="Savings" check={checkAmount} value={value} onSave={set} format={englishAmount} unit="per month" />}</Keep>,
  },
  ValueButton: {
    "In a row": <List><Row name="Savings" openLabel="Edit: Savings" onOpen={ignore} value={<ValueButton label="Balance: Savings" value="£1,250.00" onClick={ignore} />} secondValue="+£50/month" /></List>,
    Missing: <ValueButton label="Balance: Cash" value={null} onClick={ignore} />,
    Disabled: <ValueButton disabled label="Balance: Loan" value="£80,000.00" onClick={ignore} />,
    Long: <ValueButton label="Balance: Everything" value="£123,456,789,012.34" onClick={ignore} />,
  },
  Dropdown: {
    Empty: <Keep<string | null> start={null}>{(value, set) => <Dropdown label="Category" value={value} onChange={set} options={categories} placeholder="Choose one" />}</Keep>,
    "Filled, with a hint": <Keep<string | null> start="car">{(value, set) => <Dropdown label="Group" value={value} onChange={set} options={[...categories, { value: "old", label: "Archived", disabled: true }]} hint="Groups the bills" />}</Keep>,
    Error: <Keep<string | null> start={null}>{(value, set) => <Dropdown label="Account" value={value} onChange={set} options={categories} placeholder="Choose one" error={value ? undefined : "Choose an account"} />}</Keep>,
    Disabled: <Dropdown disabled label="Category" value="home" onChange={ignore} options={categories} />,
    Long: <Keep<number | null> start={0}>{(value, set) => <Dropdown label="Recipe" value={value} onChange={set} options={Array.from({ length: 40 }, (_, index) => ({ value: index, label: index ? `Recipe ${index}` : long }))} />}</Keep>,
  },
  Checkbox: {
    Empty: <Keep start={false}>{(value, set) => <Checkbox label="Paid" checked={value} onChange={set} />}</Keep>,
    "Filled, with a hint": <Keep start={true}>{(value, set) => <Checkbox label="Repeats every month" checked={value} onChange={set} hint="Applies from this month" />}</Keep>,
    Error: <Keep start={false}>{(value, set) => <Checkbox label="I have a backup" checked={value} onChange={set} error={value ? undefined : "Make a backup first"} />}</Keep>,
    Disabled: <><Checkbox disabled label="Off" checked={false} onChange={ignore} /><Checkbox disabled label="On" checked onChange={ignore} /></>,
    Long: <Keep start={true}>{(value, set) => <Checkbox label={long} checked={value} onChange={set} />}</Keep>,
  },
  ChipGroup: {
    Empty: <Keep<string[]> start={[]}>{(values, set) => <ChipGroup label="Categories" values={values} onChange={set} options={categories} />}</Keep>,
    "In columns, with a hint": <Keep<number[]> start={[1, 4, 7, 10]}>{(values, set) => <ChipGroup label="Months" columns={4} values={values} onChange={set} options={months} hint="When it is paid" />}</Keep>,
    Error: <Keep<string[]> start={[]}>{(values, set) => <ChipGroup label="Accounts" values={values} onChange={set} options={categories} error={values.length ? undefined : "Choose at least one account"} />}</Keep>,
    Disabled: <><ChipGroup disabled label="Categories" values={["home"]} onChange={ignore} options={categories} /></>,
    Long: <Keep<string[]> start={["long"]}>{(values, set) => <ChipGroup label={long} values={values} onChange={set} options={[...categories, { value: "long", label: long }]} hint={long} />}</Keep>,
  },
  Popup: {
    "A form": <EditBillExample />,
    "Text only": <Opener label="About the goal">{(close) => <Popup title="Daily goal" closeLabel="Close" onClose={close}>It applies from today. Earlier days keep theirs.</Popup>}</Opener>,
    Long: <Opener label="Read it all">{(close) => <Popup title={long} closeLabel="Close" onClose={close} actions={<Button onClick={close}>Done</Button>}>{Array.from({ length: 20 }, (_, index) => <p key={index}>{long}</p>)}</Popup>}</Opener>,
  },
  PopupTop: {
    "A search that stays while its results scroll": <Opener label="Pick a food">{(close) => <Popup title="Pick a food" closeLabel="Close" onClose={close}>
      <ui.PopupTop><Keep start="">{(value, set) => <TextField type="search" label="Search foods" value={value} onChange={set} />}</Keep></ui.PopupTop>
      <List label="Foods">{Array.from({ length: 30 }, (_, index) => <Row key={index} name={`Food ${index + 1}`} />)}</List>
    </Popup>}</Opener>,
  },
  Menu: {
    Plain: <MenuExample />,
    "With icons": <Menu label="More for Rent" icon={<MoreIcon />} actions={[{ label: "Copy", icon: <CopyIcon />, onSelect: ignore }, { label: "Delete", icon: <TrashIcon />, kind: "danger", onSelect: ignore }]} />,
    Disabled: <Menu disabled label="More for Car" icon={<MoreIcon />} actions={[]} />,
    Long: <Menu label="More for Gas" icon={<MoreIcon />} actions={[{ label: long, onSelect: ignore }, ...Array.from({ length: 30 }, (_, index) => ({ label: `Move to list ${index + 1}`, onSelect: ignore }))]} />,
  },
  TextLink: {
    Plain: <p>Open <TextLink href="#march" onNavigate={ignore}>Balances · March 2026</TextLink> to fix it.</p>,
    "In an error": <Message kind="error">The month is closed. <TextLink href="#budget" onNavigate={ignore}>Budget · March 2026</TextLink></Message>,
    Disabled: <p>Open <TextLink disabled href="#april">Balances · April 2026</TextLink> to fix it.</p>,
    Long: <p>Open <TextLink href="#long" onNavigate={ignore}>{long}</TextLink> to fix it.</p>,
  },
  InlineConfirm: {
    "As an icon": <InlineConfirm label="Undo the purchase: Lamp" icon={<UndoIcon />} question="Undo?" confirmLabel="Yes, undo the purchase: Lamp" cancelLabel="Keep the purchase: Lamp" onConfirm={ignore} />,
    "As text": <InlineConfirm label="Start again" question="Start again?" confirmLabel="Yes, start again" cancelLabel="Go on" onConfirm={ignore} />,
    Disabled: <InlineConfirm disabled label="Undo the purchase: Desk" icon={<UndoIcon />} question="Undo?" confirmLabel="Yes, undo the purchase: Desk" cancelLabel="Keep the purchase: Desk" onConfirm={ignore} />,
    Long: <InlineConfirm label="Start it all again" question={long} confirmLabel="Yes, start it all again" cancelLabel="Go on with it" onConfirm={ignore} />,
  },
  InlineDelete: {
    "As text": <InlineDelete label="Delete" question="Delete?" confirmLabel="Yes, delete Phone" cancelLabel="Keep Phone" onDelete={ignore} />,
    "As an icon": <InlineDelete label="Delete: Internet" icon={<TrashIcon />} question="Delete?" confirmLabel="Yes, delete Internet" cancelLabel="Keep Internet" onDelete={ignore} />,
    Disabled: <InlineDelete disabled label="Delete" question="Delete?" confirmLabel="Yes" cancelLabel="No" onDelete={ignore} />,
    Long: <InlineDelete label="Delete it all" question={long} confirmLabel="Yes, delete it" cancelLabel="Keep it" onDelete={ignore} />,
  },
  DeletePopup: {
    Plain: <Opener label="Delete the plan">{(close) => <DeletePopup title="Delete Week 11?" closeLabel="Close" deleteLabel="Delete" cancelLabel="Cancel" onDelete={close} onClose={close}>Its grocery list goes too. This can’t be undone.</DeletePopup>}</Opener>,
    "While deleting": <Opener label="Delete slowly">{(close) => <DeletePopup disabled title="Delete Week 10?" closeLabel="Close" deleteLabel="Deleting…" cancelLabel="Cancel" onDelete={ignore} onClose={close} />}</Opener>,
    Long: <Opener label="Delete the long one">{(close) => <DeletePopup title={long} closeLabel="Close" deleteLabel="Delete" cancelLabel="Cancel" onDelete={close} onClose={close}>{long}</DeletePopup>}</Opener>,
  },
  PageShell: {
    "A whole screen": <Screen name="A whole screen" />,
    Plain: <Screen name="Plain" />,
    Long: <Screen name="Long" />,
  },
  MenuBar: {
    Plain: <MenuBarExample labels={["Today", "Plans", "Recipes", "Foods"]} start={1} />,
    Disabled: <MenuBarExample disabled labels={["Budget", "Bills", "Goals"]} start={0} />,
    Long: <MenuBarExample labels={["Intake", "Plans", "Donaudampfschifffahrt", "Groceries", "Ingredients", "Foods"]} start={2} />,
  },
  SummaryCard: {
    Plain: <SummaryCard label="Planned · Week 12" figure="14 meals" />,
    "With a note": <SummaryCard label="Monthly share · March 2026" figure="£280.00" note="Due this month: £1,350.00" />,
    "With a status": <SummaryCard label="Net worth · March 2026" figure="£48,210.00" status={<StatusPill kind="ok">Complete</StatusPill>} />,
    "With actions": <SummaryCard label="Set aside · 2026" figure="£1,250.00" status={<StatusPill kind="caution">1 overdue</StatusPill>} actions={<><IconButton label="Copy last year" icon={<CopyIcon />} /><IconButton kind="main" label="Add a goal" icon={<PlusIcon />} /></>} />,
    "A problem": <SummaryCard label="Left · April 2026" kind="danger" figure="−£82.10" status={<StatusPill kind="danger">Over the plan</StatusPill>} />,
    Missing: <SummaryCard label="Left · May 2026" figure={null} status={<StatusPill kind="danger">Missing: 12 amounts</StatusPill>} />,
    Long: <SummaryCard label={long} figure="£123,456,789,012,345,678.90" note={long} status={<StatusPill kind="danger">{long}</StatusPill>} actions={<><IconButton label="Copy it all" icon={<CopyIcon />} /><IconButton kind="main" label="Add one more" icon={<PlusIcon />} /></>} />,
  },
  StatusPill: {
    Ok: <StatusPill kind="ok">Complete</StatusPill>,
    Caution: <StatusPill kind="caution">2 overdue</StatusPill>,
    Danger: <StatusPill kind="danger">Missing: Rent</StatusPill>,
    Long: <StatusPill kind="caution">{long}</StatusPill>,
  },
  ListSection: {
    Plain: <ListSection title="Cash"><List><Row name="Wallet" value="£31.00" /></List></ListSection>,
    Collapsible: <Keep start={true}>{(open, set) => <ListSection title="Breakfast" disclosure={{ open, onToggle: () => set(!open) }}><List><Row name="Toast" value="200 kcal" /></List></ListSection>}</Keep>,
    "With notes, a total and an action": <ListSection title="Fixed costs" notes="plan £760.00" total="£784.50" actions={<IconButton label="Add a fixed cost" icon={<PlusIcon />} />}><List><Row name="Gym" value="£784.50" /></List></ListSection>,
    "With notes on their own line": <ListSection title="Lunch" notes="597 kcal · P 53.3 · F 15.6 · C 60.4" notesBelow><List><Row name="Toast" value="200 kcal" /></List></ListSection>,
    Empty: <ListSection title="Snacks" total="0 kcal"><Message kind="empty">Nothing eaten yet</Message></ListSection>,
    Long: <ListSection title={`Section: ${long}`} notes={long} total="£123,456,789,012,345.67"><List><Row name="Savings" value="£123,456,789,012,345.67" /></List></ListSection>,
  },
  List: {
    Plain: <List label="Accounts"><Row name="Current account" value="£8,423.17" /><Row name="Savings account" value="£31,500.00" /></List>,
  },
  Row: {
    "Selectable": <Keep start={false}>{(pressed, set) => <List><Row name="Tomatoes" nameLeading={<span className="text-ui-small">500 g</span>} openPressed={pressed} onOpen={() => set(!pressed)} /></List>}</Keep>,
    "Wrapped content": <List><Row name="Savings" wrapContent={(content) => <div className="rounded-lg border border-ui-line">{content}</div>} /></List>,
    "Name only": <List><Row name="Salt" /></List>,
    Expandable: <Keep start={false}>{(open, set) => <List><Row name="Savings" isExpanded={open} onOpen={() => set(!open)} notes={open && <List label="Savings accounts"><Row name="Cash account" highlighted onOpen={ignore} /><Row name="Brokerage account" onOpen={ignore} /></List>} /></List>}</Keep>,
    "Every part": <List><Row before={<Tick label="Boiler" isOn onChange={ignore} />} name="Boiler" detail="Every year" openLabel="Edit: Boiler" onOpen={ignore} value={<EditableValue label="Boiler" value={90} onSave={ignore} format={englishAmount} unit="£" check={checkAmount} />} secondValue="plan £85.00" actions={rowActions("Boiler")} notes="From last year’s bill" /></List>,
    "Something before the name": <List><Row before={<><Tick label="Tomatoes" isOn={false} onChange={ignore} /><span className="mr-1 rounded bg-ui-main-tint px-1.5 text-ui-body font-bold text-ui-main">500 g</span></>} name="Tomatoes" detail="Shakshuka" /></List>,
    "Missing values": <List><Row name="Water bill" value={null} secondValue="plan £30.00" /><Row name="Phone bill" openLabel="Edit: Phone bill" onOpen={ignore} value={<EditableValue label="Phone bill" value={null} onSave={ignore} format={englishAmount} unit="£" check={checkAmount} />} /></List>,
    "Read-only": <List><Row name="Deposit" detail="6 months" value="£20,000.00" secondValue="+£120.00" /></List>,
    "With an icon in the detail": <List><Row name="Heating" detail={<><span role="img" aria-label="By hand" className="mr-1 inline-flex align-middle"><HandIcon size="small" /></span>Every month</>} openLabel="Edit: Heating" onOpen={ignore} value="£80.00" /></List>,
    "With a mark in the detail": <List>
      <Row name="Holiday" detail="Every month" detailMark={{ icon: <WalletIcon size="small" />, text: "Savings" }} value="£50.00" />
      <Row name="New kitchen" detail="£15.00 every Saturday" detailMark={{ icon: <WalletIcon size="small" />, text: long }} openLabel="Edit: New kitchen" onOpen={ignore} value="£60.00" secondValue="plan £75.00" />
      <Row name="Car" detailMark={{ icon: <WalletIcon size="small" />, text: long }} value="£20.00" />
    </List>,
    "Switched off": <List><Row name="Parking" openLabel="Edit: Parking" openDisabled onOpen={ignore} value="£45.00" /></List>,
    "With an error": <List><Row name="Pension" value="£150.00" notes={<Message kind="error">Not saved. Check the connection and try again</Message>} /></List>,
    Long: <List><Row name={long} detail={long} openLabel={`Edit: ${long}`} onOpen={ignore} value="£123,456,789,012,345,678.90 per month" secondValue="plan £123,456,789,012,345,678.90" actions={<IconButton label="Copy the long one" icon={<CopyIcon />} />} notes={long} /></List>,
  },
  SortableList: {
    "In a section": <BillsExample />,
    "With checks": <GroceryExample label="Grocery list" />,
    "With a group, in select mode": <GroceryExample label="Selecting groceries" startsSelecting />,
    "Switched off": <SwitchedOffExample isWholeList />,
    "In a popup": <PopupListExample />,
  },
  SortableRow: {
    "One switched off": <SwitchedOffExample isWholeList={false} />,
    "With a popup": <RowPopupExample />,
  },
  Message: {
    Status: <Message kind="status">Saving the order…</Message>,
    Error: <Message kind="error">The order wasn’t saved. Check the connection and try again</Message>,
    Caution: <Message kind="caution" actions={<><Button>Close anyway</Button><Button>Back</Button></>}>Two balances weren’t checked this month</Message>,
    "With an action": <Message kind="error" actions={<Button>Try again</Button>}>The bills didn’t load</Message>,
    "Empty state": <Message kind="empty">No bills yet</Message>,
    "Empty state with an action": <Message kind="empty" actions={<Button icon={<PlusIcon size="small" />}>New plan</Button>}>No plans yet</Message>,
    Long: <><Message kind="status">{long}</Message><Message kind="error" actions={<Button>Try it again</Button>}>{long}</Message></>,
  },
};

export const icons = Object.entries(ui).filter((entry): entry is [IconName, typeof PlusIcon] => entry[0].endsWith("Icon"));

// Written out, as Tailwind only builds class names it can read.
export const colours = {
  main: "bg-ui-main",
  "main-hover": "bg-ui-main-hover",
  "main-tint": "bg-ui-main-tint",
  "on-main": "bg-ui-on-main",
  surface: "bg-ui-surface",
  panel: "bg-ui-panel",
  tint: "bg-ui-tint",
  selected: "bg-ui-selected",
  content: "bg-ui-content",
  muted: "bg-ui-muted",
  line: "bg-ui-line",
  "line-strong": "bg-ui-line-strong",
  danger: "bg-ui-danger",
  caution: "bg-ui-caution",
  "caution-tint": "bg-ui-caution-tint",
  overlay: "bg-ui-overlay",
};
