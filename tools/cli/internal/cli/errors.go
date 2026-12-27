package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/MarekBleschke/dola/tools/cli/internal/zivaapi"
)

// Exit codes.
const (
	exitSuccess = 0
	exitFailure = 1
	exitUsage   = 2
)

// Error codes are part of the CLI's interface: agents decide on them. errorCodes
// describes each one in the help.
const (
	codeWrongUsage       = "wrong_usage"
	codeNotFound         = "not_found"
	codeValidationFailed = "validation_failed"
	codeRevisionConflict = "revision_conflict"
	codeConflict         = "conflict"
	codeNameTaken        = "name_taken"
	codeRefused          = "refused"
	codeNoCurrentPlan    = "no_current_plan"
	codeKeyReused        = "key_reused"
	codeResultDeleted    = "result_deleted"
	// codeConfirmationRequired is a deletion without --yes.
	codeConfirmationRequired = "confirmation_required"
	codeServerUnreachable    = "server_unreachable"
	codeOutcomeUnknown       = "outcome_unknown"
	codeServerError          = "server_error"
	codeUnexpectedResponse   = "unexpected_response"
	codeInternal             = "internal_error"
)

var errorCodes = []struct{ code, meaning string }{
	{codeWrongUsage, "the command line or its JSON input is wrong; nothing was changed"},
	{codeNotFound, "Ziva has no such record"},
	{codeValidationFailed, "Ziva refused the values; errors lists each one"},
	{codeRevisionConflict, "the record changed since it was read"},
	{codeConflict, "Ziva refused the change because of other data"},
	{codeNameTaken, "another record of the kind has that name, ignoring case"},
	{codeRefused, "Ziva refused the request"},
	{codeNoCurrentPlan, "current was given for a plan, and no plan is current; nothing was changed"},
	{codeKeyReused, "the request key was used for a different change; nothing was changed"},
	{codeResultDeleted, "the request key's change was saved, and what it made was deleted since; nothing was changed"},
	{codeConfirmationRequired, "a deletion needs --yes; nothing was changed"},
	{codeServerUnreachable, "no answer from the server; nothing was changed"},
	{codeOutcomeUnknown, "the answer to a change was lost; it may be saved"},
	{codeServerError, "Ziva failed"},
	{codeUnexpectedResponse, "the answer isn't one Ziva gives"},
	{codeInternal, "the CLI failed"},
}

// Error is a failed command, as it is written to standard error.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	// Fix tells the agent what to do next.
	Fix string `json:"fix"`
	// Status is the HTTP status, when Ziva answered.
	Status int `json:"status,omitempty"`
	// Errors are Ziva's validation problems, one per field.
	Errors json.RawMessage `json:"errors,omitempty"`
	// Details are more facts to act on, named per code.
	Details map[string]any `json:"details,omitempty"`
}

func (e *Error) Error() string { return e.Message }

// wrongUsage refuses a command line. A nil command means that none was recognised.
func wrongUsage(command *Command, message, fix string) *Error {
	details := map[string]any{"usage": programUsage}
	if command != nil {
		details = map[string]any{"usage": command.usage(), "example": command.Examples[0]}
	}
	return &Error{Code: codeWrongUsage, Message: message, Fix: fix, Details: details}
}

// followUsage is the fix for arguments or options that the command doesn't take.
func followUsage(command *Command) string {
	return fmt.Sprintf("Follow the usage. See `ziva-cli %s --help`.", command.Name)
}

// isStatus reports whether Ziva refused a request with this HTTP status, for
// commands that know a more exact code than the general one.
func isStatus(err error, status int) bool {
	var response *zivaapi.ResponseError
	return errors.As(err, &response) && response.Problem && response.StatusCode == status
}

// toError gives any error its code and fix.
func toError(err error) *Error {
	var known *Error
	var unreachable *zivaapi.UnreachableError
	var unknown *zivaapi.UnknownOutcomeError
	var response *zivaapi.ResponseError
	switch {
	case errors.As(err, &known):
		return known
	case errors.As(err, &unreachable):
		return &Error{
			Code: codeServerUnreachable, Message: unreachable.Error(),
			Fix:     "Check that Ziva is running and that --base-url or ZIVA_BASE_URL is its address.",
			Details: map[string]any{"address": unreachable.Address},
		}
	case errors.As(err, &unknown) && unknown.RequestKey != "":
		return &Error{
			Code: codeOutcomeUnknown, Message: unknown.Error(),
			Fix: fmt.Sprintf("Run the same command with the same input and --%s %s. That never saves it twice, and returns the record if it was saved.",
				requestKeyOption.Name, unknown.RequestKey),
			Details: map[string]any{"address": unknown.Address, "requestKey": unknown.RequestKey},
		}
	case errors.As(err, &unknown):
		return &Error{
			Code: codeOutcomeUnknown, Message: unknown.Error(),
			Fix:     "Look the record up to see whether the change was saved before you repeat the command.",
			Details: map[string]any{"address": unknown.Address},
		}
	case errors.As(err, &response):
		return responseError(response)
	default:
		return &Error{Code: codeInternal, Message: err.Error(), Fix: "Report this to the owner with the command that caused it."}
	}
}

func responseError(response *zivaapi.ResponseError) *Error {
	result := &Error{Message: response.Message, Status: response.StatusCode, Errors: response.Errors}
	status := response.StatusCode
	switch {
	case !response.Problem:
		result.Code = codeUnexpectedResponse
		result.Fix = "Check that --base-url or ZIVA_BASE_URL is the address of a Ziva server, without /api."
		result.Details = map[string]any{"address": response.Address}
	case status == http.StatusNotFound:
		result.Code = codeNotFound
		result.Fix = checkIDFix
	case status == http.StatusUnprocessableEntity || status == http.StatusBadRequest:
		result.Code = codeValidationFailed
		result.Fix = "Correct what the message says and run the command again."
		if response.Errors != nil {
			result.Fix = "Correct the values named in errors and run the command again. An ID there may be one that Ziva doesn't have."
		}
	case status == http.StatusConflict && refusesName(response.Errors):
		result.Code = codeNameTaken
		result.Fix = "Choose another name, or use the record that has this one: find it with the noun's list command."
	case status == http.StatusConflict:
		result.Code = codeConflict
		result.Fix = "Read the records involved, then decide on another change."
	case status >= http.StatusInternalServerError:
		result.Code = codeServerError
		result.Fix = "Try once more. If it fails again, ask the owner to check Ziva's logs."
	default:
		result.Code = codeRefused
		result.Fix = fmt.Sprintf("Ziva answered %d. Follow the message, or ask the owner.", status)
	}
	return result
}

// refusesName reports whether Ziva's problems are about a name. Ziva answers a
// conflict at the name only when another record has it.
func refusesName(problems json.RawMessage) bool {
	var list []struct{ Location string }
	if json.Unmarshal(problems, &list) != nil {
		return false
	}
	return slices.ContainsFunc(list, func(problem struct{ Location string }) bool { return problem.Location == "name" })
}

// checkIDFix goes with a message that says which kind of record is missing.
const checkIDFix = "Check the ID of the record that the message names with the list command of its noun. If it is right, compare the versions with `ziva-cli version`."

// notFound is for a record that a command looks up in a list, so that Ziva
// doesn't get to answer 404 itself.
func notFound(kind string, id int64) *Error {
	return &Error{
		Code: codeNotFound, Message: fmt.Sprintf("there is no %s %d", kind, id),
		Fix: checkIDFix,
	}
}
