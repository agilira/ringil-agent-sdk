// appsidebar.go: the app's sidebar, one list of places and chats (16/12)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agilira/ringil-agent-sdk/project"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// SideItem is a line of the sidebar: a project or a workspace (Place), or
// a chat in neither (Chat); Active is when it was last worked on.
type SideItem struct {
	Place  *project.Project        `json:"place,omitempty"`
	Chat   *serve.ConversationInfo `json:"chat,omitempty"`
	Active time.Time               `json:"active"`
	pinned bool
	name   string
}

// listSidebar is GET /v1/sidebar: the places and the chats in none, the
// pinned first, then the last worked on, those taken off left out until
// worked on again; a page at a time (?offset=, ?limit=, X-Total-Count).
func (c *cli) listSidebar(srv *serve.Server) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		offset, limit, err := serve.ListPage(r.URL.Query())
		if err != nil {
			fail(w, http.StatusBadRequest, "SIDEBAR", describe(err))
			return
		}
		chats, err := srv.Conversations(r.Context())
		if err != nil {
			fail(w, http.StatusInternalServerError, "SIDEBAR", describe(err))
			return
		}
		c.withProjects(w, func(s *project.Store) {
			places, err := s.List()
			if err != nil {
				projectFail(w, err)
				return
			}
			list := sidebar(places, chats)
			w.Header().Set("X-Total-Count", strconv.Itoa(len(list)))
			writeJSON(w, http.StatusOK, serve.Page(list, offset, limit))
		})
	}
}

// sidebar is the sidebar's list of places and chats, sorted.
func sidebar(places []project.Project, chats []serve.ConversationInfo) []SideItem {
	last := lastWorked(chats)
	known := map[string]bool{}
	list := []SideItem{}
	for i := range places {
		known[places[i].ID] = true
		if it, ok := placeItem(&places[i], last); ok {
			list = append(list, it)
		}
	}
	for i := range chats {
		if it, ok := chatItem(&chats[i], known); ok {
			list = append(list, it)
		}
	}
	slices.SortStableFunc(list, sideOrder)
	return list
}

// lastWorked is when each place's chats were last worked on or opened
// (21/12, Antonio: a chat, a place and a chat in a place go up alike).
func lastWorked(chats []serve.ConversationInfo) map[string]time.Time {
	last := map[string]time.Time{}
	for i := range chats {
		if chats[i].Project == "" || chats[i].Archived {
			continue
		}
		if t := chatActive(&chats[i]); t.After(last[chats[i].Project]) {
			last[chats[i].Project] = t
		}
	}
	return last
}

// chatActive is when a chat was last worked on or opened.
func chatActive(c *serve.ConversationInfo) time.Time {
	if c.Opened.After(c.Updated) {
		return c.Opened
	}
	return c.Updated
}

// placeItem is a project's or a workspace's line: its latest chat's time,
// its own making's without one; none archived, or taken off and not
// worked on since.
func placeItem(p *project.Project, last map[string]time.Time) (SideItem, bool) {
	active := p.Created
	for _, t := range []time.Time{last[p.ID], p.Opened} {
		if t.After(active) {
			active = t
		}
	}
	it := SideItem{Place: p, Active: active, pinned: p.Pinned, name: p.Name}
	return it, !p.Archived && shown(p.Pinned, p.Hidden, active)
}

// chatItem is a chat's line, if it is in no place (or in one gone: it
// would be nowhere, audit 16/12): when it was last worked on or opened
// (21/12, Antonio: as a place); none archived, or taken off and not
// worked on or opened since.
func chatItem(c *serve.ConversationInfo, known map[string]bool) (SideItem, bool) {
	active := chatActive(c)
	it := SideItem{Chat: c, Active: active, pinned: c.Pinned, name: c.Title}
	return it, !known[c.Project] && !c.Archived && shown(c.Pinned, c.Hidden, active)
}

// shown: a line is on the sidebar pinned, never taken off, or worked on
// after it was.
func shown(pinned bool, hidden, active time.Time) bool {
	return pinned || hidden.IsZero() || active.After(hidden)
}

// sideOrder: the pinned first, then the last worked on, then by name.
func sideOrder(a, b SideItem) int {
	if a.pinned != b.pinned {
		if a.pinned {
			return -1
		}
		return 1
	}
	if n := b.Active.Compare(a.Active); n != 0 {
		return n
	}
	return strings.Compare(a.name, b.name)
}
