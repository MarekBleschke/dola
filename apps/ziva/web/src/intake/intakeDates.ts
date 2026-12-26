// Intake dates are calendar dates written as YYYY-MM-DD, with no time zone:
// the date on the device. Arithmetic happens at noon UTC, so no daylight-saving
// change can push a date onto its neighbour.

const pattern = /^(\d{4})-(\d{2})-(\d{2})$/;

function pad(value: number, length = 2) {
  return String(value).padStart(length, "0");
}

// The device's own date at that moment.
export function toCalendarDate(moment: Date): string {
  return `${pad(moment.getFullYear(), 4)}-${pad(moment.getMonth() + 1)}-${pad(moment.getDate())}`;
}

function atNoon(date: string): Date {
  const [, year, month, day] = pattern.exec(date) ?? [];
  return new Date(Date.UTC(Number(year), Number(month) - 1, Number(day), 12));
}

function fromNoon(moment: Date): string {
  return `${pad(moment.getUTCFullYear(), 4)}-${pad(moment.getUTCMonth() + 1)}-${pad(moment.getUTCDate())}`;
}

export function isCalendarDate(text: string): boolean {
  return pattern.test(text) && fromNoon(atNoon(text)) === text;
}

export function addDays(date: string, days: number): string {
  const moment = atNoon(date);
  moment.setUTCDate(moment.getUTCDate() + days);
  return fromNoon(moment);
}

// The seven dates of date's week, Monday first.
export function weekOf(date: string): string[] {
  const sinceMonday = (atNoon(date).getUTCDay() + 6) % 7;
  const monday = addDays(date, -sinceMonday);
  return Array.from({ length: 7 }, (_, index) => addDays(monday, index));
}

// The date the week arrows open: weeks away from date's week, on today when
// today falls in that week, else on its Monday.
export function weekJump(date: string, weeks: number, today: string): string {
  const week = weekOf(addDays(date, 7 * weeks));
  return week.includes(today) ? today : (week[0] ?? date);
}

// For labels, in the device's language: the weekday, the day of the month, and
// the whole date. The short weekday goes without the full stop some languages
// give it, as the week strip has no room for it.
export function weekdayLabel(date: string): string {
  return atNoon(date).toLocaleDateString(undefined, { weekday: "short", timeZone: "UTC" }).replace(/\.$/, "");
}

export function dayOfMonth(date: string): number {
  return atNoon(date).getUTCDate();
}

export function longDateLabel(date: string): string {
  return atNoon(date).toLocaleDateString(undefined, { weekday: "long", day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });
}

// The address of a date's intake day; today's has no date in it.
export function dayPath(date: string, today: string): string {
  return date === today ? "/intake" : `/intake/${date}`;
}
