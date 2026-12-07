// errors.go: error codes shared by the agent and its adapters
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	stderrors "errors"
	"time"

	"github.com/agilira/go-errors"
)

// Provider error codes. Adapters classify every failure into one of these, so
// hosts and decorators react to the kind of failure, never to vendor text.
const (
	// ErrProviderConfig: the adapter was configured badly.
	ErrProviderConfig errors.ErrorCode = "PROVIDER_CONFIG"
	// ErrProviderNotFound: the provider has no such model, or the address
	// is wrong (404). The model's fault, not the request's: another model
	// may answer.
	ErrProviderNotFound errors.ErrorCode = "PROVIDER_NOT_FOUND"
	// ErrProviderAuth: the credential is missing or was refused.
	ErrProviderAuth errors.ErrorCode = "PROVIDER_AUTH"
	// ErrProviderRate: the provider asked to slow down. Retryable.
	ErrProviderRate errors.ErrorCode = "PROVIDER_RATE"
	// ErrProviderUnavailable: server error or network failure before a
	// response arrived. Retryable.
	ErrProviderUnavailable errors.ErrorCode = "PROVIDER_UNAVAILABLE"
	// ErrProviderContext: the request does not fit the model's context.
	ErrProviderContext errors.ErrorCode = "PROVIDER_CONTEXT"
	// ErrProviderInput: the provider refused the request.
	ErrProviderInput errors.ErrorCode = "PROVIDER_INPUT"
	// ErrProviderResponse: the provider answered with something malformed.
	ErrProviderResponse errors.ErrorCode = "PROVIDER_RESPONSE"
	// ErrProviderInterrupted: the response stopped before it was complete.
	// Retryable: a model call has no external effects.
	ErrProviderInterrupted errors.ErrorCode = "PROVIDER_INTERRUPTED"
)

// saidKey is the error context key holding a refusal's reason in the
// provider's words.
const saidKey = "provider_said"

// WithProviderSaid records why the provider refused a request, in its
// own words, already cleaned and bounded by the adapter. It stays out of
// the error's message and user message, which reach models and the
// person using the app.
func WithProviderSaid(err *errors.Error, said string) *errors.Error {
	if said != "" {
		err = err.WithContext(saidKey, said)
	}
	return err
}

// ProviderSaid is why the provider refused a request, in its words, ""
// when err carries none. It is for whoever runs the app, to diagnose:
// its log (eventlog writes it), its diagnostics. Never to a model (a
// hostile server writes what it likes there), and never to the person
// using the app, for whom the app is the provider (07/12).
func ProviderSaid(err error) string {
	for e := err; e != nil; e = stderrors.Unwrap(e) {
		if coded, ok := e.(*errors.Error); ok && coded.Context != nil {
			if said, ok := coded.Context[saidKey].(string); ok && said != "" {
				return said
			}
		}
	}
	return ""
}

// retryAfterKey is the error context key holding a provider's Retry-After.
const retryAfterKey = "retry_after"

// WithRetryAfter records how long the provider asked to wait before retrying.
func WithRetryAfter(err *errors.Error, wait time.Duration) *errors.Error {
	if wait > 0 {
		err = err.WithContext(retryAfterKey, wait)
	}
	return err
}

// RetryAfter returns the wait a provider asked for, if err carries one.
func RetryAfter(err error) (time.Duration, bool) {
	var structured *errors.Error
	if !stderrors.As(err, &structured) || structured.Context == nil {
		return 0, false
	}
	wait, ok := structured.Context[retryAfterKey].(time.Duration)
	return wait, ok && wait > 0
}
