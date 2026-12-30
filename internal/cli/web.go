package cli

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/BeMuCa/jaira/core/boardwatch"
	"github.com/BeMuCa/jaira/core/gitref"
	coreidentity "github.com/BeMuCa/jaira/core/identity"
	"github.com/BeMuCa/jaira/core/project"
	"github.com/BeMuCa/jaira/core/refsync"
	"github.com/BeMuCa/jaira/core/settings"
	"github.com/BeMuCa/jaira/core/ticket"
	"github.com/BeMuCa/jaira/core/web"
)

// webFetchEvery is how often 'jaira web' fetches. A minute rather than the
// CLI's ten: the page is open for as long as somebody is sorting, and a
// teammate's drop should show up while they still look at it.
const webFetchEvery = time.Minute

// webFetchArgs is the fetch 'jaira web' starts. It waits for its turn for as
// long as one interval: after that the next one would be due.
var webFetchArgs = []string{"fetch", "--background", "--wait", webFetchEvery.String()}

func newWebCmd() *cobra.Command {
	var port int
	var bind string
	var noOpen bool
	var allowHost string
	var lan bool
	cmd := &cobra.Command{
		Use:   "web",
		Short: "Open the review portal in the browser: every project's open tickets by lane, its epics with their progress, and a form for a new ticket",
		Long: `Starts a page on 127.0.0.1, or on the address --bind names, and opens it in
the browser. It shows every project
jaira knows, one at a time. The bar on the left has the project switcher, which
lists them, each with how many tickets wait there for you, or why it cannot be
opened, and below it the pages: Waiting, Messages, Overview and Board. On a phone the
switcher is at the top and the pages are at the bottom. The command starts
in any folder. In a board it opens that one and puts it on the list; anywhere
else it opens the project used last. A worktree counts as its main checkout. A
board opened meanwhile, by 'jaira init', 'jaira board' or 'jaira projects add',
appears within a minute, without a restart. The project stands in the address
as ?project=<key>, so a reload or a shared link opens the same one.

In a project with more than one board (see 'jaira boards') the page Board has a
choice beside the project: "All boards", or one of them by name, "default" for
today's. One board shows only its own tickets, in its own lanes and their order,
under Epics as well, and "New ticket" writes the ticket there. An epic belongs to
the project: every epic stays listed and its progress counts all its tickets.
The choice stands in the address as ?board=<name>; a board that is not there any
more shows all of them. A project with one board has no such choice. Waiting and
Overview always cover every board.

Board has three tabs on top. "All tickets" shows every open ticket of the project
once, in an epic or not, in a column per lane in the board's order; it only
reads. A lane with no open ticket is a narrow column, finished tickets are not
shown, and a ticket in a lane the board does not have stands in a column of its
own at the end, marked "?". With "All boards" the tickets of the other boards
are there too, each card naming its board. A ticket file that cannot be read is
named above the lanes. Click a card to read the ticket. On a phone one lane
fills the screen: swipe sideways for the next, or tap a lane in the row above,
which gives each lane that holds tickets with their number. "List" above the
lanes puts them all below each other instead: tap one to unfold it, again to
fold it; a filter unfolds every lane with a match. The browser keeps the choice
for every project and the open lanes for each; "Swipe" leads back. "Epics" is the view
described next, and what the address without a tab opens. "New ticket" writes
one. The tab stands in the address as #tickets, #epics or #new, so a link opens
the same one, and the filters stay when you change it.

On the right of "Epics" are the epics, each with its description and how many of its
tickets are done; on the left are the open tickets that belong to no epic. Drag
a ticket onto an epic to put it there, onto another epic to move it, or back to
the left to take it out — or press "Remove" on its card in the epic, which
takes it out with one tap, on a phone too, and a filed-away ticket as well, as
'jaira epic rm' does. "+ New epic" starts one, as 'jaira epic create' does, and
"Edit" on an epic rewrites its title, description and text, as 'jaira epic set'
does. Its text sits folded under the description; click "Text" to read it. A
ticket that counts only because it follows a member has no line of its own and
cannot be dragged or removed: its card says which member brings it in, and
taking that one out takes both. Click a ticket to read it: goal, context,
definition of done and every note, rendered as markdown, without leaving the
page. Its assignee can be changed there, as 'jaira set <id> assignee=<name>'
does, for a ticket that is only on its ref too; when somebody else changed it
since you opened the ticket, the page says so and writes nothing.

"New ticket" is a form: title, goal, context, definition of done, assignee and
tags. All but the tags are needed, and the page names what is missing. Assignees
are the people this board knows, tags the ones 'jaira tags' lists. The ticket is
the one 'jaira create' would write: it lands in the lane that takes new tickets
and is sent at once. When the remote refuses it, because you may only read the
repository, say, the page shows why; the ticket stays as a file on this computer
and goes out with the next change.

The bar below the tabs filters All tickets and Epics: a search over title, goal and id, a
lane, a tag, a person (who created it, is assigned it or changed it last), and
a date range on created, last changed or filed away. Lane, tag and person take
several values, any of which may match; click a value to turn it into 'not'
that value, so "not done" shows every lane but done. "Where", on Epics only,
adds the tickets in no epic that left the board — filed in the logbook or the
archive, or rejected — each saying where it lies; a filed ticket opens but
cannot be dragged. On a phone the filters are behind "Filter", which says how
many are set. The filters stay in the address, so a link shows
the same list.

Every lane has a colour of its own, the same on each ticket's badge and in
the lane filter: the lanes where agents work take theirs from their place in
the board's order, a lane a person moves on is amber, the terminal lane green
and the parking lane red.

There is no server: the page lives as long as this command runs, and it reads
and writes the same refs the CLI does. A drop writes the epic's ref and pushes
it at once; every minute the command fetches the project you look at, every ten
minutes the others. The page shows when it last synchronised. A push that fails
stays queued and goes out with the next change.

An open page shows a change within a second, whoever made it: an agent, the
terminal or a fetch. What you typed, what is open and where you scrolled stay.
On a file system that reports no changes (a Windows drive in WSL2) it takes up
to a minute. When this command stops, the page says "Offline", and connects again
by itself once the command runs on the same port. A tab in the background asks
for nothing until you look at it.

While no name is set on this computer the page asks what jaira should call you,
and it asks when a project's people list already has that name or knows you by
another one, as 'jaira board' does at a terminal.

On top of Overview, "Where you are" says for every project whether you are at
the computer, on the phone or away, and switches it there, one project or all, as
'jaira away' and 'jaira back' do. Through --allow-host it is shown and
switched only on a registered device that is unlocked.

"Waiting for me", under Waiting in the bar and at /waiting, is a page of its own made
for a phone: every ticket on any board of the project shown that is assigned to
you and sits in a lane a person moves on, the longest waiting first. Each shows
what the cockpit's Acceptance pane shows: the light with its first reason,
goal, what was done and why, the definition of done, the review's notes by
class, the recommendation of its explanation and the question it waits on.
"Waits" counts from the ticket's last change. It only reads, until a device
is registered (below).

Messages, at /messages, is what key i opens in 'jaira board', in two tabs. The
number beside it in the bar is how much is not read. "Notifications" lists the
same entries in the same order, and before them the questions the cockpit holds
open for you. Click one to open its ticket or its conversation, or to unfold it;
the check mark takes it off the list, as x does in 'jaira board'. A question of a
chat has "Close without an answer" instead, here and under Waiting: it settles
the question everywhere, also in 'jaira inbox' and the cockpit, and no session
gets an answer. "Close several questions..." ticks those older than a day and closes
nothing before you confirm. A question says when the session that asked has
ended, or that this is not known. "Chat" lists the people of the project with their unread
messages. What you write goes out as 'jaira msg' sends it, encrypted; when
somebody has no message key yet, the page says what they have to do. A text you
have not sent stays in the browser with the person it is for. @ and a ticket or a
milestone in a message is a link to it. Opening the page puts this computer's
message key on the people list, as opening the board does.
Messages and questions are for you alone: on this computer the page gives them to
your own user only (checked on Linux), and through --allow-host only to an
unlocked device (below); the number is all that others see there.

Every answer with an error, every failed fetch or push and every crash is
written with its time and cause to a log outside the repository; the command
prints its path when it starts.

By default the page listens only on loopback and answers only requests that
name a loopback host, so neither another machine nor another web site can
reach it. --bind <address> listens on that address instead, and 0.0.0.0 on
every interface. A listener on the network answers the address a client
reached it by, and the command prints the addresses this machine has on it:
another machine reads the board, and every change that comes from it is
refused.

  jaira web --no-open --bind 0.0.0.0

--allow-host <name> answers one more name, to read, so that a private proxy on
the same machine can pass the page on to a phone or another computer:

  jaira web --no-open --port 7420 --allow-host board.example.ts.net
  tailscale serve --bg 7420

Everybody who reaches the page that way can read the boards of every project in
the switcher; every change that comes from there is refused, unless a
registered device signed it over https: a decision, an answer, a new ticket, an
assignee, a message.

With --bind 0.0.0.0 --lan the network reads the Overview of the board as well
- what the cockpit says of each project, what ran here, which agents run here -
without a device and without https. Nothing is written: the messages, the
phone decisions, the whereabouts, the open questions of the chats and every
change stay refused.

A phone or a computer may decide there as well, once 'jaira web device add'
registered it, for every project in the switcher: ok, fix or ticket on each
note, a text, and Execute, as in the cockpit's Acceptance pane. The device
checks you (Face ID, Touch ID, Windows Hello, a security key's PIN) once and
stays open for 12 hours or until "Lock", in all projects; every Execute is
signed on the device, for that ticket of that project as it was shown and once
only. An open cockpit in that project checks the signature again, carries the
decision out and answers on the page; without one the decision waits. Known limit: a program running as your user can still call
'jaira move --force'; the signature protects the page, not the machine.

Once unlocked, the device also reads and writes Messages, writes a new ticket and
changes the assignee of an open one, as on this computer. The device signs the whole content,
'jaira web' checks that and writes it itself: no cockpit is needed. What you
typed into the form stays in the browser until the ticket is there.
docs/PHONE.md walks through it.

Stop it with Ctrl-C.`,
		Args: noArgs(),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Flags().Changed("allow-host") {
				name, err := web.ParseAllowHost(allowHost)
				if err != nil {
					return fail(ExitUsage, "usage", "--allow-host: %v", err)
				}
				allowHost = name
			}
			// The brackets an address may carry are not part of it.
			bind = strings.Trim(bind, "[]")
			if bind == "" {
				return fail(ExitUsage, "usage", "--bind: want an address, like 127.0.0.1 or 0.0.0.0")
			}
			if linkLocal(bind) {
				return fail(ExitUsage, "usage", "--bind %s is a link-local address: another machine has to name it with its zone, and the page cannot answer that, so give an address with a route", bind)
			}
			if !web.LoopbackHost(bind) && allowHost != "" {
				if web.LoopbackHost(allowHost) {
					return fail(ExitUsage, "usage", "--bind %s and --allow-host %s do not go together: the page listens on the network, and a loopback host is no address another machine can reach", bind, allowHost)
				}
				if ip := net.ParseIP(allowHost); ip != nil && ip.IsUnspecified() {
					return fail(ExitUsage, "usage", "--allow-host %s is no address a client types: name the one the network reaches", allowHost)
				}
			}
			start, stateDir, err := webStart(cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			l, err := web.Listen(bind, port)
			if err != nil {
				return fail(ExitError, "listen", "cannot listen on %s:%d: %v", bind, port, err)
			}
			// A log that cannot be opened costs the record, not the page: the
			// command warns and serves on, writing what it would have logged
			// to stderr as it did before there was a log.
			logPath := filepath.Join(stateDir, "web.log")
			logger := web.NewLogger(cmd.ErrOrStderr())
			if logFile, err := web.OpenLog(logPath); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "jaira web: cannot open the log %s (%v); running without one\n", logPath, err)
				logPath = ""
			} else {
				defer logFile.Close()
				logger = web.NewLogger(logFile)
			}
			hub := newWebHub(start, allowHost, lan, logger)
			defer hub.Close()
			// The address to open: the port the listener got, and an address a
			// browser here reaches this machine by.
			_, portOf, err := net.SplitHostPort(l.Addr().String())
			if err != nil {
				return fail(ExitError, "listen", "cannot read the address of the listener: %v", err)
			}
			url := "http://" + net.JoinHostPort(openHost(l), portOf) + "/"
			fmt.Fprintf(cmd.OutOrStdout(), "jaira web: %s  (Ctrl-C to stop)\n", url)
			for _, line := range webStartup(l, portOf, allowHost) {
				fmt.Fprintln(cmd.OutOrStdout(), line)
			}
			if lan && web.LoopbackHost(bind) {
				fmt.Fprintf(cmd.OutOrStdout(), "jaira web: --lan says the network is trusted, and nothing reaches the page while it listens on loopback alone; --bind 0.0.0.0 opens it\n")
			}
			if logPath != "" {
				fmt.Fprintf(cmd.OutOrStdout(), "jaira web: log %s\n", logPath)
			}
			logger.Printf("started on %s (pid %d, %s)", url, os.Getpid(), cmp.Or(start, "outside any board"))
			if !noOpen {
				if err := web.OpenBrowser(url); err != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "jaira web: could not open a browser (%v); open the address above\n", err)
				}
			}

			// Opens every project, and with that starts fetching it.
			go hub.Projects()
			hs := webServer(hub.Handler(), logger)
			served := make(chan error, 1)
			go func() { served <- hs.Serve(l) }()

			sig := make(chan os.Signal, 1)
			// A closed terminal (SIGHUP) or a kill (SIGTERM) ends the command as
			// Ctrl-C does, but through here, so the log says which of them it was.
			signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
			defer signal.Stop(sig)
			select {
			case got := <-sig:
				logger.Printf("stopped by signal %v", got)
			case err = <-served:
				logger.Printf("stopped: %v", err)
			}
			_ = hs.Close()
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				return err
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&port, "port", 0, "port to listen on (default: a free one)")
	cmd.Flags().StringVar(&bind, "bind", "127.0.0.1", "address to listen on (default: 127.0.0.1); 0.0.0.0 listens on every interface, where another machine reads the board and writes nothing")
	cmd.Flags().BoolVar(&lan, "lan", false, "let the network read the Overview of the board without a device: what ran here, which agents run here, what the cockpit says of each project. It needs --bind to reach the network at all. Nothing is written, and the messages, the phone decisions and the whereabouts stay closed")
	cmd.Flags().BoolVar(&noOpen, "no-open", false, "print the address but do not open a browser")
	cmd.Flags().StringVar(&allowHost, "allow-host", "", "one more host name to answer, for reading and for what a registered device signs: the name a private proxy on this machine passes on. A listener on the network answers its own addresses without it")
	cmd.AddCommand(newWebPhoneCmd(), newWebDecisionsCmd(), newWebAsksCmd())
	return cmd
}

// webServer is the server the page runs on. The timeouts are there because
// the page can be reached from the network: without them a client holds a
// connection, a goroutine and a file descriptor for as long as it likes.
func webServer(h http.Handler, logger *log.Logger) *http.Server {
	return &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          logger,
	}
}

// webStartup are the lines the command prints when it starts, beside the
// address of the page itself: where another machine reaches it, and what a
// proxy in front of it may do.
func webStartup(l net.Listener, portOf, allowHost string) []string {
	own := web.OwnAddresses(l)
	lines := make([]string, 0, len(own)+3)
	// One line each, so any of them is one to copy.
	for _, a := range own {
		lines = append(lines, fmt.Sprintf("jaira web: on another machine: http://%s/  (read only)", net.JoinHostPort(a, portOf)))
	}
	if len(own) == 0 && !web.LoopbackHost(l.Addr().String()) {
		lines = append(lines, "jaira web: this machine has no address on a network, so nothing reaches the page from another one")
	}
	if allowHost != "" {
		lines = append(lines, fmt.Sprintf("jaira web: also answers requests for %s, read only; what waits for you: /waiting", allowHost))
		// A proxy in front reaches the page on loopback, so a registered
		// device decides there only when the listener answers there.
		if web.LoopbackHost(openHost(l)) {
			lines = append(lines, "jaira web: a registered device decides and writes there too, when a proxy in front serves the page over https: jaira web device add")
		}
	}
	return lines
}

// linkLocal says whether the address is one only the link it belongs to
// reaches. The zone it needs goes with it, and the Host header cannot carry
// one, so the page would not answer it.
func linkLocal(bind string) bool {
	host := bind
	if i := strings.LastIndex(host, "%"); i >= 0 {
		host = host[:i]
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLinkLocalUnicast()
}

// openHost is the address to open the page at here: the one the listener is on,
// or loopback when it is on every interface, 0.0.0.0 being no address a browser
// types. The listener, not the address that was asked for: a name is opened at
// the address it resolved to, which is the one the page answers.
func openHost(l net.Listener) string {
	addr, _, err := net.SplitHostPort(l.Addr().String())
	if err != nil {
		return "127.0.0.1"
	}
	ip := net.ParseIP(addr)
	if ip == nil {
		return addr
	}
	if ip.IsUnspecified() {
		return "127.0.0.1"
	}
	return ip.String()
}

// webStart is the board 'jaira web' was started in, which goes on the project
// list with it, and where the log goes. Outside any board start is "": the page
// shows the projects jaira knows.
func webStart(warn io.Writer) (start, stateDir string, err error) {
	s, err := openStore()
	if errors.Is(err, ticket.ErrNoStore) {
		return "", filepath.Dir(settings.Path()), nil
	}
	if err != nil {
		return "", "", err
	}
	if _, err := project.Remember(s.Root); err != nil {
		fmt.Fprintf(warn, "jaira web: this board could not be put on the project list: %v\n", err)
	}
	return project.Board(s.Root), s.StateDir(), nil
}

// projectRoots are the boards jaira knows on this computer, and the one at start,
// which may be one the list leaves out; "" for none.
func projectRoots(start string) []string {
	var roots []string
	for _, p := range project.Load() {
		roots = append(roots, p.Root)
	}
	if start != "" && !slices.Contains(roots, start) {
		roots = append(roots, start)
	}
	return roots
}

// newWebHub serves the projects jaira knows and the one at start, which may be
// one the list leaves out: a board in the temporary directory.
func newWebHub(start, allowHost string, lan bool, logger *log.Logger) *web.Hub {
	if start != "" {
		start = project.Board(start) // as the list spells it, or the project is there twice
	}
	roots := func() []string { return projectRoots(start) }
	all := &overview{} // without a fetch: the hub fetches every project itself
	return &web.Hub{
		Roots: roots,
		Start: start,
		Open: func(root string) (*web.Handle, error) {
			h, err := openWebProject(root, allowHost, lan, logger)
			if err == nil {
				h.Server.Workers = func(ctx context.Context) web.Workers { return all.workers(ctx, roots()) }
				h.Server.Away = func() (web.AwayProjects, error) { return awayIn(roots()) }
				h.Server.SetAway = func(c web.AwayChange, isByPerson bool) error { return setAwayIn(roots(), c, isByPerson) }
			}
			return h, err
		},
		FetchEvery: webFetchEvery,
		AllowHost:  allowHost,
		LAN:        lan,
		Log:        logger,
	}
}

// openWebProject opens the board at root for the page. It reads and writes
// nothing the process keeps for its own command (g.dir, refs, peopleCache):
// several projects are served at once.
func openWebProject(root, allowHost string, lan bool, logger *log.Logger) (*web.Handle, error) {
	s, err := ticket.At(root)
	if err != nil {
		return nil, err
	}
	if err := boardReadable(s); err != nil {
		return nil, err
	}
	// What is read below once and changes under a page that runs for days: a
	// remote added or renamed, a board that got its repository.
	state := func() string {
		r := gitref.Repo{Dir: root, Remote: settings.Load().RemoteFor(root)}
		return fmt.Sprintf("%s %t", r.Remote, r.Usable() == nil)
	}
	opened := state()
	me := coreidentity.Aliases(root)
	s.Actor = me[0]
	src := newWebSource(s, newSyncer(s, me, nil))
	srv := &web.Server{Source: src, AllowHost: allowHost, LAN: lan, Phones: phonesOf(s)}
	srv.Watch = func(changed func()) (func(), error) {
		changes, stop, err := boardwatch.Watch(s)
		if err != nil {
			return nil, err
		}
		go func() {
			for range changes {
				changed()
			}
		}()
		return stop, nil
	}
	srv.Name = func() any { return openQuestion(root) }
	srv.AnswerName = func(a web.NameAnswer) error { return answerFromPage(root, a) }
	if logger != nil {
		srv.Log = log.New(logger.Writer(), filepath.Base(root)+": ", logger.Flags()|log.Lmsgprefix)
	}
	if src.refs.Usable() == nil {
		srv.Fetch = func() error {
			// The fetch below is told to start nothing in the background, so the
			// journal's merges and releases are asked for here.
			spawnJournalSync(src.refs.RepoState(), root, settings.Load().FetchInterval())
			return fetchInChild(root)
		}
		srv.Push = src.push
		srv.Refused = src.refused
	}
	return &web.Handle{Server: srv, Stale: func() bool { return state() != opened }, Waiting: func() (int, string, error) {
		if err := boardReadable(s); err != nil {
			return 0, "", err
		}
		w, found, err := src.waiting()
		return len(found), strings.Join(w.Problems, "\n"), err
	}}, nil
}

// boardReadable says why a store opened with ticket.At holds no board. Not
// ticket.Discover: it would go up and open a board above this one.
func boardReadable(s *ticket.Store) error {
	_, err := os.ReadDir(s.TicketsDir())
	if os.IsNotExist(err) && ticket.Shared(s.Root) {
		return nil // a clone of a shared board that holds no ticket yet
	}
	return err
}

// fetchInChild runs 'jaira fetch' as its own process, exactly as the
// background fetch after every command does. The child is what writes what a
// fetch brings and raises the notifications, so the page's fetch and a typed
// one cannot drift apart, and this long-running process holds no lock across
// the network round trip.
//
// While another worktree's fetch runs the child waits for that one, and then
// fetches itself, so what the page says about the last fetch is never about
// somebody else's. The child waits and not this process: the one that waits is
// the one that takes the lock, and nobody gets in between.
func fetchInChild(root string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	c := exec.Command(exe, append([]string{"-C", root}, webFetchArgs...)...)
	// The child would otherwise schedule a background fetch of its own.
	c.Env = append(os.Environ(), refsync.FetchDisableEnv+"=1")
	var stderr bytes.Buffer
	c.Stderr = &stderr
	if err := c.Run(); err != nil {
		return fmt.Errorf("jaira fetch: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}
