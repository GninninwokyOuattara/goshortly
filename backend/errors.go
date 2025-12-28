package main

import (
	"errors"
	"fmt"
)

var (
	// Domain/Service Errors
	ErrAlreadyExists    = errors.New("resource already exists")
	ErrConflict         = errors.New("resource conflict")
	ErrInternal         = errors.New("internal server error")
	ErrNotFound         = errors.New("resource not found")
	ErrShortUrlNotFound = errors.New("short url not found")
	ErrTokenNotFound    = errors.New("token not found")
	ErrUnauthorized     = errors.New("unauthorized")

	// Validation Errors
	ErrInvalidInput  = errors.New("invalid input")
	ErrFieldRequired = errors.New("missing required field")
	ErrMalformedJSON = errors.New("malformed request body")
)

type GsError struct {
	Type     error
	Message  string
	Internal error
}

func (g *GsError) Error() string {
	if g.Internal != nil {
		return fmt.Sprintf("%s: %v", g.Message, g.Internal)
	}
	return g.Message
}

func (g *GsError) Unwrap() error {
	return g.Type
}
