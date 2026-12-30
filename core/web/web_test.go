package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/BeMuCa/jaira/core/away"
	"github.com/BeMuCa/jaira/core/phone"
)

type fakeSource struct {
	epics      []Epic
	unassigned []Ticket
	assigned   []string
	open       OpenTickets
	err        error
	// all is what the last Unassigned call was asked for.
	all bool
}

func (f *fakeSource) Epics() ([]Epic, error) { return f.epics, f.err }
func (f *fakeSource) Unassigned(all bool) ([]Ticket, error) {
	f.all = all
	return f.unassigned, f.err
}
func (f *fakeSource) Assign(epic, from, id string, force bool) error {
	if f.err != nil {
		return f.err
	}
	if epic == "shut" && !force {
		return fmt.Errorf("epic %q is closed: %w", epic, ErrConflict)
	}
	if epic != "login" && epic != "shut" {
		return fmt.Errorf("epic %q: %w", epic, ErrNotFound)
	}
	f.assigned = append(f.assigned, from+">"+epic+"/"+id)
	return nil
}
func (f *fakeSource) SetClosed(epic string, closed, force bool) error {
	if epic == "busy" && closed && !force {
		return fmt.Errorf("epic %q has unfinished tickets: %w", epic, ErrConflict)
	}
	f.assigned = append(f.assigned, fmt.Sprintf("closed=%v,force=%v:%s", closed, force, epic))
	return nil
}
func (f *fakeSource) Unassign(epic, id string) error {
	if id == "F" {
		return fmt.Errorf("a follow-up: %w", ErrConflict)
	}
	f.assigned = append(f.assigned, "-"+epic+"/"+id)
	return nil
}
func (f *fakeSource) CreateEpic(name, title, description string) error {
	if name == "login" {
		return fmt.Errorf("epic login: %w", ErrExists)
	}
	f.assigned = append(f.assigned, "+"+name+"/"+title+"/"+description)
	return nil
}
func (f *fakeSource) SetEpic(name string, edit EpicEdit) error {
	if edit.Base != nil && edit.Base.Title != "Login" {
		return fmt.Errorf("epic %s: %w", name, ErrConflict)
	}
	f.assigned = append(f.assigned, "="+name+"/"+*edit.Title)
	return nil
}
func (f *fakeSource) Form(string) (Form, error) { return Form{}, f.err }
func (f *fakeSource) CreateTicket(n NewTicket) (Created, error) {
	f.assigned = append(f.assigned, fmt.Sprintf("ticket:%+v", n))
	return Created{ID: "N", Handle: "N", Sending: Sending{Local: true}}, f.err
}
func (f *fakeSource) SetAssignee(id, assignee, was string, isByPerson bool) (Sending, error) {
	if isByPerson {
		id += " signed"
	}
	f.assigned = append(f.assigned, was+">"+assignee+"@"+id)
	return Sending{Local: true}, f.err
}
func (f *fakeSource) Open() (OpenTickets, error) { return f.open, f.err }
func (f *fakeSource) Boards() ([]Board, error)   { return nil, f.err }
func (f *fakeSource) Waiting() (Waiting, error)  { return Waiting{Me: "ada"}, f.err }
func (f *fakeSource) Questions() ([]SummaryQuestion, error) {
	return []SummaryQuestion{{Question: "Which one?"}}, f.err
}
func (f *fakeSource) CloseQuestions(seen []SeenQuestion) ClosedQuestions {
	f.assigned = append(f.assigned, fmt.Sprintf("close:%v", seen))
	return ClosedQuestions{Closed: len(seen), Problems: []string{}}
}
func (f *fakeSource) Summary() (Summary, error) { return Summary{}, f.err }
func (f *fakeSource) Unread() (int, error)      { return 3, f.err }
func (f *fakeSource) Messages(with string) (Messages, error) {
	return Messages{Notices: []Notice{{Key: "k", Text: secretText}}, Talk: &Talk{With: with}}, f.err
}
func (f *fakeSource) SendMessage(o Outgoing) (SentMessage, error) {
	f.assigned = append(f.assigned, "message:"+o.To+":"+o.Text)
	return SentMessage{Sent: true}, f.err
}
func (f *fakeSource) MarkNotices(keys []string, done bool) error {
	f.assigned = append(f.assigned, fmt.Sprintf("done=%v:%v", done, keys))
	return f.err
}
func (f *fakeSource) Milestone(id string) (Milestone, error) { return Milestone{ID: id}, f.err }
func (f *fakeSource) Ticket(id string) (TicketDetail, error) {
	if id != "A" {
		return TicketDetail{}, fmt.Errorf("ticket %s: %w", id, ErrNotFound)
	}
	return TicketDetail{ID: "A", Title: "Login", Notes: []Note{{Author: "ada", Text: "<script>x</script>"}}}, nil
}

func do(t *testing.T, h http.Handler, method, target, body string, hdr ...string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Host = "127.0.0.1:7420"
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestEpicsAndUnassigned(t *testing.T) {
	src := &fakeSource{
		epics: []Epic{{Name: "login", Title: "Login", Description: "Sign in.", Done: 1, Total: 2,
			Tickets: []Ticket{{ID: "A", Handle: "AAAAAA", Done: true, Direct: true}}}},
		unassigned: []Ticket{{ID: "B", Handle: "BBBBBB", Title: "loose", Lane: "todo"}},
	}
	h := (&Server{Source: src}).Handler()

	w := do(t, h, "GET", "/api/epics", "")
	if w.Code != 200 {
		t.Fatalf("epics: %d %s", w.Code, w.Body)
	}
	var epics []Epic
	if err := json.Unmarshal(w.Body.Bytes(), &epics); err != nil {
		t.Fatal(err)
	}
	if len(epics) != 1 || epics[0].Done != 1 || epics[0].Total != 2 || epics[0].Description != "Sign in." {
		t.Fatalf("epics = %+v", epics)
	}

	w = do(t, h, "GET", "/api/unassigned", "")
	var loose []Ticket
	if err := json.Unmarshal(w.Body.Bytes(), &loose); err != nil {
		t.Fatal(err)
	}
	if len(loose) != 1 || loose[0].Handle != "BBBBBB" {
		t.Fatalf("unassigned = %+v", loose)
	}
}

// An empty board answers [] rather than null, so the page never has to tell
// "nothing" from "broken".
func TestEmptyListsAreArrays(t *testing.T) {
	h := (&Server{Source: &fakeSource{epics: []Epic{{Name: "x"}}}}).Handler()
	if got := strings.TrimSpace(do(t, h, "GET", "/api/unassigned", "").Body.String()); got != "[]" {
		t.Fatalf("unassigned = %s", got)
	}
	if got := strings.TrimSpace(do(t, h, "GET", "/api/boards", "").Body.String()); got != "[]" {
		t.Fatalf("lanes = %s", got)
	}
	if got := do(t, h, "GET", "/api/epics", "").Body.String(); !strings.Contains(got, `"tickets":[]`) {
		t.Fatalf("epics = %s", got)
	}
}

// The open tickets have a path of their own beside the single ticket's.
func TestOpenTickets(t *testing.T) {
	src := &fakeSource{open: OpenTickets{Tickets: []Ticket{{ID: "B", Handle: "BBBBBB", Title: "loose", Lane: "todo"}}, Problems: []string{"x.md: broken"}}}
	h := (&Server{Source: src}).Handler()
	var got OpenTickets
	w := do(t, h, "GET", "/api/tickets", "")
	if err := json.Unmarshal(w.Body.Bytes(), &got); w.Code != 200 || err != nil || len(got.Tickets) != 1 || got.Tickets[0].Lane != "todo" || len(got.Problems) != 1 {
		t.Fatalf("tickets: %d %s (%v)", w.Code, w.Body, err)
	}
	src.open = OpenTickets{}
	if got := strings.TrimSpace(do(t, h, "GET", "/api/tickets", "").Body.String()); got != `{"tickets":[],"problems":[]}` {
		t.Fatalf("no open ticket = %s, want empty lists", got)
	}
	src.err = errors.New("no board")
	if w := do(t, h, "GET", "/api/tickets", ""); w.Code != 500 || !strings.Contains(w.Body.String(), "no board") {
		t.Fatalf("a source that fails: %d %s", w.Code, w.Body)
	}
}

// all=1 asks the source for every ticket that ever was; anything else, for
// the open ones only.
func TestUnassignedAllReachesTheSource(t *testing.T) {
	src := &fakeSource{}
	h := (&Server{Source: src}).Handler()
	for target, want := range map[string]bool{"/api/unassigned?all=1": true, "/api/unassigned": false, "/api/unassigned?all=yes": false} {
		do(t, h, "GET", target, "")
		if src.all != want {
			t.Errorf("GET %s: all = %v, want %v", target, src.all, want)
		}
	}
}

func TestAssignWritesThenPushes(t *testing.T) {
	src := &fakeSource{}
	var order []string
	pushed := errors.New("remote down")
	s := &Server{Source: src, Push: func() error {
		order = append(order, fmt.Sprint(len(src.assigned)))
		return pushed
	}}
	h := s.Handler()

	w := do(t, h, "POST", "/api/epics/login/tickets", `{"id":"B"}`)
	if w.Code != 200 {
		t.Fatalf("assign: %d %s", w.Code, w.Body)
	}
	if len(src.assigned) != 1 || src.assigned[0] != ">login/B" {
		t.Fatalf("assigned = %v", src.assigned)
	}
	// The push ran after the write, and its failure is reported, not fatal.
	if len(order) != 1 || order[0] != "1" {
		t.Fatalf("push order = %v", order)
	}
	var st Sync
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.PushError != "remote down" || st.LastPush.IsZero() {
		t.Fatalf("sync = %+v", st)
	}
}

func TestAssignErrors(t *testing.T) {
	h := (&Server{Source: &fakeSource{}}).Handler()
	if w := do(t, h, "POST", "/api/epics/nope/tickets", `{"id":"B"}`); w.Code != 404 {
		t.Fatalf("unknown epic: %d", w.Code)
	}
	if w := do(t, h, "POST", "/api/epics/login/tickets", `{}`); w.Code != 400 {
		t.Fatalf("no id: %d", w.Code)
	}
}

// A move names the epic the ticket leaves; removing and creating each push,
// and what does not apply answers 409, not 500.
func TestMoveRemoveCreate(t *testing.T) {
	src := &fakeSource{}
	pushes := 0
	h := (&Server{Source: src, Push: func() error { pushes++; return nil }}).Handler()
	for _, c := range []struct {
		method, target, body string
		code                 int
	}{
		{"POST", "/api/epics/login/tickets", `{"id":"B","from":"old"}`, 200},
		{"DELETE", "/api/epics/login/tickets/B", "", 200},
		{"DELETE", "/api/epics/login/tickets/F", "", 409},
		{"POST", "/api/epics", `{"name":"pay","title":"Pay","description":"d"}`, 200},
		{"POST", "/api/epics", `{"name":"login"}`, 409},
		{"POST", "/api/epics", `{"title":"no name"}`, 400},
		{"PATCH", "/api/epics/login", `{"title":"Anmeldung","base":{"title":"Login"}}`, 200},
		{"PATCH", "/api/epics/login", `{"title":"Anmeldung","base":{"title":"Stale"}}`, 409},
		{"PATCH", "/api/epics/login", `{"base":{"title":"Login"}}`, 400},
	} {
		if w := do(t, h, c.method, c.target, c.body); w.Code != c.code {
			t.Errorf("%s %s %s: %d %s; want %d", c.method, c.target, c.body, w.Code, w.Body, c.code)
		}
	}
	want := []string{"old>login/B", "-login/B", "+pay/Pay/d", "=login/Anmeldung"}
	if fmt.Sprint(src.assigned) != fmt.Sprint(want) {
		t.Errorf("writes = %v; want %v", src.assigned, want)
	}
	if pushes != 7 {
		t.Errorf("pushes = %d; want one per write that reached the source", pushes)
	}
}

// An opened ticket answers with its notes as written; rendering them safely
// is the page's job, and the API must not alter the text.
func TestTicketDetail(t *testing.T) {
	h := (&Server{Source: &fakeSource{}}).Handler()
	w := do(t, h, "GET", "/api/tickets/A", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"dod":[]`) || !strings.Contains(w.Body.String(), `\u003cscript\u003ex`) {
		t.Fatalf("ticket: %d %s", w.Code, w.Body)
	}
	if w := do(t, h, "GET", "/api/tickets/Z", ""); w.Code != 404 {
		t.Fatalf("unknown ticket: %d", w.Code)
	}
}

// A foreign site can reach a loopback port by rebinding its own name to
// 127.0.0.1, or post a form to it; both carry a host that is not loopback.
func TestForeignHostAndOriginRefused(t *testing.T) {
	src := &fakeSource{}
	h := (&Server{Source: src}).Handler()

	r := httptest.NewRequest("GET", "/api/epics", nil)
	r.Host = "evil.example:7420"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("rebinding host: %d", w.Code)
	}

	w = do(t, h, "POST", "/api/epics/login/tickets", `{"id":"B"}`, "Origin", "https://evil.example")
	if w.Code != http.StatusForbidden || len(src.assigned) != 0 {
		t.Fatalf("cross-origin write: %d, assigned %v", w.Code, src.assigned)
	}
	w = do(t, h, "POST", "/api/epics/login/tickets", `{"id":"B"}`, "Origin", "http://127.0.0.1:7420")
	if w.Code != 200 {
		t.Fatalf("same-origin write: %d %s", w.Code, w.Body)
	}
}

func TestSyncRecordsFetch(t *testing.T) {
	calls := 0
	s := &Server{Source: &fakeSource{}, Fetch: func() error {
		calls++
		if calls == 2 {
			return errors.New("offline")
		}
		return nil
	}}
	h := s.Handler()
	s.FetchNow()
	if st := s.SyncState(); st.LastFetch.IsZero() || st.FetchError != "" {
		t.Fatalf("first fetch: %+v", st)
	}
	s.FetchNow()
	if st := s.SyncState(); st.FetchError != "offline" {
		t.Fatalf("second fetch: %+v", st)
	}
	if got := do(t, h, "GET", "/api/sync", "").Body.String(); !strings.Contains(got, "offline") {
		t.Fatalf("GET /api/sync = %s", got)
	}
}

func TestLoopFetchesAtOnceThenWhenDueAndStops(t *testing.T) {
	fetched := make(chan struct{}, 10)
	s := &Server{Source: &fakeSource{}, Fetch: func() error { fetched <- struct{}{}; return nil }}
	asked := make(chan time.Time, 1000)
	due := func(last time.Time) bool { asked <- last; return len(asked) > 3 }
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { s.Loop(time.Millisecond, due, stop); close(done) }()
	select {
	case <-fetched:
	case <-time.After(5 * time.Second):
		t.Fatal("no fetch at start")
	}
	select {
	case <-fetched:
	case <-time.After(5 * time.Second):
		t.Fatal("no fetch once one was due")
	}
	if n := len(asked); n < 4 {
		t.Errorf("fetched after %d ticks; not due before the fourth", n)
	}
	if (<-asked).IsZero() {
		t.Error("due was not told when the last fetch was")
	}
	close(stop)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("loop did not stop")
	}
}

// A page that listens on the network cannot be told by the host name that a
// request came from this machine: the client chooses the name, only the
// connection says where it came from. A client from the network that claims
// a loopback host is refused, and nothing from there writes.
func TestARequestFromTheNetworkIsNotThisMachine(t *testing.T) {
	const host = "192.168.0.196"
	cases := []struct {
		name, allow, method, target, named, peer, here string
		want                                           int
	}{
		{"read, the allowed host", host, "GET", "/api/waiting", host, "192.168.0.50:54321", host + ":7420", 200},
		{"read, claiming loopback", host, "GET", "/api/waiting", "127.0.0.1:7420", "192.168.0.50:54321", host + ":7420", 403},
		{"write, the allowed host", host, "POST", "/api/epics/login/tickets", host, "192.168.0.50:54321", host + ":7420", 403},
		{"write, claiming loopback", host, "POST", "/api/epics/login/tickets", "127.0.0.1:7420", "192.168.0.50:54321", host + ":7420", 403},
		{"read, claiming loopback, from this machine", host, "GET", "/api/waiting", "127.0.0.1:7420", "127.0.0.1:54321", "127.0.0.1:7420", 200},
		{"write, claiming loopback, from this machine", host, "POST", "/api/epics/login/tickets", "127.0.0.1:7420", "127.0.0.1:54321", "127.0.0.1:7420", 200},
		{"write, from this machine to its own address", host, "POST", "/api/epics/login/tickets", "127.0.0.1:7420", host + ":54321", host + ":7420", 200},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := &fakeSource{}
			r := httptest.NewRequest(c.method, c.target, strings.NewReader(`{"id":"B"}`))
			r.Host = c.named
			r.RemoteAddr = c.peer
			addr, port, err := net.SplitHostPort(c.here)
			if err != nil {
				t.Fatal(err)
			}
			number, err := strconv.Atoi(port)
			if err != nil {
				t.Fatal(err)
			}
			r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP(addr), Port: number}))
			w := httptest.NewRecorder()
			(&Server{Source: src, AllowHost: c.allow}).Handler().ServeHTTP(w, r)
			if w.Code != c.want {
				t.Fatalf("%d %s; want %d", w.Code, w.Body, c.want)
			}
			if c.want == 403 && len(src.assigned) != 0 {
				t.Fatalf("refused, yet written: %v", src.assigned)
			}
		})
	}
}

// The listener takes the address it is given: loopback by default, every
// interface when the command asks for that. A wildcard may come back as the
// other wildcard; both are every interface.
func TestListenTakesTheAddressItIsGiven(t *testing.T) {
	for _, c := range []struct{ host, want string }{
		{"127.0.0.1", "127.0.0.1"},
		{"0.0.0.0", ""},
		{"::", ""},
	} {
		l, err := Listen(c.host, 0)
		if err != nil {
			t.Fatalf("Listen(%q): %v", c.host, err)
		}
		got, _, err := net.SplitHostPort(l.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		if c.want == "" {
			if ip := net.ParseIP(got); ip == nil || !ip.IsUnspecified() {
				t.Errorf("Listen(%q) listens on %s; want every interface", c.host, got)
			}
			l.Close()
			continue
		}
		if got != c.want {
			t.Errorf("Listen(%q) listens on %s; want %s", c.host, got, c.want)
		}
		l.Close()
	}
}

// A listener on every interface takes a connection from the network, not only
// from this machine.
func TestAListenerOnEveryInterfaceAnswersFromTheNetwork(t *testing.T) {
	addr := aNetworkAddress(t)
	if addr == "" {
		t.Skip("this machine has no address on a network")
	}
	l, err := Listen("0.0.0.0", 0)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, port, err := net.SplitHostPort(l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	c, err := net.DialTimeout("tcp", net.JoinHostPort(addr, port), 5*time.Second)
	if err != nil {
		t.Fatalf("the listener on every interface did not answer %s: %v", addr, err)
	}
	c.Close()
}

// aNetworkAddress is an address of this machine on a network that has a
// carrier, "" when it has none.
func aNetworkAddress(t *testing.T) string {
	t.Helper()
	ifaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagRunning == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ip, _, err := net.ParseCIDR(a.String())
			if err != nil || ip.IsLoopback() || ip.To4() == nil {
				continue
			}
			return ip.String()
		}
	}
	return ""
}

// Closing, reopening and adding to a closed epic reach the source with the
// force the page sent; a refusal answers 409, which the page turns into a
// confirmation, and nothing is written for it.
func TestCloseReopenAndForce(t *testing.T) {
	src := &fakeSource{}
	h := (&Server{Source: src}).Handler()
	for _, c := range []struct {
		method, target, body string
		code                 int
	}{
		{"POST", "/api/epics/shut/tickets", `{"id":"B"}`, 409},
		{"POST", "/api/epics/shut/tickets", `{"id":"B","force":true}`, 200},
		{"POST", "/api/epics/busy/close", "", 409},
		{"POST", "/api/epics/busy/close", `{"force":true}`, 200},
		{"POST", "/api/epics/login/close", "", 200},
		{"POST", "/api/epics/login/reopen", "", 200},
		{"POST", "/api/epics/login/close", "not json", 400},
	} {
		if w := do(t, h, c.method, c.target, c.body); w.Code != c.code {
			t.Errorf("%s %s %s: %d %s; want %d", c.method, c.target, c.body, w.Code, w.Body, c.code)
		}
	}
	want := []string{">shut/B", "closed=true,force=true:busy", "closed=true,force=false:login", "closed=false,force=false:login"}
	if fmt.Sprint(src.assigned) != fmt.Sprint(want) {
		t.Errorf("writes = %v; want %v", src.assigned, want)
	}
}

// The page reads whether an epic is closed off the list it already loads.
func TestEpicsCarryClosed(t *testing.T) {
	h := (&Server{Source: &fakeSource{epics: []Epic{{Name: "x", Closed: true}}}}).Handler()
	w := do(t, h, "GET", "/api/epics", "")
	if !strings.Contains(w.Body.String(), `"closed":true`) {
		t.Errorf("epics = %s; want closed:true", w.Body)
	}
}

// --allow-host opens the page for one more name, to read. Everything that
// writes stays with the loopback host, however the request got here.
func TestAllowHostReadsAndNeverWrites(t *testing.T) {
	const phone = "board.example.ts.net"
	forwarded := []string{"X-Forwarded-For", "100.64.0.7"}
	cases := []struct {
		name, allow, method, target, host string
		hdr                               []string
		want                              int
	}{
		{"allowed, api", phone, "GET", "/api/waiting", phone, nil, 200},
		{"allowed, with a port, a dot and other case", phone, "GET", "/api/waiting", "Board.Example.ts.net.:443", nil, 200},
		{"allowed, HEAD", phone, "HEAD", "/api/waiting", phone, nil, 200},
		{"without the flag", "", "GET", "/api/waiting", phone, nil, 403},
		{"without the flag, no host", "", "GET", "/api/waiting", "", nil, 403},
		{"with the flag, no host", phone, "GET", "/api/waiting", "", nil, 403},
		{"another host", phone, "GET", "/api/waiting", "evil.example", nil, 403},
		{"a subdomain", phone, "GET", "/api/waiting", "x." + phone, nil, 403},
		{"a longer name", phone, "GET", "/api/waiting", phone + ".evil.example", nil, 403},
		{"write, own origin", phone, "POST", "/api/epics/login/tickets", phone, []string{"Origin", "https://" + phone}, 403},
		{"write, no origin", phone, "POST", "/api/epics/login/tickets", phone, nil, 403},
		{"write, loopback origin", phone, "POST", "/api/epics/login/tickets", phone, []string{"Origin", "http://127.0.0.1:7420"}, 403},
		{"delete", phone, "DELETE", "/api/epics/login/tickets/B", phone, nil, 403},
		{"patch", phone, "PATCH", "/api/epics/login", phone, nil, 403},
		{"a new ticket", phone, "POST", "/api/tickets", phone, []string{"Origin", "https://" + phone}, 403},
		{"an assignee", phone, "PATCH", "/api/tickets/A", phone, []string{"Origin", "https://" + phone}, 403},
		{"write through a proxy that rewrites Host", phone, "POST", "/api/epics/login/tickets", "127.0.0.1:7420", forwarded, 403},
		{"read through such a proxy", phone, "GET", "/api/waiting", "127.0.0.1:7420", forwarded, 200},
		{"local write stays, flag set", phone, "POST", "/api/epics/login/tickets", "127.0.0.1:7420", []string{"Origin", "http://127.0.0.1:7420"}, 200},
		{"without the flag a forwarded write is as before", "", "POST", "/api/epics/login/tickets", "127.0.0.1:7420", forwarded, 200},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := &fakeSource{}
			r := httptest.NewRequest(c.method, c.target, strings.NewReader(`{"id":"B"}`))
			r.Host = c.host
			for i := 0; i+1 < len(c.hdr); i += 2 {
				r.Header.Set(c.hdr[i], c.hdr[i+1])
			}
			// The connection a proxy on this machine makes: the peer is this
			// machine and the connection landed on loopback.
			r.RemoteAddr = "127.0.0.1:54321"
			r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey,
				&net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 7420}))
			w := httptest.NewRecorder()
			(&Server{Source: src, AllowHost: c.allow}).Handler().ServeHTTP(w, r)
			if w.Code != c.want {
				t.Fatalf("%d %s; want %d", w.Code, w.Body, c.want)
			}
			if c.want == 403 && len(src.assigned) != 0 {
				t.Fatalf("refused, yet written: %v", src.assigned)
			}
		})
	}
}

// A proxy in front on this machine passes a write on under the name it
// serves. That name is not an address of this machine, so the write is
// refused, whether or not the proxy says where the request came from.
func TestAWriteThroughAProxyOnThisMachineIsRefused(t *testing.T) {
	const proxy = "board.example.ts.net"
	for _, c := range []struct {
		name string
		hdr  []string
		want int
	}{
		{"a proxy that says nothing", nil, 403},
		{"a proxy that says where the request came from", []string{"X-Forwarded-For", "100.64.0.7"}, 403},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := &fakeSource{}
			r := httptest.NewRequest("POST", "/api/epics/login/tickets", strings.NewReader(`{"id":"B"}`))
			r.Host = proxy
			r.RemoteAddr = "127.0.0.1:54321"
			for i := 0; i+1 < len(c.hdr); i += 2 {
				r.Header.Set(c.hdr[i], c.hdr[i+1])
			}
			r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey,
				&net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 7420}))
			w := httptest.NewRecorder()
			(&Server{Source: src, AllowHost: proxy}).Handler().ServeHTTP(w, r)
			if w.Code != c.want {
				t.Fatalf("%d %s; want %d", w.Code, w.Body, c.want)
			}
			if len(src.assigned) != 0 {
				t.Fatalf("refused, yet written: %v", src.assigned)
			}
		})
	}
}

// What a listener is reached by from another machine: the wildcard is every
// address this machine has, a listener on one address is that address alone,
// and a loopback listener is nothing at all.
func TestOwnAddresses(t *testing.T) {
	loop, err := Listen("127.0.0.1", 0)
	if err != nil {
		t.Fatal(err)
	}
	defer loop.Close()
	if got := OwnAddresses(loop); got != nil {
		t.Errorf("OwnAddresses of a loopback listener = %v; want nothing, no other machine reaches it", got)
	}
	addr := aNetworkAddress(t)
	if addr == "" {
		t.Skip("this machine has no address on a network")
	}
	all, err := Listen("0.0.0.0", 0)
	if err != nil {
		t.Fatal(err)
	}
	defer all.Close()
	got := OwnAddresses(all)
	if !slices.Contains(got, addr) {
		t.Errorf("OwnAddresses of a wildcard listener = %v; want it to hold %s, an address of this machine", got, addr)
	}
	for _, a := range got {
		if LoopbackHost(a) || net.ParseIP(a).IsLinkLocalUnicast() {
			t.Errorf("OwnAddresses holds %s, which no browser on another machine types", a)
		}
	}
	// Every address is on an interface with a carrier: one without keeps its
	// address and reaches nothing.
	ifaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range ifaces {
		if i.Flags&net.FlagRunning != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if ip, _, err := net.ParseCIDR(a.String()); err == nil && slices.Contains(got, ip.String()) {
				t.Errorf("OwnAddresses holds %s, on %s, which has no carrier", ip, i.Name)
			}
		}
	}
	one, err := Listen(addr, 0)
	if err != nil {
		t.Skipf("cannot listen on %s: %v", addr, err)
	}
	defer one.Close()
	if got := OwnAddresses(one); len(got) != 1 || got[0] != addr {
		t.Errorf("OwnAddresses of a listener on %s = %v; want [%s]", addr, got, addr)
	}
}

// A client that reaches this machine by one of its addresses may name that
// one and no other: the connection says where it landed, and the client says
// what it wanted.
func TestAClientNamesTheAddressItReached(t *testing.T) {
	const own = "192.168.0.196"
	for _, c := range []struct {
		name, method, target, host string
		hdr                        []string
		want                       int
	}{
		{"the address it reached", "GET", "/api/waiting", own, nil, 200},
		{"with a port", "GET", "/api/waiting", own + ":41809", nil, 200},
		{"HEAD", "HEAD", "/api/waiting", own, nil, 200},
		{"another address of this machine", "GET", "/api/waiting", "172.17.0.1", nil, 403},
		{"an address this machine does not have", "GET", "/api/waiting", "192.168.0.58", nil, 403},
		{"a name it does not have", "GET", "/api/waiting", "evil.example", nil, 403},
		{"a write", "POST", "/api/tickets", own, nil, 403},
		{"a delete", "DELETE", "/api/epics/login/tickets/B", own, nil, 403},
		{"no phone writes under it: a phone signs for --allow-host alone", "POST", "/api/phone", own, []string{"Origin", "https://" + own}, 403},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := &fakeSource{}
			r := httptest.NewRequest(c.method, c.target, strings.NewReader(`{"id":"B"}`))
			r.Host = c.host
			for i := 0; i+1 < len(c.hdr); i += 2 {
				r.Header.Set(c.hdr[i], c.hdr[i+1])
			}
			// The connection was made to this machine's own address; the peer
			// is another machine.
			r.RemoteAddr = "192.168.0.5:54321"
			r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey,
				&net.TCPAddr{IP: net.ParseIP(own), Port: 7420}))
			w := httptest.NewRecorder()
			// A phone store, so that a refused signed write is the origin's
			// doing and not a missing store's.
			srv := &Server{Source: src,
				Phones: &phone.Store{Registry: &phone.Registry{Home: t.TempDir()}, Project: "p"}}
			srv.Handler().ServeHTTP(w, r)
			if w.Code != c.want {
				t.Fatalf("%d %s; want %d", w.Code, w.Body, c.want)
			}
			if c.want == 403 && len(src.assigned) != 0 {
				t.Fatalf("refused, yet written: %v", src.assigned)
			}
		})
	}
}

// A client from the network reads the board under the address it reached this
// machine by, and is refused when it claims a loopback host: the peer of the
// connection says which of the two it is, not the host it names.
func TestAClientFromTheNetworkReadsUnderTheAddressItReachedAndNotUnderALoopbackOne(t *testing.T) {
	const own = "192.168.0.196"
	for _, c := range []struct {
		name, method, target, host string
		want                       int
	}{
		{"read under the address it reached", "GET", "/api/waiting", own, 200},
		{"read claiming a loopback host", "GET", "/api/waiting", "127.0.0.1", 403},
		{"write under the address it reached", "POST", "/api/tickets", own, 403},
		{"write claiming a loopback host", "POST", "/api/tickets", "127.0.0.1", 403},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := &fakeSource{}
			r := httptest.NewRequest(c.method, c.target, strings.NewReader(`{"id":"B"}`))
			r.Host = c.host
			// The peer is another machine; the connection was made to this
			// machine's own address.
			r.RemoteAddr = "192.168.0.5:54321"
			r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey,
				&net.TCPAddr{IP: net.ParseIP(own), Port: 7420}))
			w := httptest.NewRecorder()
			(&Server{Source: src}).Handler().ServeHTTP(w, r)
			if w.Code != c.want {
				t.Fatalf("%d %s; want %d", w.Code, w.Body, c.want)
			}
			if c.want == 403 && len(src.assigned) != 0 {
				t.Fatalf("refused, yet written: %v", src.assigned)
			}
		})
	}
}

// A write from this machine through the page at an address of this machine
// carries the origin of the page, for a browser sends one on every post, and
// is allowed: the origin names the address the page is at.
func TestThePersonAtTheKeyboardWritesThroughThePageAtItsOwnAddress(t *testing.T) {
	const own = "192.168.0.196"
	for _, c := range []struct {
		name, origin string
		want         int
	}{
		{"the origin of the page", "http://" + own, 200},
		{"another origin", "http://evil.example", 403},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := &fakeSource{}
			r := httptest.NewRequest("POST", "/api/epics/login/tickets", strings.NewReader(`{"id":"B"}`))
			r.Host = own
			r.RemoteAddr = own + ":54321"
			r.Header.Set("Origin", c.origin)
			r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey,
				&net.TCPAddr{IP: net.ParseIP(own), Port: 7420}))
			w := httptest.NewRecorder()
			(&Server{Source: src}).Handler().ServeHTTP(w, r)
			if w.Code != c.want {
				t.Fatalf("%d %s; want %d", w.Code, w.Body, c.want)
			}
			if c.want == 403 && len(src.assigned) != 0 {
				t.Fatalf("refused, yet written: %v", src.assigned)
			}
		})
	}
}

// An IPv6 address is hex, and whoever types it may spell it in either case, in
// full, or in brackets with or without a port: the guard reads the same
// address every time.
func TestAnOwnAddressIsReadWhateverItsCase(t *testing.T) {
	const own = "fd7a:115c:a1e0::4c28:c86c"
	for _, host := range []string{
		own,
		strings.ToUpper(own),
		"[" + own + "]:7601",
		"[" + strings.ToUpper(own) + "]:7601",
		"[" + own + "]",
		"fd7a:115c:a1e0:0000:0000:0000:4c28:c86c",
	} {
		r := httptest.NewRequest("GET", "/api/waiting", nil)
		r.Host = host
		r.RemoteAddr = own + ":54321"
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey,
			&net.TCPAddr{IP: net.ParseIP(own), Port: 7601}))
		w := httptest.NewRecorder()
		(&Server{Source: &fakeSource{}}).Handler().ServeHTTP(w, r)
		if w.Code != 200 {
			t.Errorf("Host %q: %d %s; want 200", host, w.Code, w.Body)
		}
	}
}

// A client on the network reads the board and nothing else: the messages, the
// whereabouts, the name question and the phone state stay with this machine.
func TestAClientFromTheNetworkGetsNoPersonalState(t *testing.T) {
	const own = "192.168.0.196"
	srv := &Server{
		Source:    &fakeSource{},
		AllowHost: "board.example.ts.net",
		Name:      func() any { return "ask" },
		Phones:    &phone.Store{Registry: &phone.Registry{Home: t.TempDir()}, Project: "p"},
		Away: func() (AwayProjects, error) {
			return AwayProjects{Projects: []AwayProject{{Key: "p", Name: "p", Stand: away.Stand{State: away.Away}}}}, nil
		},
	}
	for _, c := range []struct {
		target string
		want   int
		body   string
	}{
		{"/api/messages", http.StatusForbidden, "messages are shown only on an unlocked device here"},
		{"/api/away", http.StatusOK, `"read_only":true`},
		{"/api/name", http.StatusOK, `"ask":""`},
		{"/api/phone", http.StatusOK, `"host":""`},
	} {
		t.Run(c.target, func(t *testing.T) {
			r := httptest.NewRequest("GET", c.target, nil)
			r.Host = own
			// The peer is another machine; the connection was made to this
			// machine's own address.
			r.RemoteAddr = "192.168.0.5:54321"
			r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey,
				&net.TCPAddr{IP: net.ParseIP(own), Port: 7420}))
			w := httptest.NewRecorder()
			srv.Handler().ServeHTTP(w, r)
			if w.Code != c.want {
				t.Fatalf("%d %s; want %d", w.Code, w.Body, c.want)
			}
			if !strings.Contains(w.Body.String(), c.body) {
				t.Errorf("%s: %s; want it to hold %s", c.target, w.Body, c.body)
			}
		})
	}
}

// With --lan the network reads the Overview of the board without a device:
// what the cockpit said of each project, what ran here and which agents run
// here, and the conversations. Nothing is written.
func TestALanReadsTheOverviewAndNothingElse(t *testing.T) {
	const own = "192.168.0.196"
	// The payload of a look, without a signature.
	payload := fmt.Sprintf(`{"ids":[],"last":[],"at":%d}`, time.Now().Unix())
	body := fmt.Sprintf(`{"payload":%q}`, payload)
	for _, c := range []struct {
		name, method, target string
		want                 int
	}{
		{"what the cockpit said", "POST", "/api/asks/answers", 200},
		{"what ran here", "POST", "/api/summary", 200},
		{"which agents run here", "POST", "/api/workers", 200},
		{"the conversations", "GET", "/api/messages", 200},
		{"a decision is a write", "POST", "/api/decisions", 403},
		{"an ask writes to the store", "POST", "/api/asks", 403},
		{"a reply acts as the person", "POST", "/api/messages/send", 403},
		{"a message is a write", "POST", "/api/messages", 403},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(c.method, c.target, strings.NewReader(body))
			r.Host = own
			// The peer is another machine; the connection was made to this
			// machine's own address.
			r.RemoteAddr = "192.168.0.5:54321"
			r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey,
				&net.TCPAddr{IP: net.ParseIP(own), Port: 7420}))
			w := httptest.NewRecorder()
			srv := &Server{
				Source:  &fakeSource{},
				LAN:     true,
				Phones:  &phone.Store{Registry: &phone.Registry{Home: t.TempDir()}, Project: "p"},
				Workers: func(context.Context) Workers { return Workers{} },
			}
			srv.Handler().ServeHTTP(w, r)
			if w.Code != c.want {
				t.Fatalf("%d %s; want %d", w.Code, w.Body, c.want)
			}
		})
	}
}

// Under --lan a request that carries a signature is checked as it always was:
// the trusted path is for a request that carries none. A page with a device
// keeps what it proves.
func TestALanChecksASignedRequestAsBefore(t *testing.T) {
	const own = "192.168.0.196"
	look := fmt.Sprintf(`{"ids":[],"last":[],"at":%d}`, time.Now().Unix())
	body := fmt.Sprintf(`{"payload":%q,"signature":"AAAA","session":{}}`, look)
	r := httptest.NewRequest("POST", "/api/summary", strings.NewReader(body))
	r.Host = own
	r.RemoteAddr = "192.168.0.5:54321"
	r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey,
		&net.TCPAddr{IP: net.ParseIP(own), Port: 7420}))
	w := httptest.NewRecorder()
	srv := &Server{
		Source: &fakeSource{},
		LAN:    true,
		Phones: &phone.Store{Registry: &phone.Registry{Home: t.TempDir()}, Project: "p"},
	}
	srv.Handler().ServeHTTP(w, r)
	// The phone answers a signature it cannot check with 409, not with the
	// 200 the trusted path would give.
	if w.Code != http.StatusConflict {
		t.Fatalf("%d %s; want 409, the signature is checked", w.Code, w.Body)
	}
}

func TestParseAllowHost(t *testing.T) {
	for raw, want := range map[string]string{
		"board.example.ts.net": "board.example.ts.net", "Board.": "Board", "server": "server", "100.64.0.7": "100.64.0.7",
		"": "", ".": "", "*": "", "*.ts.net": "", "https://a.b": "", "a.b:443": "", "a.b/x": "", "a b": "", "a,b": "", "a..b": "", "-a": "", "::1": "", "a\n": "",
	} {
		got, err := ParseAllowHost(raw)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("ParseAllowHost(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
}

// An empty answer is arrays, as everywhere.
func TestWaitingEmptyAnswer(t *testing.T) {
	h := (&Server{Source: &fakeSource{}}).Handler()
	want := `{"me":"ada","lanes":{},"tickets":[],"problems":[]}`
	if got := strings.TrimSpace(do(t, h, "GET", "/api/waiting", "").Body.String()); got != want {
		t.Fatalf("got %s; want %s", got, want)
	}
	for _, m := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		if w := do(t, h, m, "/api/waiting", "{}"); w.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s /api/waiting: %d; want 405, the page only reads", m, w.Code)
		}
	}
	if w := do(t, (&Server{Source: &fakeSource{err: errors.New("no board")}}).Handler(), "GET", "/api/waiting", ""); w.Code != 500 {
		t.Fatalf("broken board: %d", w.Code)
	}
}

// A phone's paths take a POST through the proxy, and nothing but them: only
// from a page of the allowed name over HTTPS, and only with a proof.
func TestThePhonesPathsAnswerToAProofOnly(t *testing.T) {
	const name = "board.example.ts.net"
	origin := []string{"Origin", "https://" + name}
	cases := []struct {
		name, allow, target, host string
		hdr                       []string
		want                      int
	}{
		{"no signature", name, "/api/decisions", name, origin, 409},
		{"an ask without signature", name, "/api/asks", name, origin, 409},
		{"a look without signature", name, "/api/asks/answers", name, origin, 409},
		{"a change without signature", name, "/api/changes", name, origin, 409},
		{"a change from another origin", name, "/api/changes", name, []string{"Origin", "https://evil.example"}, 403},
		{"a change from the page on loopback", name, "/api/changes", "127.0.0.1:7420", []string{"Origin", "http://127.0.0.1:7420"}, 403},
		{"the Summary without signature", name, "/api/summary", name, origin, 409},
		{"the Summary from the page on loopback", name, "/api/summary", "127.0.0.1:7420", []string{"Origin", "http://127.0.0.1:7420"}, 403},
		{"the workers without signature", name, "/api/workers", name, origin, 409},
		{"the workers from the page on loopback", name, "/api/workers", "127.0.0.1:7420", []string{"Origin", "http://127.0.0.1:7420"}, 403},
		{"the messages without signature", name, "/api/messages", name, origin, 409},
		{"a message past the signature", name, "/api/messages/send", name, origin, 403},
		{"an ask from another origin", name, "/api/asks", name, []string{"Origin", "https://evil.example"}, 403},
		{"a look from the page on loopback", name, "/api/asks/answers", "127.0.0.1:7420", []string{"Origin", "http://127.0.0.1:7420"}, 403},
		{"no code", name, "/api/phone/code", name, origin, 409},
		{"no code to register with", name, "/api/phone", name, origin, 409},
		{"a proxy that rewrites Host", name, "/api/decisions", "127.0.0.1:7420", append([]string{"X-Forwarded-For", "100.64.0.7"}, origin...), 409},
		{"on another port", name, "/api/decisions", name + ":8443", []string{"Origin", "https://" + name + ":8443"}, 409},
		{"without the flag", "", "/api/decisions", "127.0.0.1:7420", []string{"Origin", "http://127.0.0.1:7420"}, 403},
		{"from the page on loopback", name, "/api/decisions", "127.0.0.1:7420", []string{"Origin", "http://127.0.0.1:7420"}, 403},
		{"another host", name, "/api/decisions", "evil.example", origin, 403},
		{"another origin", name, "/api/decisions", name, []string{"Origin", "https://evil.example"}, 403},
		{"no origin", name, "/api/decisions", name, nil, 403},
		{"no https", name, "/api/decisions", name, []string{"Origin", "http://" + name}, 403},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", c.target, strings.NewReader(`{}`))
			r.Host = c.host
			for i := 0; i+1 < len(c.hdr); i += 2 {
				r.Header.Set(c.hdr[i], c.hdr[i+1])
			}
			w := httptest.NewRecorder()
			(&Server{Source: &fakeSource{}, AllowHost: c.allow, Phones: &phone.Store{Registry: &phone.Registry{Home: t.TempDir()}, Project: "p"}}).Handler().ServeHTTP(w, r)
			if w.Code != c.want {
				t.Fatalf("%d %s; want %d", w.Code, w.Body, c.want)
			}
		})
	}
}

// The devices registered under the host and the decisions they made are for
// this machine: a page that reached the server from the network gets nothing,
// as it does for the name and the messages.
func TestThePhoneStateGoesOnlyToThisMachine(t *testing.T) {
	st := &phone.Store{Registry: &phone.Registry{Home: t.TempDir()}, Project: "p"}
	if _, err := st.NewCode("iPhone"); err != nil {
		t.Fatal(err)
	}
	srv := &Server{Source: &fakeSource{}, AllowHost: "192.168.0.196", Phones: st}
	ask := func(peer, here string) Phone {
		t.Helper()
		r := httptest.NewRequest("GET", "/api/phone", nil)
		r.Host = "192.168.0.196:7420"
		r.RemoteAddr = peer
		address, port, err := net.SplitHostPort(here)
		if err != nil {
			t.Fatal(err)
		}
		number, err := strconv.Atoi(port)
		if err != nil {
			t.Fatal(err)
		}
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP(address), Port: number}))
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, r)
		var got Phone
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		return got
	}
	// Through a proxy on this machine, as a phone reaches it.
	if got := ask("127.0.0.1:54321", "127.0.0.1:7420"); got.Host == "" || !got.Enrolling {
		t.Errorf("a local page gets no phone state: %+v", got)
	}
	// From the network.
	if got := ask("192.168.0.50:54321", "192.168.0.196:7420"); got.Host != "" || got.Enrolling {
		t.Errorf("the network gets the phone state: %+v", got)
	}
}

// Without --allow-host nothing says a phone could decide, whatever is on file.
func TestWithoutAllowHostThereIsNoPhone(t *testing.T) {
	st := &phone.Store{Registry: &phone.Registry{Home: t.TempDir()}, Project: "p"}
	if _, err := st.NewCode("iPhone"); err != nil {
		t.Fatal(err)
	}
	for allow, want := range map[string]bool{"": false, "Board.Example.ts.net": true} {
		var got Phone
		w := do(t, (&Server{Source: &fakeSource{}, AllowHost: allow, Phones: st}).Handler(), "GET", "/api/phone", "")
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		if got.Host != strings.ToLower(allow) || got.Enrolling != want {
			t.Errorf("allow %q: %+v", allow, got)
		}
	}
}
