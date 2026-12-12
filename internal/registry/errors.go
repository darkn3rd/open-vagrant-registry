package registry

import (
	"errors"
	"fmt"

	"github.com/darkn3rd/open-vagrant-registry/internal/store"
)

// Code names an error class; API layers map it to HTTP and gRPC codes.
type Code int

const (
	CodeInternal Code = iota
	CodeInvalid
	CodeNotFound
	CodeConflict
	CodeUnauthenticated
	CodeDenied
	CodePrecondition
)

type Error struct {
	Code Code
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

func errf(c Code, format string, a ...any) error {
	return &Error{Code: c, Msg: fmt.Sprintf(format, a...)}
}

// CodeOf classifies any error returned by this package.
func CodeOf(err error) Code {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		return CodeNotFound
	case errors.Is(err, store.ErrConflict):
		return CodeConflict
	}
	return CodeInternal
}

// notFound maps store.ErrNotFound to a readable message and passes other
// errors through.
func notFound(err error, format string, a ...any) error {
	if errors.Is(err, store.ErrNotFound) {
		return errf(CodeNotFound, format, a...)
	}
	return err
}

func conflict(err error, format string, a ...any) error {
	if errors.Is(err, store.ErrConflict) {
		return errf(CodeConflict, format, a...)
	}
	return err
}
