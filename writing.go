// writing.go: what the model is writing, told before it is whole
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"encoding/json"
	"strings"
)

// maxHeadText bounds a text of a call told while it is written: a path, a
// title; not a page.
const maxHeadText = 512

// writing tells the calls of one answer as the model writes them
// (EventToolWriting): each at its name, then at each short text its
// input begins with. A consumer that stopped is seen at the next event.
func (r *run) writing() CallSink {
	type call struct{ id, name string }
	told := map[call]int{}  // 1 its name, and one for each short text told
	read := map[call]bool{} // read as far as it is
	return func(id, name, args string) {
		key := call{id, name}
		if read[key] {
			return
		}
		if _, ok := r.spec(name); !ok { // not whole yet, or made up
			return
		}
		read[key] = len(args) >= maxCallHead
		// a path may come after other short texts (an edit's)
		head, n := callHead(args)
		if n+1 <= told[key] {
			return
		}
		told[key] = n + 1
		_ = r.emit(Event{Kind: EventToolWriting, Call: &ToolCall{ID: id, Name: name, Input: head}})
	}
}

// callHead is the short texts args, not yet whole, begins with, and how
// many they are; nil when none is written yet.
func callHead(args string) (json.RawMessage, int) {
	d := json.NewDecoder(strings.NewReader(args))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, 0
	}
	head := map[string]string{}
	for {
		name, value, ok := nextField(d)
		if !ok {
			break
		}
		if text, ok := value.(string); ok && len(text) <= maxHeadText {
			head[name] = text
		}
	}
	if len(head) == 0 {
		return nil, 0
	}
	raw, _ := json.Marshal(head) // strings alone
	return raw, len(head)
}

// nextField is the next field of the object d is in, when it is whole and no
// object nor list.
func nextField(d *json.Decoder) (string, any, bool) {
	key, err := d.Token()
	name, named := key.(string)
	if err != nil || !named {
		return "", nil, false
	}
	value, err := d.Token()
	_, nested := value.(json.Delim)
	return name, value, err == nil && !nested
}
