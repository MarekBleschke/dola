export const monthNames = [
  "Styczeń", "Luty", "Marzec", "Kwiecień", "Maj", "Czerwiec",
  "Lipiec", "Sierpień", "Wrzesień", "Październik", "Listopad", "Grudzień",
];

export const monthPickerTexts = {
  choose: "Wybierz miesiąc",
  close: "Zamknij",
  year: "Rok",
  previousYear: "Poprzedni rok",
  nextYear: "Następny rok",
  invalidYear: "Wpisz rok od 1 do 9999.",
  previousMonth: "Poprzedni miesiąc",
  nextMonth: "Następny miesiąc",
  month: "Miesiąc",
  months: monthNames,
};

export function monthValue(month: number): string {
  return String(month).padStart(2, "0");
}

export function monthLabel(month: string): string {
  return `${monthNames[Number(month.slice(5)) - 1]} ${Number(month.slice(0, 4))}`;
}

// Whether the text is a month, such as 2026-03.
export function isMonth(text: string): boolean {
  return /^(?!0000)[0-9]{4}-(0[1-9]|1[0-2])$/.test(text);
}

// The same month of another year: 2026-03 in 2027 is 2027-03.
export function inYear(month: string, year: number): string {
  return monthOf(year, Number(month.slice(5)));
}

// The month of a year: 3 in 2026 is 2026-03.
export function monthOf(year: number, month: number): string {
  return `${String(year).padStart(4, "0")}-${monthValue(month)}`;
}

// Whether the text is a day, such as 2026-03-15.
export function isDay(text: string): boolean {
  const time = Date.parse(`${text}T00:00:00Z`);
  return /^(?!0000)[0-9]{4}-[0-9]{2}-[0-9]{2}$/.test(text) && !Number.isNaN(time) && new Date(time).toISOString().startsWith(text);
}

const dateFormat = new Intl.DateTimeFormat("pl-PL", { dateStyle: "long", timeZone: "UTC" });

// A day such as 2026-03-15, as in "15 marca 2026".
export const dateLabel = (day: string): string => dateFormat.format(new Date(day));

// The month of a day: 2026-03-15 is in 2026-03.
export const monthOfDay = (day: string): string => day.slice(0, 7);

// Today's date where the user is.
export function today(): string {
  const now = new Date();
  return `${monthOf(now.getFullYear(), now.getMonth() + 1)}-${String(now.getDate()).padStart(2, "0")}`;
}

// The day in a month that is the closest to today: its last one for an earlier month, and its
// first one for a later one.
export function defaultDay(month: string, today: string): string {
  const current = monthOfDay(today);
  if (month === current) return today;
  if (month > current) return `${month}-01`;
  const last = new Date(`${month}-01T00:00:00Z`);
  last.setUTCMonth(last.getUTCMonth() + 1, 0);
  return `${month}-${String(last.getUTCDate()).padStart(2, "0")}`;
}
