package apperror

import (
	"errors"
	"fmt"
)

type Code string

const (
	CodeValidation      Code = "validation_failed"
	CodeUnauthenticated Code = "unauthenticated"
	CodeForbidden       Code = "forbidden"
	CodeNotFound        Code = "not_found"
	CodeConflict        Code = "conflict"
	CodeExpired         Code = "expired"
	CodeUnavailable     Code = "unavailable"
	CodeInternal        Code = "internal"
)

type Error struct {
	Code    Code
	Message string
	Cause   error
}

func (e *Error) Error() string {
	if e.Cause == nil {
		return string(e.Code) + ": " + e.Message
	}
	return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Cause)
}

func (e *Error) Unwrap() error { return e.Cause }

func New(code Code, message string) error {
	return &Error{Code: code, Message: message}
}

func Wrap(code Code, message string, cause error) error {
	if cause == nil {
		return New(code, message)
	}
	return &Error{Code: code, Message: message, Cause: cause}
}

func WithCause(err, cause error) error {
	var target *Error
	if errors.As(err, &target) {
		return &Error{Code: target.Code, Message: target.Message, Cause: cause}
	}
	return fmt.Errorf("%w: %v", err, cause)
}

func CodeOf(err error) Code {
	var target *Error
	if errors.As(err, &target) {
		return target.Code
	}
	return CodeInternal
}

func MessageOf(err error) string {
	var target *Error
	if errors.As(err, &target) {
		return target.Message
	}
	return "internal server error"
}

func IsCode(err error, code Code) bool { return CodeOf(err) == code }

func Validation(message string) error      { return New(CodeValidation, message) }
func Unauthenticated(message string) error { return New(CodeUnauthenticated, message) }
func Forbidden(message string) error       { return New(CodeForbidden, message) }
func NotFound(message string) error        { return New(CodeNotFound, message) }
func Conflict(message string) error        { return New(CodeConflict, message) }
func Expired(message string) error         { return New(CodeExpired, message) }
func Unavailable(message string, cause error) error {
	return Wrap(CodeUnavailable, message, cause)
}
