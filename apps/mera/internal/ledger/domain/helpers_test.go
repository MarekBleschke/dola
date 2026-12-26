package domain_test

import (
	"errors"
	"reflect"
	"testing"
)

func requireEqual(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func requireRefusals(t *testing.T, tests map[string]struct{ got, want error }) {
	t.Helper()
	for name, tt := range tests {
		if !errors.Is(tt.got, tt.want) {
			t.Errorf("%s: %v, want %v", name, tt.got, tt.want)
		}
	}
}

// refusal drops the value that comes with an error.
func refusal[T any](_ T, err error) error { return err }

func grosz(amount int64) *int64 { return &amount }
