package judgeerr

import "fmt"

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

type InvalidHandleError struct {
	JudgeError
}

type HandleNotFoundError struct {
	JudgeError
}

type RateLimitedError struct {
	JudgeError
}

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
