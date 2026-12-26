// Package app holds the use cases of FWN and Opłaty, and the storage ports they need. A
// change loads the plan, lets the domain check it, and stores the result, all in one
// transaction.
package app

import "context"

// Transactions runs work in one transaction, which every store joins through work's
// context. Work inside a transaction already becomes part of that one.
type Transactions interface {
	InTransaction(ctx context.Context, work func(ctx context.Context) error) error
}
