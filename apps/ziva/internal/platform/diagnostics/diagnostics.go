// Package diagnostics collects the warnings and validation errors found while
// checking a document, each saying where in the document it applies. What a
// location looks like is up to the caller: a path into a submitted body, or a
// module's own structured type.
package diagnostics

import "slices"

// Severity says whether a diagnostic blocks a save.
type Severity int

const (
	// Warning is reported and never blocks anything.
	Warning Severity = iota
	// Error is a validation error; the document is rejected.
	Error
)

// Code names a kind of warning, stable enough for a client to act on.
type Code string

// Diagnostic is one problem found in a document, at a location of type L. The
// zero location means the document as a whole.
type Diagnostic[L comparable] struct {
	Severity Severity
	// Code is set on warnings.
	Code     Code
	Location L
	Message  string
}

// Report collects diagnostics in the order they were found, dropping exact
// duplicates. The zero value is ready to use.
type Report[L comparable] struct {
	diagnostics []Diagnostic[L]
}

// Warn records a warning at location.
func (r *Report[L]) Warn(code Code, location L, message string) {
	r.add(Diagnostic[L]{Severity: Warning, Code: code, Location: location, Message: message})
}

// Fail records a validation error at location.
func (r *Report[L]) Fail(location L, message string) {
	r.add(Diagnostic[L]{Severity: Error, Location: location, Message: message})
}

// add appends d unless an identical diagnostic is already in the report.
func (r *Report[L]) add(d Diagnostic[L]) {
	if slices.Contains(r.diagnostics, d) {
		return
	}
	r.diagnostics = append(r.diagnostics, d)
}

// Warnings returns the warnings, in the order they were found.
func (r *Report[L]) Warnings() []Diagnostic[L] {
	return r.bySeverity(Warning)
}

// Errors returns the validation errors, in the order they were found.
func (r *Report[L]) Errors() []Diagnostic[L] {
	return r.bySeverity(Error)
}

func (r *Report[L]) bySeverity(s Severity) []Diagnostic[L] {
	var out []Diagnostic[L]
	for _, d := range r.diagnostics {
		if d.Severity == s {
			out = append(out, d)
		}
	}
	return out
}

// HasErrors reports whether the report holds any validation error.
func (r *Report[L]) HasErrors() bool {
	return len(r.Errors()) > 0
}
