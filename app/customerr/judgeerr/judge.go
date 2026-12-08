package judgeerr

import "fmt"

// JudgeError is the base for errors from an online-judge provider.
type JudgeError struct {
	Code         int
	Message      string
	WrappedError error
}

func (e *JudgeError) Error() string {
	if e.WrappedError != nil {
		return fmt.Sprintf("Judge error: (code %d) %s: %v", e.Code, e.Message, e.WrappedError)
	}
	return fmt.Sprintf("Judge error: (code %d) %s", e.Code, e.Message)
}

func (e *JudgeError) Unwrap() error {
	return e.WrappedError
}

// InvalidHandleError means the handle was rejected locally, before any request.
type InvalidHandleError struct {
	JudgeError
}

// HandleNotFoundError means the judge has no user with that handle.
type HandleNotFoundError struct {
	JudgeError
}

// RateLimitedError means the judge was still rate limiting after the retry.
type RateLimitedError struct {
	JudgeError
}

// UnavailableError covers network failure, timeout, non-JSON or 5xx responses, an
// unexpected FAILED status, and a cancelled or expired context (wrapping ctx.Err(),
// so errors.Is(err, context.DeadlineExceeded) works).
type UnavailableError struct {
	JudgeError
}

func NewInvalidHandleError(message string, original error) *InvalidHandleError {
	return &InvalidHandleError{JudgeError{Code: 400, Message: message, WrappedError: original}}
}

func NewHandleNotFoundError(message string, original error) *HandleNotFoundError {
	return &HandleNotFoundError{JudgeError{Code: 404, Message: message, WrappedError: original}}
}

func NewRateLimitedError(message string, original error) *RateLimitedError {
	return &RateLimitedError{JudgeError{Code: 429, Message: message, WrappedError: original}}
}

func NewUnavailableError(message string, original error) *UnavailableError {
	return &UnavailableError{JudgeError{Code: 503, Message: message, WrappedError: original}}
}
