// conversations_batch_test.go: several conversations changed at once
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"net/http"
	"strings"
	"testing"
)

// batch posts body to the batch's route and returns its answer.
func (a *api) batch(body string, want int) string {
	a.t.Helper()
	code, out := a.do("POST", "/v1/conversations/batch", body)
	if code != want {
		a.t.Fatalf("%s: %d %s", body, code, out)
	}
	return strings.TrimSpace(out)
}

// Conversations chosen by id are pinned, archived and deleted at once;
// the archived ones leave the list for their own, and come back.
func TestConversationsBatchByID(t *testing.T) {
	a := trips(t)
	a.batch(`{"action":"pin","ids":["chat-1","chat-3"]}`, http.StatusOK)
	if _, ids := a.listed("/v1/conversations"); ids != "chat-3,chat-1,chat-2" {
		t.Fatalf("pinned first: %s", ids)
	}
	a.batch(`{"action":"archive","ids":["chat-1","chat-2"]}`, http.StatusOK)
	if _, ids := a.listed("/v1/conversations"); ids != "chat-3" {
		t.Fatalf("the archived listed: %s", ids)
	}
	if total, ids := a.listed("/v1/conversations?archived=true"); total+" "+ids != "2 chat-2,chat-1" {
		t.Fatalf("archived: %s %s", total, ids)
	}
	a.batch(`{"action":"unarchive","ids":["chat-2"]}`, http.StatusOK)
	if out := a.batch(`{"action":"delete","ids":["chat-2","chat-2","nope"]}`, http.StatusOK); !strings.Contains(out, `"done":1,"ids":["chat-2"],"failed":[{"id":"nope"`) {
		t.Fatalf("delete: %s", out)
	}
	if _, ids := a.listed("/v1/conversations"); ids != "chat-3" {
		t.Fatalf("after delete: %s", ids)
	}
}

// All the conversations a list shows (its words, archived or not) are
// changed at once, those it does not show never.
func TestConversationsBatchAll(t *testing.T) {
	a := trips(t)
	if out := a.batch(`{"action":"archive","all":{"q":"trip"}}`, http.StatusOK); !strings.Contains(out, `"done":2`) {
		t.Fatalf("%s", out)
	}
	if _, ids := a.listed("/v1/conversations"); ids != "chat-3" {
		t.Fatalf("%s", ids)
	}
	a.batch(`{"action":"delete","all":{"archived":true}}`, http.StatusOK)
	if total, _ := a.listed("/v1/conversations?archived=true"); total != "0" {
		t.Fatalf("archived left: %s", total)
	}
	if _, ids := a.listed("/v1/conversations"); ids != "chat-3" {
		t.Fatalf("one not shown went: %s", ids)
	}
}

// A batch with no action it knows, or nothing chosen, changes nothing.
func TestConversationsBatchRefused(t *testing.T) {
	a := trips(t)
	for _, body := range []string{
		`{"action":"rename","ids":["chat-1"]}`,
		`{"action":"pin"}`,
		`{"action":"pin","ids":[]}`,
		`{"action":"pin","ids":["chat-1"],"all":{}}`,
		`{"action":"pin","ids":["../x"]}`,
	} {
		a.batch(body, http.StatusBadRequest)
	}
	if _, ids := a.listed("/v1/conversations"); ids != "chat-3,chat-2,chat-1" {
		t.Fatalf("%s", ids)
	}
}

// One archived leaves the top of the list with it; a message to one
// archived brings it back to the list.
func TestConversationArchivedUnpinnedAndBack(t *testing.T) {
	a := trips(t)
	a.batch(`{"action":"pin","ids":["chat-1"]}`, http.StatusOK)
	a.batch(`{"action":"archive","ids":["chat-1"]}`, http.StatusOK)
	var list []ConversationInfo
	a.json("GET", "/v1/conversations?archived=true", http.StatusOK, &list)
	if len(list) != 1 || list[0].Pinned || !list[0].Archived {
		t.Fatalf("%+v", list)
	}
	a.ran("chat-1", "and the hotel?")
	if _, ids := a.listed("/v1/conversations"); ids != "chat-1,chat-3,chat-2" {
		t.Fatalf("not back: %s", ids)
	}
}

// One archived and pinned comes back to the list: pinning brings it out
// of the archive, never both at once.
func TestConversationPinnedLeavesTheArchive(t *testing.T) {
	a := trips(t)
	a.batch(`{"action":"archive","ids":["chat-1"]}`, http.StatusOK)
	a.batch(`{"action":"pin","ids":["chat-1"]}`, http.StatusOK)
	if total, _ := a.listed("/v1/conversations?archived=true"); total != "0" {
		t.Fatalf("still archived: %s", total)
	}
	if _, ids := a.listed("/v1/conversations"); ids != "chat-1,chat-3,chat-2" {
		t.Fatalf("not pinned on top: %s", ids)
	}
}

// One a batch cannot change says why in the API's code and words, never
// the inner error.
func TestConversationsBatchFailedSaysWhy(t *testing.T) {
	a := trips(t)
	out := a.batch(`{"action":"archive","ids":["nope"]}`, http.StatusOK)
	if !strings.Contains(out, `"code":"SERVE_NOT_FOUND"`) || strings.Contains(out, "[SERVE_") {
		t.Fatalf("%s", out)
	}
}

// All those of one project, as the list's ?project=, and no other.
func TestConversationsBatchAllOfAProject(t *testing.T) {
	a := trips(t)
	a.batch(`{"action":"archive","all":{"project":"none-such"}}`, http.StatusOK)
	if _, ids := a.listed("/v1/conversations"); ids != "chat-3,chat-2,chat-1" {
		t.Fatalf("others archived: %s", ids)
	}
}

// The list sorted by title as a person reads it, a sort it does not know
// refused, and the archived counted for the app's switch.
func TestConversationsSortedAndArchivedCounted(t *testing.T) {
	a := trips(t)
	if _, ids := a.listed("/v1/conversations?sort=name"); ids != "chat-2,chat-1,chat-3" {
		t.Fatalf("by name: %s", ids)
	}
	if total, _ := a.listed("/v1/conversations?sort=created"); total != "3" {
		t.Fatalf("by date made: %s", total)
	}
	a.json("GET", "/v1/conversations?sort=size", http.StatusBadRequest, nil)
	a.batch(`{"action":"archive","ids":["chat-1","chat-2"]}`, http.StatusOK)
	resp := a.raw("GET", "/v1/conversations", "Authorization", "Bearer "+token)
	_ = resp.Body.Close()
	if n := resp.Header.Get("X-Archived-Count"); n != "2" {
		t.Fatalf("archived counted: %q", n)
	}
}
