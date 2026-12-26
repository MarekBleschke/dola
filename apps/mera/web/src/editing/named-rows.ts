// The rows of Mera's lists: each has a name of its own, and the owner chooses their order.

type NamedRow = { id: string; name: string };

// Whether another row already has the name, ignoring case.
export function nameTaken(rows: NamedRow[], name: string, id?: string) {
  const wanted = name.trim().toLocaleLowerCase("pl");
  return rows.some((row) => row.id !== id && row.name.toLocaleLowerCase("pl") === wanted);
}

// Puts the listed rows in the given order, in the places they already hold.
export function reorderRows<Row extends { id: string }>(rows: Row[], ids: string[]) {
  const ordered = ids.flatMap((id) => rows.filter((row) => row.id === id));
  let next = 0;
  return rows.map((row) => ids.includes(row.id) ? ordered[next++] ?? row : row);
}
