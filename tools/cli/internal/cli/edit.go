package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// What every command shares that edits a whole document with a revision. The
// README of this module says how it behaves.

// revisionOption belongs to every such command, whose first argument is the
// record's id.
var revisionOption = Param{
	Name: "revision", Kind: Positive, Required: true,
	Help: "The revision you read; an older one than Ziva's is refused",
}

// edit is how a command changes one kind of record.
type edit struct {
	record string // such as "recipe"; its commands are under record + "s"
	get    Operation
	save   Operation
	// fields are the writable fields, as JSON input names them.
	fields []string
	// clearable are the fields that null clears. null for any other field is
	// refused: Ziva would take some of them as left out, and empty the field.
	clearable []string
	// empties is what empties a field instead, such as [] for a list.
	empties map[string]string
	// forSave turns the document that get returned into the one that save takes,
	// without its revision.
	forSave func(json.RawMessage) (map[string]json.RawMessage, error)
}

// runEdit makes the Run of a command that changes the fields given on standard
// input and sends the others back as they were read.
func runEdit(e edit) func(context.Context, *Call) (any, error) {
	return func(ctx context.Context, call *Call) (any, error) {
		changes, err := call.ReadObject()
		if err != nil {
			return nil, err
		}
		if len(changes) == 0 {
			return nil, call.wrongInput("the changes are empty")
		}
		for field := range changes {
			if !slices.Contains(e.fields, field) {
				return nil, call.wrongInput(fmt.Sprintf("a %s has no field %q to edit; the fields are %s", e.record, field, strings.Join(e.fields, ", ")))
			}
		}
		// In the fields' order, so that the same input always names the same one.
		for _, field := range e.fields {
			if string(changes[field]) == "null" && !slices.Contains(e.clearable, field) {
				return nil, e.refusedNull(call, field)
			}
		}

		// A plan may be named as current, which its ID takes the place of.
		if call.command.Args[0].Kind == PlanID {
			if _, err := call.Plan(ctx, "id"); err != nil {
				return nil, err
			}
		}
		id := map[string]string{"id": call.Text("id")}
		current, err := call.Send(ctx, e.get, id, nil)
		if err != nil {
			return nil, err
		}
		var read struct{ Revision int64 }
		if err := json.Unmarshal(current, &read); err != nil {
			return nil, fmt.Errorf("reading the %s's revision: %w", e.record, err)
		}
		if read.Revision != call.Number("revision") {
			return nil, e.conflict(call, read.Revision)
		}
		document, err := e.forSave(current)
		if err != nil {
			return nil, fmt.Errorf("reading the %s to edit: %w", e.record, err)
		}
		for field, value := range changes {
			document[field] = value
		}
		// Ziva clears a field that is left out, and doesn't take null for every one.
		for _, field := range e.clearable {
			if string(document[field]) == "null" {
				delete(document, field)
			}
		}
		document["revision"] = json.RawMessage(strconv.FormatInt(read.Revision, 10))
		saved, err := call.Send(ctx, e.save, id, document)
		if isStatus(err, http.StatusConflict) {
			return nil, e.conflict(call, 0)
		}
		return saved, err
	}
}

func (e edit) refusedNull(call *Call, field string) *Error {
	instead := "send its new value"
	if empty, ok := e.empties[field]; ok {
		instead = fmt.Sprintf("send %s to empty it", empty)
	}
	return wrongUsage(call.command,
		fmt.Sprintf("null does not clear a %s's %s; nothing was saved", e.record, field),
		fmt.Sprintf("Leave %s out to keep it, or %s.", field, instead))
}

// conflict refuses an edit of an old revision. current is 0 when the record
// changed during the save, so that its revision isn't known.
func (e edit) conflict(call *Call, current int64) *Error {
	id, revision := call.Number("id"), call.Number("revision")
	details := map[string]any{"id": id, "expectedRevision": revision}
	if current > 0 {
		details["currentRevision"] = current
	}
	return &Error{
		Code: codeRevisionConflict, Status: http.StatusConflict, Details: details,
		Message: fmt.Sprintf("%s %d is no longer at revision %d; nothing was saved", e.record, id, revision),
		Fix:     fmt.Sprintf("Read it again with `ziva-cli %ss get %d` and check that the change still fits before you save it with the new revision.", e.record, id),
	}
}

// pickFields returns the given fields that an answer has.
func pickFields(data json.RawMessage, fields []string) (map[string]json.RawMessage, error) {
	var current map[string]json.RawMessage
	if err := json.Unmarshal(data, &current); err != nil {
		return nil, err
	}
	picked := make(map[string]json.RawMessage, len(fields)+1)
	for _, field := range fields {
		if value, ok := current[field]; ok {
			picked[field] = value
		}
	}
	return picked, nil
}
