// inside.go: the API asked from inside the program
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"

	"github.com/agilira/go-errors"
)

// Inside is a request of the API as the app's page makes it, for the host's
// own code (a tool that does what a button does): the same checks and the
// same effects, with no token as nothing leaves the program. It returns
// the answer's body, or the error the API gives.
func (s *Server) Inside(ctx context.Context, method, path string, body any) ([]byte, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, fail(ErrInput, "the request is not valid")
	}
	r, err := http.NewRequestWithContext(ctx, method, path, bytes.NewReader(data))
	if err != nil {
		return nil, fail(ErrInput, "the request is not valid")
	}
	r.Header.Set("Content-Type", "application/json")
	w := &answer{header: http.Header{}, code: http.StatusOK}
	jsonMuxErrors(s.routes()).ServeHTTP(w, r)
	switch {
	case w.code < http.StatusMultipleChoices:
		return w.body.Bytes(), nil
	case w.code < http.StatusBadRequest: // a path cleaned: nothing was done
		return nil, fail(ErrInput, "the request is not valid")
	case w.code == http.StatusNotFound:
		return nil, fail(ErrInput, "there is none with this ID")
	}
	var said struct {
		Error ErrorInfo `json:"error"`
	}
	if json.Unmarshal(w.body.Bytes(), &said) != nil || said.Error.Message == "" {
		return nil, fail(ErrInput, http.StatusText(w.code))
	}
	return nil, fail(errors.ErrorCode(said.Error.Code), said.Error.Message)
}

// answer keeps what a handler answers.
type answer struct {
	header http.Header
	body   bytes.Buffer
	code   int
	wrote  bool
}

func (a *answer) Header() http.Header { return a.header }

func (a *answer) WriteHeader(code int) {
	if !a.wrote {
		a.code, a.wrote = code, true
	}
}

func (a *answer) Write(p []byte) (int, error) {
	a.wrote = true
	return a.body.Write(p)
}
