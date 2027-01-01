// http.go: the HTTP API
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	stderrors "errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/picture"
)

// maxBody bounds a request body.
const maxBody = 1 << 20

// heartbeat keeps an idle event stream open through proxies and tells a
// reader the server is alive.
var heartbeat = 15 * time.Second

// writeTimeout bounds one write to a stream's reader.
var writeTimeout = 30 * time.Second

// Handler is the API:
//
//	GET    /v1/profiles                          the profiles
//	POST   /v1/runs                              {"profile","input","conversation"?,"project"?,"mode"?,"model"?,"attachments"?} starts a run;
//	                                             attachments: [{"mime","data"}], data in base64, images and PDFs
//	                                             {"again":index} in place of the input sends the conversation's last message once more
//	                                             {"open":{"artifact","canvas"?,"tabs"?}} what is open beside the chat, of any kind, edited in the Canvas or not, and its tabs: the agent is told it at each turn
//	GET    /v1/runs                              the runs kept
//	GET    /v1/runs/{id}                         a run
//	GET    /v1/runs/{id}/events                  its events, as Server-Sent Events (Last-Event-ID or ?after= to resume);
//	                                             a worker's carry parent, worker and task (its done is not the run's), a "moved" says the chat went on in another place, or what it renamed has its new IDs: the run ends at run_end
//	POST   /v1/runs/{id}/cancel                  stop it
//	POST   /v1/runs/{id}/tasks/{task}/stop       stop one of its workers (the task's number): the agent goes on, told
//	POST   /v1/runs/{id}/approvals/{approval}    {"allow", "remember"?, "message"?} answer a waiting tool call
//	DELETE /v1/runs/{id}                         forget a finished run
//	GET    /v1/conversations                     the conversations kept: the pinned first, each part the latest changed first (?sort=created|name), the archived ones apart (?archived=true, any: both, those last; X-Archived-Count), of a project (?project=), with words (?q=), a page at a time (?offset=&limit=, X-Total-Count)
//	POST   /v1/conversations/batch               {"action":"pin|unpin|archive|unarchive|delete","ids"|"all":{"q","archived"}} several at once: {"done","failed":[{"id","error"}]}
//	GET    /v1/conversations/{id}/messages       a page of its messages (?from=&limit=; the last 200 by default)
//	GET    /v1/conversations/{id}/messages/{index}/attachments/{n}  a message's n-th image (as itself) or PDF (downloaded)
//	POST   /v1/conversations/{id}/messages/{index}/attachments/{n}/open  {"folder"?} opens a file or folder sent, where the host opens files
//	POST   /v1/conversations/{id}/messages/{index}/attachments/{n}/artifact  a PDF or an Office file sent as an artifact, to show: got by its id, in no list ("sent")
//	POST   /v1/uploads?path=&batch=                 a file to send (application/octet-stream), kept in Uploads: {"path","batch","bytes"}
//	DELETE /v1/uploads?path=                        a file kept as above and not sent after all, removed (its batch with it, once empty); 204
//	PATCH  /v1/conversations/{id}                {"title"?,"pinned"?,"archived"?,"project"?,"mode"?,"model"?,"hidden"?} rename it, pin or unpin it, archive it, move it to a project ("" out of one), set its approvals or its model, take it off the app's sidebar until worked on again (or back)
//	DELETE /v1/conversations/{id}                delete it
//	POST   /v1/conversations/{id}/move           {"project"} move a chat not working into a project or a workspace, its works made in the working folder with it: {"project","moved":[{"title","folder"}],"kept":[{"title","folder","reason"}],"ids":{old:new}}; reason exists, busy, no_folder or failed
//	GET    /v1/artifacts                         {"open","artifacts"}: the documents the agents made whose file is there (never a media: the chats and the gallery have them), the latest changed first (?sort=created|name|opened: the last opened, else changed), of one project (?project=: where it is, else its chat's) and of one category (?type=), whose names, or their chat's, have some words (?q=), a page at a time (?offset=&limit=, X-Total-Count), each with its conversation, state (present, changed) and category; open: this server opens them (else the app downloads)
//	GET    /v1/artifacts/{id}                    one, as the list has it
//	GET    /v1/conversations/{id}/artifacts      the same, of one conversation
//	GET    /v1/artifacts/{id}/content            the file: an image or PDF as itself, a page (an email as its page, its head with ?headers) with ?view in a sandbox of no origin, text as text/plain, else (or ?download) a download
//	PUT    /v1/artifacts/{id}/content            a document's text from the app (its autosave), with If-Match the version read (the ETag of GET content: its text's digest, never the list's version, a stamp for caches): 409 {"error","version"} if the document changed since (the agent, another program: never overwritten), 428 without If-Match; a step of the person's; {"version"} (with Config.Revisions)
//	GET    /v1/artifacts/{id}/preview            the picture of its card on the Artifacts page, a WebP, at ?v= the "preview" the list says (with Config.Draw)
//	POST   /v1/artifacts/{id}/preview            {"preview"} draw it anew, when the list says "preview_due": answered once it is kept; 422 when the file cannot be drawn
//	GET    /v1/fonts                             {"system","google"}: the typefaces a document may take, [{"name","kind"?,"source"}] each: the computer's (kind mono or none), then Google Fonts' (sans, serif, mono, display, handwriting; most used first; none without Config.Fonts)
//	GET    /v1/fonts/css?family=[&preview]       a Google family's CSS, its files served here (fetched once, then kept: Config.Fonts); preview: its name alone, under "<family> preview"; 404 not Google's, 502 Google not answering
//	GET    /v1/fonts/file/{family}/{name}        a file of a family's, as its CSS names it: fetched the first time
//	GET    /v1/pagefonts/{key}/...               what the pages shown ask of Google Fonts, stylesheets and files, kept here; no session, the key is theirs
//	GET    /v1/artifacts/{id}/style             a document's style as its page is laid out, {"style","problems"?,"version"}: its .style.json over the default (the default alone when it has problems), version its file's digest
//	PUT    /v1/artifacts/{id}/style             change it from the app: a JSON merge patch (null: the default's again) over what the file says, with If-Match the version read: 409 {"error","version"} if it changed since, 428 without; 400 {"error","problems"} when the style made has some; a step of the person's; {"version"}
//	GET    /v1/artifacts/{id}/steps              a document's steps, {"at","steps":[{"by","run","at"}]}: by person (the writing between two turns), agent (one turn, its run) or outside (as found)
//	POST   /v1/artifacts/{id}/back               the step before, its files written over the document (a change not yet a step becomes one first): {"version","at","by"}; 409 when there is none
//	POST   /v1/artifacts/{id}/forward            the step after again, the same way
//	POST   /v1/artifacts/{id}/open               {"folder"?} open the file with the computer's program, or its folder (with Config.Open); the file opened is its last opened
//	POST   /v1/artifacts/{id}/viewed             a person looked at it in the app (shown, played, downloaded): 204, its "opened" now
//	POST   /v1/artifacts/{id}/documents          {"title"} the «+» of its tab: an empty document named as its title (the next free name), of its chat, in its work (its folder's folder; else beside it, in its set, one made of the two for none): 201 with it as the list has it
//	GET    /v1/artifacts/{id}/details           what a person said of its work (T3b, «Edit details»): {"description","context":[{"id","name","size","media_type"?,"artifact"?,"gallery"?,"missing"?}]}: one with artifact (its work's key) or gallery (its item's ID) is linked, read where it is and named as it is now, missing when it is there no more
//	PUT    /v1/artifacts/{id}/details           {"description","keep":[ids],"add":[{"name","data"(base64)}],"link":[{"artifact"} or {"gallery"}]} its work's details, whole: the context's files kept, then the ones added, then those linked (by the ID of an artifact, its whole work, or of a gallery's item: never copied, each once, never itself), each one added with its text read (a document, a PDF, text in UTF-8), a picture, a sound or a video as it is (at most 20 in all, a file of 20 MB): all or nothing; the details as GET says them
//	PUT    /v1/artifacts/{id}/order             {"ids"} the tabs of its work in that order (T3: dragged), its files' IDs; a work's other files after; 204
//	PATCH  /v1/artifacts/{id}                    {"title"} rename its work, its folder renamed with it (a set's, its title alone); with ?only=file, or of no work, its file (a title is its file's name: its style, steps, rows in every chat follow, each a new ID): it as the list has it at its place, "moved" each moved row's new ID by its old; 409 while a chat with it works, 409 SERVE_TAKEN when its name is another's in its folder
//	POST   /v1/artifacts/{id}/move               {"project"} move its work (one of the working folder itself) into that project's folder, one of its "moves": the work as it is there, a new ID, "moved" each moved row's new ID by its old
//	DELETE /v1/artifacts/{id}                    take its work off the list (a media, itself), its files away with it, its documents' styles too (with Config.Delete; ?forever=true with Config.Erase); with ?only=file, its file alone (its tab's ⋯), its work forgotten when it was its last
//	GET    /v1/gallery                           {"open","items"}: the media made (each kept as it is made) and those sent to it, the bookmarked first ("saved"), then the latest kept first (?sort=changed|name|opened: the last opened, else changed), of one type (?type=image|video|audio), of a project (?project=), the bookmarked only (?saved=1), with words (?q=), a page at a time (?offset=&limit=, X-Total-Count); each with its shape (width, height, duration)
//	POST   /v1/gallery                           {"artifact","title"?,"tags"?} keep an artifact's media, a copy of its own (a media made is kept as it is made: this is for one that was not): 201, or 200 with the item of the same content
//	GET    /v1/gallery/{id}                      one item
//	GET    /v1/gallery/{id}/content              its copy as itself (an SVG in a sandbox), in ranges, kept by the browser; ?download a download; a picture at ?size=small|medium|large|original (its long side 800, 1600, 2560 pixels, never larger than it is) in its own format or as a WebP (?webp), made once and kept
//	POST   /v1/gallery/{id}/open                 {"folder"?} open the copy with the computer's program, or its folder (with Config.Open); the copy opened is its last opened
//	POST   /v1/gallery/{id}/viewed               a person looked at it in the app (shown, played, downloaded): 204, its "opened" now
//	PATCH  /v1/gallery/{id}                      {"title"?,"tags"?,"projects"?,"color"?,"saved"?} write about it, link it to projects (each there), mark it with a colour, bookmark it (saved: not a change, its "updated" stays)
//	DELETE /v1/gallery/{id}                      delete it and its copy; the artifact it came from stays
//	PUT    /v1/gallery/{id}/poster               a video's frame (image/jpeg), drawn by the app: its picture in the grid, as ?thumb
//	POST   /v1/gallery/upload?name=&project=    a file of the computer (application/octet-stream), its type from its name: 201 with the item, or 200 with the one of the same content; linked to project if given
//	POST   /v1/gallery/batch                     {"action":"delete"|"unlink","project"?,"ids"|"all":{"type","q","project"}} several deleted at once, or taken out of a project (unlink, its project): {"done","ids","failed":[{"id","code","error"}]}
//	GET    /v1/audio                             {"transcribe","speech"} which halves of the voice are on
//	POST   /v1/audio/transcriptions              the recording as the body (audio/webm, ogg, mpeg, wav, mp4) → {"text"}
//	POST   /v1/audio/speech                      {"text"} → the audio, its type in Content-Type
//	POST   /v1/signin-links                      {"path"} a new sign-in link of the app (with Config.App)
//	POST   /v1/signout                           end the browser's session
//	GET    /signin?code=                         the app's sign-in: a session cookie, then the app; no token needed
//	GET    /v1/signin                            {"needed","container"}: the app always signs in; container, a new link through docker exec
//	GET    /...                                  the app's files (with Config.App); no token needed
//	GET    /health                               {"status":"ok"}, or 503 {"status":"closing"}; no token needed
//
// /health tells a supervisor (systemd, Docker, a load balancer on this
// machine) whether the server answers, and nothing else: it is the one
// path served without the token, still to the loopback name only and
// not to web pages.
func (s *Server) Handler() http.Handler {
	guarded := s.Guard(jsonMuxErrors(s.routes()))
	if s.cfg.App == nil {
		return s.fromPeers(s.besidePageFonts(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/health" {
				s.health(w, r)
				return
			}
			guarded.ServeHTTP(w, r)
		})))
	}
	return s.fromPeers(s.besidePageFonts(s.withApp(s.mountMatcher(), guarded)))
}

// besidePageFonts is next, but for what the pages shown, which have no
// session to ask with, are given: their typefaces (PageFonts), and the
// library an Office file is drawn with (OfficeFiles).
func (s *Server) besidePageFonts(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if loopbackHost(r.Host) && strings.HasPrefix(r.URL.Path, s.pageFonts.path) {
			s.pageFonts.ServeHTTP(w, r)
			return
		}
		if loopbackHost(r.Host) && strings.HasPrefix(r.URL.Path, s.office.path) {
			s.office.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// routes are the API's, the mounted ones too, with no guard: Handler puts
// it before them.
func (s *Server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/profiles", func(w http.ResponseWriter, _ *http.Request) { respond(w, http.StatusOK, s.profilesForApp()) })
	mux.HandleFunc("POST /v1/runs", s.start)
	mux.HandleFunc("GET /v1/runs", func(w http.ResponseWriter, _ *http.Request) { respond(w, http.StatusOK, s.List()) })
	mux.HandleFunc("GET /v1/runs/{id}", s.get)
	mux.HandleFunc("GET /v1/runs/{id}/events", s.events)
	mux.HandleFunc("POST /v1/runs/{id}/cancel", s.cancel)
	mux.HandleFunc("POST /v1/runs/{id}/tasks/{task}/stop", s.stopTask)
	mux.HandleFunc("POST /v1/runs/{id}/approvals/{approval}", s.decide)
	mux.HandleFunc("DELETE /v1/runs/{id}", s.forget)
	mux.HandleFunc("GET /v1/conversations", s.listConversations)
	mux.HandleFunc("GET /v1/conversations/{id}", s.oneConversation)
	mux.HandleFunc("GET /v1/conversations/{id}/messages", s.history)
	mux.HandleFunc("GET /v1/conversations/{id}/messages/{index}/attachments/{n}", s.attachment)
	mux.HandleFunc("POST /v1/conversations/{id}/messages/{index}/attachments/{n}/open", s.openSent)
	mux.HandleFunc("POST /v1/conversations/{id}/messages/{index}/attachments/{n}/artifact", s.sentArtifact)
	mux.HandleFunc("POST /v1/uploads", s.uploadFile)
	mux.HandleFunc("DELETE /v1/uploads", s.dropUpload)
	mux.HandleFunc("POST /v1/conversations/batch", s.batchConversations)
	mux.HandleFunc("PATCH /v1/conversations/{id}", s.changeConversation)
	mux.HandleFunc("DELETE /v1/conversations/{id}", s.deleteConversation)
	mux.HandleFunc("POST /v1/conversations/{id}/move", s.moveConversation)
	mux.HandleFunc("GET /v1/artifacts", s.allArtifacts)
	mux.HandleFunc("GET /v1/conversations/{id}/artifacts", s.conversationArtifacts)
	mux.HandleFunc("GET /v1/artifacts/{id}", s.oneArtifact)
	mux.HandleFunc("GET /v1/artifacts/{id}/content", s.artifactContent)
	mux.HandleFunc("PUT /v1/artifacts/{id}/content", s.writeDocument)
	mux.HandleFunc("GET /v1/artifacts/{id}/notes", s.pdfNotes)
	mux.HandleFunc("POST /v1/artifacts/{id}/notes", s.changeNotes)
	mux.HandleFunc("GET /v1/artifacts/{id}/preview", s.artifactPreview)
	mux.HandleFunc("POST /v1/artifacts/{id}/preview", s.newPreview)
	mux.HandleFunc("GET /v1/fonts", s.listFonts)
	mux.HandleFunc("GET /v1/fonts/css", s.fontCSS)
	mux.HandleFunc("GET "+fontRoute+"/{family}/{name}", s.fontFile)
	mux.HandleFunc("GET /v1/artifacts/{id}/details", s.detailsOf)
	mux.HandleFunc("PUT /v1/artifacts/{id}/details", s.writeDetails)
	mux.HandleFunc("GET /v1/artifacts/{id}/style", s.styleOf)
	mux.HandleFunc("PUT /v1/artifacts/{id}/style", s.writeStyle)
	mux.HandleFunc("GET /v1/artifacts/{id}/steps", s.documentSteps)
	mux.HandleFunc("POST /v1/artifacts/{id}/back", s.documentBack)
	mux.HandleFunc("POST /v1/artifacts/{id}/forward", s.documentForward)
	mux.HandleFunc("POST /v1/artifacts/{id}/open", s.openArtifact)
	mux.HandleFunc("POST /v1/artifacts/{id}/viewed", s.viewedArtifact)
	mux.HandleFunc("POST /v1/artifacts/{id}/documents", s.createDocument)
	mux.HandleFunc("PUT /v1/artifacts/{id}/order", s.orderTabs)
	mux.HandleFunc("PATCH /v1/artifacts/{id}", s.renameArtifact)
	mux.HandleFunc("DELETE /v1/artifacts/{id}", s.forgetArtifact)
	mux.HandleFunc("POST /v1/artifacts/{id}/move", s.moveArtifact)
	mux.HandleFunc("GET /v1/gallery", s.galleryList)
	mux.HandleFunc("POST /v1/gallery", s.gallerySave)
	mux.HandleFunc("POST /v1/gallery/batch", s.galleryBatch)
	mux.HandleFunc("POST /v1/gallery/upload", s.galleryUpload)
	mux.HandleFunc("GET /v1/gallery/{id}", s.galleryOne)
	mux.HandleFunc("GET /v1/gallery/{id}/content", s.galleryContent)
	mux.HandleFunc("POST /v1/gallery/{id}/open", s.galleryOpen)
	mux.HandleFunc("POST /v1/gallery/{id}/viewed", s.galleryViewed)
	mux.HandleFunc("PATCH /v1/gallery/{id}", s.galleryUpdate)
	mux.HandleFunc("PUT /v1/gallery/{id}/poster", s.galleryPoster)
	mux.HandleFunc("DELETE /v1/gallery/{id}", s.galleryRemove)
	mux.HandleFunc("GET /v1/audio", s.audioInfo)
	mux.HandleFunc("POST /v1/audio/transcriptions", s.transcribe)
	mux.HandleFunc("POST /v1/audio/warm", s.warmVoice)
	mux.HandleFunc("POST /v1/audio/speech", s.speak)
	mux.HandleFunc("POST /v1/signin-links", s.signInLink)
	mux.HandleFunc("POST /v1/signout", s.signOut)
	s.mu.Lock()
	for pattern, h := range s.mounts {
		mux.Handle(pattern, h)
	}
	s.mu.Unlock()
	return mux
}

// fromPeers, in a container, answers only the loopback and Config.Peers:
// there the Host header, which the client writes, says nothing of where
// a request comes from.
func (s *Server) fromPeers(next http.Handler) http.Handler {
	if !s.cfg.Container {
		return next // a loopback listener: only this machine reaches it
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.peer(r.RemoteAddr) {
			failure(w, http.StatusForbidden, fail("SERVE_PEER", "requests come from the host only: publish the port on its loopback (-p 127.0.0.1:8765:8765)"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) peer(remote string) bool {
	ap, err := netip.ParseAddrPort(remote)
	if err != nil {
		return false
	}
	ip := ap.Addr().Unmap()
	if ip.IsLoopback() {
		return true
	}
	for _, p := range s.cfg.Peers {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// withApp is the API beside the app: its files and its sign-in, to the
// loopback name only.
func (s *Server) withApp(mounts *http.ServeMux, guarded http.Handler) http.Handler {
	app := s.appFiles()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/health":
			s.health(w, r)
		case !loopbackHost(r.Host):
			failure(w, http.StatusForbidden, fail("SERVE_HOST", "requests must name the loopback host"))
		case r.URL.Path == "/signin":
			s.signIn(w, r)
		case r.URL.Path == "/v1/signin": // asked before any session
			s.signInNeeded(w, r)
		case !strings.HasPrefix(r.URL.Path, "/v1/") && !s.mounted(mounts, r):
			app.ServeHTTP(w, r)
		default:
			guarded.ServeHTTP(w, r)
		}
	})
}

// mountMatcher builds a path-only mux for mounted handlers so a request
// with a different HTTP method still routes to Guard rather than appFiles.
func (s *Server) mountMatcher() *http.ServeMux {
	matcher := http.NewServeMux()
	seen := map[string]bool{}
	noop := func(http.ResponseWriter, *http.Request) {}
	s.mu.Lock()
	defer s.mu.Unlock()
	for pattern := range s.mounts {
		if _, p, ok := strings.Cut(pattern, " "); ok && p != "" {
			pattern = p
		}
		if !seen[pattern] {
			seen[pattern] = true
			matcher.HandleFunc(pattern, noop)
		}
	}
	return matcher
}

// mounted: a handler the host mounted answers r (an A2A endpoint,
// /metrics): it stays behind the guard, not taken for an app's route.
func (s *Server) mounted(mux *http.ServeMux, r *http.Request) bool {
	_, pattern := mux.Handler(r)
	return pattern != ""
}

// signInLink makes a new sign-in link of the app; bearer token only.
func (s *Server) signInLink(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "" || !s.bearerOK(r) {
		failure(w, http.StatusForbidden, fail("SERVE_AUTH", "sign-in links require the bearer token"))
		return
	}
	p := s.SignInPath()
	if p == "" {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "the server has no app"))
		return
	}
	respond(w, http.StatusCreated, map[string]string{"path": p})
}

// health answers whether the server takes runs.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	switch {
	case !loopbackHost(r.Host):
		failure(w, http.StatusForbidden, fail("SERVE_HOST", "requests must name the loopback host"))
	case r.Header.Get("Origin") != "":
		failure(w, http.StatusForbidden, fail("SERVE_ORIGIN", "requests from web pages are refused"))
	case r.Method != http.MethodGet && r.Method != http.MethodHead:
		w.Header().Set("Allow", "GET, HEAD")
		failure(w, http.StatusMethodNotAllowed, fail("SERVE_METHOD", "health is read with GET"))
	case s.ctx.Err() != nil:
		w.Header().Set("Cache-Control", "no-store")
		respond(w, http.StatusServiceUnavailable, map[string]string{"status": "closing"})
	default:
		w.Header().Set("Cache-Control", "no-store")
		out := map[string]string{"status": "ok"}
		if nonce := r.URL.Query().Get("proof"); nonce != "" {
			if !validNonce(nonce) {
				failure(w, http.StatusBadRequest, fail("SERVE_PROOF", "proof is 32 to 64 hex digits"))
				return
			}
			local, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
			if local == nil {
				failure(w, http.StatusBadRequest, fail("SERVE_PROOF", "no local address to prove"))
				return
			}
			out["proof"] = Proof(s.cfg.Token, nonce, local.String())
		}
		respond(w, http.StatusOK, out)
	}
}

// Proof is what serve answers to /health?proof=<nonce>: HMAC-SHA256 of
// the nonce and the address the request reached (the listener's, never
// the Host the client wrote) under serve's token, in hex. A client that
// holds the token checks it, with the address it called, before sending
// the token: whatever else answers on the port cannot make it, nor relay
// it from a serve on another address, and learns nothing of the token.
func Proof(token, nonce, addr string) string {
	m := hmac.New(sha256.New, []byte(token))
	m.Write([]byte("ringil serve proof " + nonce + " " + addr))
	return hex.EncodeToString(m.Sum(nil))
}

func validNonce(n string) bool {
	if len(n) < 32 || len(n) > 64 {
		return false
	}
	_, err := hex.DecodeString(n)
	return err == nil && len(n)%2 == 0
}

// jsonMuxErrors has the mux's own 404 and 405 (plain text) said in the
// API's JSON, their status and Allow kept: a client reads one shape of
// error (found 27/11).
func jsonMuxErrors(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := mux.Handler(r); pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}
		rec := &muxError{ResponseWriter: w}
		mux.ServeHTTP(rec, r)
	})
}

// muxError turns the mux's plain-text answer into the JSON error.
type muxError struct {
	http.ResponseWriter
	wrote bool
}

func (m *muxError) WriteHeader(code int) {
	if m.wrote {
		return
	}
	m.wrote = true
	h := m.ResponseWriter.Header()
	h.Del("Content-Type")
	h.Del("X-Content-Type-Options")
	msg := "no such route"
	if code == http.StatusMethodNotAllowed {
		msg = "this route does not take this method (Allow says which)"
	}
	failure(m.ResponseWriter, code, fail(map[bool]errors.ErrorCode{true: ErrNotFound, false: "SERVE_METHOD"}[code == http.StatusNotFound], msg))
}

func (m *muxError) Write(p []byte) (int, error) {
	if !m.wrote {
		m.WriteHeader(http.StatusNotFound)
	}
	return len(p), nil // the mux's text: replaced by the JSON
}

func (s *Server) bearerOK(r *http.Request) bool {
	want := []byte("Bearer " + s.cfg.Token)
	return subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), want) == 1
}

// Guard admits to next only the token's holder, by loopback name, not
// from a browser page: what the API itself requires, for a host mounting
// more on the same listener (an A2A endpoint).
func (s *Server) Guard(next http.Handler) http.Handler {
	return s.fromPeers(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case !loopbackHost(r.Host):
			// DNS rebinding: a page whose name now points at 127.0.0.1.
			failure(w, http.StatusForbidden, fail("SERVE_HOST", "requests must name the loopback host"))
		case s.signedIn(r): // the app's own page, signed in
			w.Header().Set("Cache-Control", "no-store")
			next.ServeHTTP(w, r)
		case r.Header.Get("Origin") == "" && s.bearerOK(r): // the token's holder, not a page: as ever
			w.Header().Set("Cache-Control", "no-store")
			next.ServeHTTP(w, r)
		case s.cfg.App != nil && sameOrigin(r): // the app's own page, its session gone: one answer, whatever the method
			failure(w, http.StatusUnauthorized, fail(ErrSignedOut, "signed out: open a new sign-in link (ringil serve link)"))
		case r.Header.Get("Origin") != "":
			failure(w, http.StatusForbidden, fail("SERVE_ORIGIN", "requests from web pages are refused"))
		case !s.bearerOK(r):
			w.Header().Set("WWW-Authenticate", "Bearer")
			failure(w, http.StatusUnauthorized, fail("SERVE_AUTH", "a valid bearer token is required"))
		default:
			w.Header().Set("Cache-Control", "no-store")
			next.ServeHTTP(w, r)
		}
	}))
}

func loopbackHost(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

type startIn struct {
	Profile      string            `json:"profile"`
	Input        string            `json:"input"`
	Conversation string            `json:"conversation,omitempty"`
	Project      string            `json:"project,omitempty"`
	Mode         agent.Mode        `json:"mode,omitempty"`
	Model        string            `json:"model,omitempty"`
	Thinking     string            `json:"thinking,omitempty"`
	Media        map[string]string `json:"media,omitempty"`
	Memory       string            `json:"memory,omitempty"`
	Work         string            `json:"work,omitempty"`
	Open         Open              `json:"open,omitzero"`
	Attachments  []attachmentIn    `json:"attachments,omitempty"`
	Files        []sentIn          `json:"files,omitempty"` // uploaded first
	Links        []string          `json:"links,omitempty"`
	// Mentions are what the input names with @ (Mention).
	Mentions []Mention `json:"mentions,omitempty"`
	// Again is the index of the conversation's last message, to send it
	// once more (LastInput) in place of an input of its own.
	Again *int `json:"again,omitempty"`
	// Compact asks the run to sum up the conversation (/compact, 15/12),
	// keeping in particular what it says, in place of an input.
	Compact *string `json:"compact,omitempty"`
}

// attachmentIn is an image or a PDF sent with the input; its type is its
// MIME's, checked against its bytes.
type attachmentIn struct {
	MIME string `json:"mime"`
	Data []byte `json:"data"` // base64 in the JSON
	// Name is the file's name on the person's computer: an image is kept
	// under it (keptImages).
	Name string `json:"name,omitempty"`
}

// Bounds of a run's input: a PDF of 20 MiB is about 27 MiB in base64.
const (
	maxAttachments = 20
	maxRunBody     = 64 << 20
)

// message is the input as a user message, its attachments as parts.
func (in startIn) message() (agent.Message, error) {
	switch {
	case len(in.Input) > maxBody: // the room is for attachments, not text
		return agent.Message{}, fail(ErrInput, "the input text is at most 1 MiB")
	case len(in.Attachments)+len(in.Files)+len(in.Links) > maxAttachments:
		return agent.Message{}, fail(ErrInput, "at most 20 attachments")
	}
	parts := make([]agent.Part, 0, len(in.Attachments))
	for _, a := range in.Attachments {
		mime := strings.ToLower(strings.TrimSpace(a.MIME))
		t := agent.PartImage
		switch {
		case mime == "application/pdf":
			t, a.MIME = agent.PartDocument, mime
		case strings.HasPrefix(mime, "video/"):
			t, a.MIME = agent.PartVideo, mime
		case strings.HasPrefix(mime, "audio/"):
			t, a.MIME = agent.PartAudio, agent.AudioMIME(mime) // audio/x-wav as a browser says it
		}
		part, err := sentPart(t, a)
		if err != nil {
			return agent.Message{}, err
		}
		parts = append(parts, part)
	}
	return agent.UserMessage(in.Input, parts...), nil
}

// sentPart is an attachment as the model gets it: an image as a model is
// shown one (picture.ForModel: a photo of 12 MB is seen, not refused,
// 21/12, Antonio: a creative suite), the file kept as it was sent
// (keptImages); a PDF or a video as it is.
// Only one whose type is a picture's and its bytes': any other is left
// as sent, for checkAttachments to refuse (audit 21/12: a page sent as
// an image was taken, and kept). An image whose bytes match its MIME but
// fails picture.ForModel (decompression bomb or damaged) is refused here,
// never passed through raw.
func sentPart(t agent.PartType, a attachmentIn) (agent.Part, error) {
	if t == agent.PartImage && imageExt[a.MIME] != "" && http.DetectContentType(a.Data) == a.MIME {
		data, mime, err := picture.ForModel(a.Data)
		if err != nil {
			if errors.HasCode(err, picture.ErrTooLarge) {
				return agent.Part{}, fail(ErrInput, "the image is too large to read (over 50 megapixels)")
			}
			return agent.Part{}, fail(ErrInput, "the image could not be read: it is damaged")
		}
		return agent.Part{Type: t, MIME: mime, Data: data}, nil
	}
	return agent.Part{Type: t, MIME: a.MIME, Data: a.Data}, nil
}

// upload takes one of the slots for a large body (a run with its
// attachments, a recording): MaxRuns at once, so that bodies read in
// parallel cost at most that many times their bound. false, w answered.
func (s *Server) upload(w http.ResponseWriter) (release func(), ok bool) {
	select {
	case s.uploads <- struct{}{}:
		return func() { <-s.uploads }, true
	default:
		w.Header().Set("Retry-After", "1")
		failure(w, http.StatusTooManyRequests, fail(ErrBusy, "too many uploads at once: try again"))
		return nil, false
	}
}

// uploadIf takes an upload slot when need says so.
func (s *Server) uploadIf(w http.ResponseWriter, need bool) (release func(), ok bool) {
	if !need {
		return func() {}, true
	}
	return s.upload(w)
}

func (s *Server) start(w http.ResponseWriter, r *http.Request) {
	held := r.ContentLength < 0 || r.ContentLength > maxBody
	release, ok := s.uploadIf(w, held) // attachments: a slot; a plain message needs none
	if !ok {
		return
	}
	defer release()
	var in startIn
	if !readJSONLimit(w, r, &in, maxRunBody) {
		return
	}
	again, ok := s.uploadIf(w, !held && len(in.Files) > 0) // their folders are walked: a slot too
	if !ok {
		return
	}
	defer again()
	msg, drop, err := s.runInput(r.Context(), in)
	if err != nil {
		failure(w, status(err), err)
		return
	}
	snap, err := s.StartFrom(Request{Profile: in.Profile, Conversation: in.Conversation, Project: in.Project, Mode: in.Mode, Model: in.Model, Thinking: in.Thinking, Media: in.Media, Memory: in.Memory, Work: in.Work, Open: in.Open, Input: msg,
		Compact: in.Compact})
	if err != nil {
		drop() // the images kept for a run that never started
		failure(w, status(err), err)
		return
	}
	w.Header().Set("Location", "/v1/runs/"+snap.ID)
	respond(w, http.StatusCreated, snap)
}

// runInput is what the run is sent: its input, or the conversation's last
// message when it asks for that again; drop removes what keeping the
// input wrote, for a run that does not start.
func (s *Server) runInput(ctx context.Context, in startIn) (msg agent.Message, drop func(), err error) {
	if in.Compact != nil {
		return compactInput(in)
	}
	if in.Again == nil {
		return s.input(ctx, in)
	}
	switch {
	case in.Input != "" || len(in.Attachments)+len(in.Files)+len(in.Links)+len(in.Mentions) > 0 || in.Work != "":
		return agent.Message{}, nil, fail(ErrInput, "again sends the last message as it was (what it asked to make too): no input with it")
	case *in.Again < 0:
		return agent.Message{}, nil, fail(ErrInput, "again is the index of the last message, from 0")
	}
	msg, err = s.LastInput(ctx, in.Conversation, *in.Again)
	return msg, func() {}, err
}

// compactInput is a compaction's stand-in for an input: it has none of
// its own, and a conversation to sum up.
func compactInput(in startIn) (agent.Message, func(), error) {
	switch {
	case in.Conversation == "":
		return agent.Message{}, nil, fail(ErrInput, "compact sums up a conversation: give one")
	case in.Input != "" || len(in.Attachments)+len(in.Files)+len(in.Links)+len(in.Mentions) > 0 || in.Work != "" || in.Again != nil:
		return agent.Message{}, nil, fail(ErrInput, "compact takes no input of its own")
	case len(*in.Compact) > maxCompactFocus:
		return agent.Message{}, nil, fail(ErrInput, "what compact keeps is at most 2000 bytes")
	}
	return agent.Message{}, func() {}, nil
}

// maxCompactFocus bounds what a compaction is asked to keep.
const maxCompactFocus = 2000

// input is a run's input as a user message: its text and attachments,
// then what was sent (files, folders, links).
func (s *Server) input(ctx context.Context, in startIn) (agent.Message, func(), error) {
	msg, err := in.message()
	if err == nil {
		err = checkAttachments(msg)
	}
	if err == nil {
		err = checkMentions(in.Input, in.Mentions)
	}
	if err != nil {
		return msg, nil, err
	}
	sent, err := s.sent(ctx, in.Files, in.Links)
	if err != nil {
		return msg, nil, err
	}
	kept, drop, err := s.keptImages(in.Attachments)
	msg.Parts = append(append(msg.Parts, kept...), sent...)
	return withMentions(msg, in.Mentions), drop, err
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	snap, err := s.Get(r.PathValue("id"))
	if err != nil {
		failure(w, status(err), err)
		return
	}
	respond(w, http.StatusOK, snap)
}

func (s *Server) cancel(w http.ResponseWriter, r *http.Request) {
	if err := s.Cancel(r.PathValue("id")); err != nil {
		failure(w, status(err), err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) stopTask(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("task"))
	if err != nil || n < 1 {
		failure(w, http.StatusBadRequest, fail(ErrInput, "a task is a number from 1"))
		return
	}
	if err := s.StopTask(r.PathValue("id"), n); err != nil {
		failure(w, status(err), err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) forget(w http.ResponseWriter, r *http.Request) {
	if err := s.Forget(r.PathValue("id")); err != nil {
		failure(w, status(err), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type decideIn struct {
	Allow *bool `json:"allow"`
	// Remember, with a yes: "session" (this conversation) or "always".
	Remember string `json:"remember"`
	// Message, with a no: what the agent should do instead.
	Message string `json:"message"`
}

var rememberScope = map[string]agent.Scope{"": agent.RememberNone, "session": agent.RememberSession, "always": agent.RememberProject}

func (s *Server) decide(w http.ResponseWriter, r *http.Request) {
	var in decideIn
	if !readJSON(w, r, &in) {
		return
	}
	if in.Allow == nil {
		failure(w, http.StatusBadRequest, fail(ErrInput, `"allow" is required`))
		return
	}
	scope, ok := rememberScope[in.Remember]
	if !ok {
		failure(w, http.StatusBadRequest, fail(ErrInput, `"remember" is "session" or "always"`))
		return
	}
	if err := s.Decide(r.PathValue("id"), r.PathValue("approval"), agent.Answer{Allow: *in.Allow, Remember: scope, Message: in.Message, Stop: !*in.Allow}); err != nil {
		failure(w, status(err), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// events streams a run's events until it ends and every event was sent,
// or the reader goes.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	j, err := s.job(r.PathValue("id"))
	if err != nil {
		failure(w, status(err), err)
		return
	}
	after, ok := resumeFrom(r)
	if !ok {
		failure(w, http.StatusBadRequest, fail(ErrInput, "bad Last-Event-ID or after"))
		return
	}
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	stream(r.Context(), w, rc, j, after)
}

func stream(ctx context.Context, w io.Writer, rc *http.ResponseController, j *job, after int) {
	tick := time.NewTicker(heartbeat)
	defer tick.Stop()
	for {
		entries, changed, missed, over := j.since(after)
		if !send(w, rc, entries, missed) || over {
			return
		}
		if len(entries) > 0 {
			after = entries[len(entries)-1].id
		}
		if !wait(ctx, w, rc, changed, tick.C) {
			return
		}
	}
}

// wait blocks until the log changes, sending a heartbeat meanwhile;
// false when the reader is gone.
func wait(ctx context.Context, w io.Writer, rc *http.ResponseController, changed <-chan struct{}, tick <-chan time.Time) bool {
	for {
		select {
		case <-changed:
			return true
		case <-ctx.Done():
			return false
		case <-tick:
			if !write(w, rc, []byte(": alive\n\n")) {
				return false
			}
		}
	}
}

// send writes entries as SSE; a gap is announced first.
func send(w io.Writer, rc *http.ResponseController, entries []entry, missed int) bool {
	var b bytes.Buffer
	if missed > 0 {
		b.WriteString("event: dropped\ndata: {\"missed\":")
		b.WriteString(strconv.Itoa(missed))
		b.WriteString("}\n\n")
	}
	for _, e := range entries {
		b.WriteString("id: ")
		b.WriteString(strconv.Itoa(e.id))
		b.WriteString("\ndata: ")
		b.Write(e.data) // one line: JSON without raw newlines
		b.WriteString("\n\n")
	}
	if b.Len() == 0 {
		return true
	}
	return write(w, rc, b.Bytes())
}

// write sends data within a deadline of its own: a reader that stopped
// reading is let go, an idle stream is not.
func write(w io.Writer, rc *http.ResponseController, data []byte) bool {
	_ = rc.SetWriteDeadline(time.Now().Add(writeTimeout))
	if _, err := w.Write(data); err != nil {
		return false
	}
	return rc.Flush() == nil
}

func resumeFrom(r *http.Request) (int, bool) {
	v := r.Header.Get("Last-Event-ID")
	if v == "" {
		v = r.URL.Query().Get("after")
	}
	if v == "" {
		return 0, true
	}
	n, err := strconv.Atoi(v)
	return n, err == nil && n >= 0
}

// readJSON decodes one JSON object of a known shape.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return readJSONLimit(w, r, v, maxBody)
}

// readJSONLimit is readJSON with a body of at most limit bytes.
func readJSONLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	if !jsonMediaType(w, r) {
		return false
	}
	data, ok := readUTF8Body(w, r, limit)
	if !ok {
		return false
	}
	return decodeObject(w, data, v)
}

// readOptionalJSON decodes an optional JSON object body: an empty body
// (including chunked with no bytes) leaves v untouched.
func readOptionalJSON(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	data, ok := readUTF8Body(w, r, limit)
	if !ok {
		return false
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return true
	}
	if !jsonMediaType(w, r) {
		return false
	}
	return decodeObject(w, data, v)
}

func jsonMediaType(w http.ResponseWriter, r *http.Request) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		failure(w, http.StatusUnsupportedMediaType, fail(ErrInput, "send application/json"))
		return false
	}
	return true
}

func readUTF8Body(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil || !utf8.Valid(data) {
		failure(w, http.StatusBadRequest, fail(ErrInput, "the body is too large or not UTF-8"))
		return nil, false
	}
	return data, true
}

func decodeObject(w http.ResponseWriter, data []byte, v any) bool {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil || dec.More() {
		failure(w, http.StatusBadRequest, fail(ErrInput, "the body is not one JSON object of the expected fields"))
		return false
	}
	return true
}

// respond encodes v first: a failure becomes a 500, not a 200 with
// nothing after it.
func respond(w http.ResponseWriter, code int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		code, data = http.StatusInternalServerError, []byte(`{"error":{"code":"SERVE_ENCODE","message":"the answer could not be encoded"}}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(append(data, '\n'))
}

// failure answers with the error's code and its message for the user.
func failure(w http.ResponseWriter, code int, err error) {
	respond(w, code, struct {
		Error *ErrorInfo `json:"error"`
	}{errorInfo(err)})
}

func status(err error) int {
	if code, ok := storeStatus(err); ok {
		return code
	}
	switch {
	case errors.HasCode(err, ErrNotFound):
		return http.StatusNotFound
	case errors.HasCode(err, ErrBusy):
		return http.StatusConflict
	case errors.HasCode(err, ErrClosed):
		return http.StatusServiceUnavailable
	case errors.HasCode(err, ErrInput), errors.HasCode(err, ErrUnreadable):
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

// Serve answers the API on l, which must listen on a loopback address,
// until ctx ends or Close; then it closes l.
func (s *Server) Serve(ctx context.Context, l net.Listener) error {
	addr, ok := l.Addr().(*net.TCPAddr)
	if !ok || (!addr.IP.IsLoopback() && !s.cfg.Container) {
		return fail(ErrConfig, "the API listens on a loopback address only (in a container, set Container)")
	}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second,
		IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10}
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	stopSrv := context.AfterFunc(s.ctx, func() { _ = srv.Close() })
	defer stopSrv()
	if err := srv.Serve(l); err != nil && !stderrors.Is(err, http.ErrServerClosed) {
		return errors.Wrap(err, ErrConfig, "the API stopped")
	}
	return nil
}
