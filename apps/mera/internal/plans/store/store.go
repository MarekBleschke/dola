// Package store keeps the plans in SQLite. Every query goes through
// database.Connection, so that it joins the transaction its context carries.
package store
