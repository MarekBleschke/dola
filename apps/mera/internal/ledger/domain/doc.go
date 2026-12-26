// Package domain holds what Budżet and Salda are, what they accept and what they
// calculate. It does no I/O. Loaded records go in, a month's Budget or Snapshot comes
// out, and a change that can't be made is refused as Invalid or a Conflict. Amounts are
// in grosz and months are YYYY-MM.
package domain
