package database_test

import (
	"slices"
	"testing"
)

func TestBillsStayMonthlyWithoutAPaymentDay(t *testing.T) {
	db, before, after := migrateRows(t, 13, `
		INSERT INTO plans_bills VALUES ('net', 'Internet', '[{"month":1,"amountGrosz":100}]', 'bank', 'manual', 7), ('oc', 'OC', '[{"month":5,"amountGrosz":0}]', NULL, 'automatic', 9);`)
	expectRowsKept(t, before, after)
	if got := column(t, db, `SELECT id FROM plans_bills WHERE payment_day IS NULL AND weekly IS NULL ORDER BY id`); !slices.Equal(got, []string{"net", "oc"}) {
		t.Errorf("monthly opłaty without a day = %q, want both", got)
	}
}
