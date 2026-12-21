// warm.go: a connection opened before the first call
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package openai

import (
	"context"
	"io"
	"net/http"
	"time"
)

// warmTimeout bounds a warm-up: it is never worth waiting longer.
const warmTimeout = 5 * time.Second

// warm sends a HEAD to the endpoint, with no key: whatever the answer
// (most refuse the method), the connection is open and kept in the
// client's pool for the call that follows.
func (p *provider) warm(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, warmTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, p.endpoint, nil)
	if err != nil {
		return
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
	_ = resp.Body.Close()
}
