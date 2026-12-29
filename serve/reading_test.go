package serve

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/session/file"
)

func seedChat(t *testing.T, ctx context.Context) agent.Store {
	t.Helper()
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sess, err := store.Open(ctx, "c1")
	if err != nil {
		t.Fatal(err)
	}
	sent := agent.Message{Role: agent.RoleUser, Parts: []agent.Part{{Type: agent.PartText, Text: "see"}, {Type: agent.PartDocument, MIME: "application/pdf", Data: []byte("%PDF-1.4 x")}}}
	if err := sess.Append(ctx, sent); err != nil {
		t.Fatal(err)
	}
	if err := sess.Close(); err != nil {
		t.Fatal(err)
	}
	return store
}

func readChatOnce(ctx context.Context, srv *Server, i int) error {
	switch i % 3 {
	case 0:
		_, err := srv.Attachment(ctx, "c1", 0, 0)
		return err
	case 1:
		_, err := srv.History(ctx, "c1", 0, 10)
		return err
	default:
		_, err := srv.LastInput(ctx, "c1", 0)
		return err
	}
}

// A chat's history and files asked all together are all given: the file
// store opens a session for one alone (audit 29/12: a file sent failed
// three times in ten).
func TestReadsOfOneChatTogether(t *testing.T) {
	ctx := context.Background()
	store := seedChat(t, ctx)
	a := newAPI(t, Config{Store: store, Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New()})}})
	var wg sync.WaitGroup
	for i := range 60 {
		wg.Go(func() {
			if err := readChatOnce(ctx, a.srv, i); err != nil {
				t.Errorf("%d: %v", i, err)
			}
		})
	}
	wg.Wait()
	if n := len(a.srv.reading.keys); n != 0 {
		t.Errorf("%d kept", n)
	}
}

// Who waits leaves when its request ends, and keeps no one behind.
func TestReadingLeft(t *testing.T) {
	var q queues
	done, err := q.take(context.Background(), "a")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer stop()
	if _, err := q.take(ctx, "a"); err == nil {
		t.Fatal("two at once")
	}
	other, err := q.take(context.Background(), "b") // another chat waits for none
	if err != nil {
		t.Fatal(err)
	}
	other()
	done()
	if len(q.keys) != 0 {
		t.Fatal(q.keys)
	}
}

// A frame is told why its file is not there, never given an error to read.
func TestAttachmentNotShown(t *testing.T) {
	for code, why := range map[int]string{http.StatusNotFound: "{gone:true}", http.StatusRequestEntityTooLarge: "{large:true}", http.StatusConflict: "{failed:true}"} {
		w := httptest.NewRecorder()
		notShown(w, code)
		if w.Code != code || !strings.Contains(w.Body.String(), why) || !strings.HasPrefix(w.Header().Get("Content-Security-Policy"), "sandbox allow-scripts;") {
			t.Errorf("%d: %v %s", w.Code, w.Header(), w.Body)
		}
	}
}
