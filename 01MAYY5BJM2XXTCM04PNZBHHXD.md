---
id: 01MAYY5BJM2XXTCM04PNZBHHXD
title: "jaira web: bind the page to an address of its own, so the internal LAN can read the board"
status: testing
ready: true
creator: Dietmar Schinnerl
assignee: Dietmar Schinnerl
goal: "jaira web --bind <address> opens the page on that address. With --allow-host <name> it answers requests naming that name for reading only, so another machine on the internal LAN sees the board. The default stays 127.0.0.1."
context: |-
  `jaira web` listens on 127.0.0.1 only: `Listen` in core/web/web.go:780 hardcodes the address, and the guard in core/web/web.go:430 refuses every request that does not name a loopback host (403 "jaira web answers only on 127.0.0.1"). So the page cannot be reached from another machine at all.

  Wanted: the board readable from another machine on the internal LAN. Read only - nobody on the LAN may write. No tailscale, no proxy, no TLS: the LAN itself is the gate.

  What is already there: `--allow-host` (internal/cli/web.go:268) lets one more host name read, and `allowedHost` (core/web/web.go:523) compares it with the Host header. That path was built for a private proxy on this machine (`tailscale serve`), where the page stays on 127.0.0.1 and the proxy forwards.

  What the bind adds on top of that is reachability, and with it one hole to close. A host name is the client to choose, so with the page on the network a client can send "Host: 127.0.0.1:7420" and be taken for a request from this machine - the guard answers a loopback host, and a write from there was not refused. The guard has to ask the peer of the connection instead (local() in core/web/web.go:485): a request that names a loopback host must come from a local peer, and a write must come from a local peer. A server that listens on loopback is reached from this machine only, so nothing changes for it.

  Known limits that stay as they are:
  - `readOnly` (core/web/web.go:510) is true for any host that is not loopback, so the form is read-only for a client on the LAN (core/web/write.go:94).
  - a write from such a client is refused (errReadOnlyHost) unless the path is in `signedPaths` (core/web/phone.go:16) and a registered device signed it over https (core/phone/verify.go:310) - over plain http that path is closed anyway.
  - `handleName` (core/web/web.go:744) and the messages API (core/web/messages.go:145) answer a loopback client only, so a LAN viewer is asked no name and sees no messages.
  - `samePerson` (core/web/peer.go:20) reads the uid holding the socket out of /proc/net/tcp on Linux.

  Out of scope: writing from the LAN, TLS on the jaira side, an authentication of a LAN client.

  Decided on 2026-12-28: read-only LAN viewing; tailscale is for the outside, not for a LAN.
definition-of-done: "jaira web --bind <address> listens on that address; the default stays 127.0.0.1, and the address printed is one a browser can open (not 0.0.0.0)."
tags:
  - web
  - cli
blocked-by: []
related: []
commits:
  - 7bf5b46b8
  - 4a15ff09c
  - fb2611c34
created-at: 2026-12-28T18:21:19Z
updated-at: 2026-12-29T08:19:20Z
claimed-by: CPSEGJ-1809251
claimed-at: 2026-12-28T18:21:28Z
updated-by: Dietmar Schinnerl
outcome-what: "the page listens on an address of its own, and says what another machine may type"
outcome-why: the board could not be reached from another machine at all
outcome-resolves: "a client on the internal LAN can read the board, read only"
executed-by: minimax-m3 high
review-summary: |-
  .jaira/tickets/01MAYY5BJM2XXTCM04PNZBHHXD-jaira-web-bind-the-page-to-an-address-of-its-own.md definition of done item 1 is ticked but no longer true: it says "jaira web --bind <address> listens on that address", and the refusal in internal/cli/web.go answers a bare --bind with a usage error - reword it to "jaira web --bind <address> --allow-host <name> listens on that address and answers that name; the default stays 127.0.0.1, and the address printed is one a browser can open (not 0.0.0.0)"
  .jaira/tickets/01MAYY5BJM2XXTCM04PNZBHHXD-jaira-web-bind-the-page-to-an-address-of-its-own.md definition of done item 3 is ticked but no longer true: it says "--bind 0.0.0.0 without --allow-host says at startup that it answers only requests naming a loopback host", and that startup line is gone with the refusal - reword it to "jaira web --bind 0.0.0.0 without --allow-host is refused with a usage error; with it, it says what to type on the other machine"
round: 2
back-from: critique
back-by: lane
back-count: 1
review-gaps: "folded the address splitting into one helper: hostOf in core/web/web.go now serves allowedHost and LoopbackHost, which each had their own copy; nothing else in the diff carried its weight in nothing"
test-verdict: "gates: go build ./... and go vet ./... clean; go test ./core/web ./internal/cli green; go test ./internal/wintrap and go test ./core/role -run TestEveryInstalledFileIsAShippedVersion green. demand: item 1 - core/web/web.go Listen takes the address, internal/cli/web.go --bind defaults to 127.0.0.1 and openHost prints an address a browser can open; TestListenTakesTheAddressItIsGiven and TestOpenHostTurnsAnUnspecifiedAddressIntoLoopback. item 2 - TestAllowHostReadsAndNeverWrites; from a container on the docker bridge a read naming the allowed host answers 200 and a write answers 403. item 3 - 'jaira web --bind 0.0.0.0 --no-open' exits 2 with '--bind 0.0.0.0 needs --allow-host'; with --allow-host it prints 'on another machine: http://192.168.0.196:7440'. item 4 - the three tests in core/web/web_test.go. item 5 - the runs above and core/release/notes/ZBHHXD.md. item 7 - TestARequestFromTheNetworkIsNotThisMachine; from the container a request claiming Host: 127.0.0.1 answers 403, a read and a write alike. item 6 is left for the person: it wants the board opened from another machine on the LAN. function: the normal case - the binary bound to 0.0.0.0 answers a read from another machine with 200. failure paths - a write from there answers 403, a request claiming a loopback host answers 403, and the command refuses '--bind 0.0.0.0' without '--allow-host' with exit 2. The change writes nothing of its own, so two writers at once have nothing to collide over. The whole suite over the branch runs once before a person accepts, not here."
---

# jaira web: bind the page to an address of its own, so the internal LAN can read the board

## Definition of Done

- [x] jaira web --bind <address> --allow-host <name> listens on that address and answers that name; the default stays 127.0.0.1, and the address printed is one a browser can open (not 0.0.0.0).
  proof: core/web/web.go Listen; internal/cli/web.go --bind, openHost; core/web/web_test.go TestListenTakesTheAddressItIsGiven; internal/cli/web_test.go TestOpenHostTurnsAnUnspecifiedAddressIntoLoopback
- [x] A client naming a host that is not loopback is answered for reading when --allow-host names it, and refused otherwise; a write from such a client stays refused.
  proof: core/web/web_test.go TestAllowHostReadsAndNeverWrites (unchanged, still green); over the network: GET /p/<key>/api/tickets 200, POST /p/<key>/api/tickets 403 'this address only reads'; over loopback the same POST reaches the handler (400, body missing fields)
- [x] jaira web --bind 0.0.0.0 without --allow-host is refused with a usage error; with it, it says what to type on the other machine.
  proof: internal/cli/web.go: the refusal at the flag checks, and the startup line; ./jaira web --bind 0.0.0.0 --no-open -> 'jaira web: --bind 0.0.0.0 needs --allow-host <name>' exit 2; with --allow-host 192.168.0.196 it prints 'on another machine: http://192.168.0.196:7421'
- [x] A test shows the listener takes the address it is given, and that the allow-host path still reads and refuses the write.
  proof: core/web/web_test.go TestListenTakesTheAddressItIsGiven, TestAListenerOnEveryInterfaceAnswersFromTheNetwork, TestAllowHostReadsAndNeverWrites, TestARequestFromTheNetworkIsNotThisMachine
- [x] the tests that cover the change are green; a release note under core/release/notes/
  proof: go test ./core/web ./internal/cli green (core/web 0.46s, internal/cli 260s); go test ./internal/wintrap and ./core/role -run TestEveryInstalledFileIsAShippedVersion green; core/release/notes/ZBHHXD.md
- [ ] seen by a person: the board opened from another machine on the LAN reads the tickets and epics, and its new-ticket form writes nothing
- [x] a client from the network that claims a loopback host is refused, and a write from the network is refused whatever it claims
  proof: core/web/web.go local() and the guard (core/web/web.go:430); core/web/web_test.go TestARequestFromTheNetworkIsNotThisMachine; from a container on the docker bridge: Host: 127.0.0.1 -> 403, Host: <allowed> -> 200 read and 403 write

## Options

- [ ] brainstorm
- [ ] planning

## Plan

<Steps, in order — filled in by the pre-process step, or by you.>

- [x] change Listen in core/web/web.go to take the address it listens on, and its three call sites
- [x] add the --bind flag to jaira web, and print an address a browser can open
- [x] say at startup what another machine may type, and warn when --allow-host is missing
- [x] a test for the listener and for the allow-host path
- [x] the release note and the docs
- [x] close the hole the bind opens: the peer of the connection decides whether the request came from this machine, not the host name

## Progress
- **2026-12-28 18:22 · Dietmar Schinnerl** — The guard in core/web/web.go:424 needs no change for this: a client that comes straight from the network is refused on write exactly as one that comes through the proxy is, because readOnly (core/web/web.go:462) is true for every host that is not loopback. What the bind adds is only reachability.

The risk that comes with it, stated once so that it is not lost: the loopback bind was the authentication. There is no login in the web front. allowedHost (core/web/web.go:475) compares the Host header, which the client chooses, so whoever reaches the address can read every ticket of every project jaira knows - goals, contexts, definitions of done, notes. On a private network that is the gate; it is not a security control. Writes stay closed, and that is the part that holds.

Also: 0.0.0.0 is every interface, not a specific address. Binding a specific address (the one of this machine on that network) is the narrower thing and is what --bind is for.
- **2026-12-28 18:39 · Dietmar Schinnerl** — The guard DOES need a change, and the earlier note here was wrong about that. A host name is the client's to choose: with the page bound to 127.0.0.1 the bind itself kept the promise that a request naming a loopback host came from this machine, but a listener on the network has no such promise. A client on the LAN that sends "Host: 127.0.0.1:7420" would have reached the write handler - the guard answers a loopback host, and a write from there is not refused.

What replaced it: the peer of the connection decides, not the host name (local() in core/web/web.go). A request that names a loopback host must come from a local peer, and a write must come from a local peer. A server that listens on loopback is reached from this machine only, so nothing changes for it; a server that listens on the network is reached from here by a peer on this machine, which is the one that connected to its own address there.

Proved from a container on the docker bridge, a peer that is another machine: a read naming the allowed host answers 200, a write answers 403, and a request claiming "Host: 127.0.0.1" answers 403 as well.
- **2026-12-28 18:46 · Dietmar Schinnerl** — worked: in-progress on minimax-m3 high (by jaira move)
- **2026-12-28 18:48 · Dietmar Schinnerl** — An empty --bind is a plausible typo (--bind=), and today it would listen on every interface while printing an address no browser can open ("http://:7420/"). An empty bind should mean the default, 127.0.0.1. Small, but it belongs with the flag reading.
- **2026-12-28 18:53 · Dietmar Schinnerl** — critique: (1) core/web/web.go:457 - the new `if !local(r)` write check is unreachable; the check at :436 already refuses every request naming a loopback host whose peer is not local, and a write naming a non-loopback host returns at :446, so at :457 the host always names loopback and the peer is always local. Delete the branch; :436 stays the one peer rule. (2) internal/cli/web.go:242 - `--bind <a specific address>` without `--allow-host` prints and opens http://<address>:<port>/, but the page answers only the host --allow-host names (core/web/web.go:441): measured, the printed URL answers 403 jaira web answers only on 127.0.0.1 and 127.0.0.1 is not bound any more, so no page is reachable. Either let the bound address be the answered host, or refuse the combination where the flags are checked at :207 - which of the two changes who may read the board is the user to weigh. (3) internal/cli/web.go:218 - an empty `--bind` is not refused: net.Listen on an empty host listens on every interface (measured: the LAN address answered 403) and the printed address http://:port/ cannot be opened. Check the flag where --allow-host is checked at :207 and fail with a usage error.
- **2026-12-29 07:27 · Dietmar Schinnerl** — critique: three findings, recorded in review-summary.
- core/web/web.go:457 the second local(r) check in the write branch can never fire - the check at :436 already refuses every request naming a loopback host whose peer is not local, and a write naming a non-loopback host returns at :446. Deleted the branch; :436 stays the one peer rule.
- internal/cli/web.go an empty --bind listened on every interface and printed an address no browser can open. Now a usage error, beside the --allow-host check.
- internal/cli/web.go --bind <a specific address> without --allow-host prints and opens a page the guard refuses: the page answers only the host --allow-host names, and the loopback address is not bound any more. Two ways out, and the choice is the user's: let the bound address be the answered host, or refuse the combination and keep the board private until a host is named.
Also fixed in docs/COMMANDS.md: the new sentence used a hyphen where the row uses an em dash.
- **2026-12-29 07:31 · Dietmar Schinnerl** — critique round 2: the code has nothing left to say - the dead peer check is gone (core/web/web.go:436 is the one rule), the two usage errors sit beside the flag reading in internal/cli/web.go where --allow-host is checked, and the em dash is fixed. What the repair left behind is on the ticket itself: definition of done items 1 and 3 still promise the behaviour before the decision - "--bind <address> listens on that address" and "--bind 0.0.0.0 without --allow-host says at startup that it answers only requests naming a loopback host" - and both are ticked while the refusal in internal/cli/web.go answers them with a usage error. Reword the two items to the behaviour that was decided; the code stays as it is.
- **2026-12-29 07:53 · Dietmar Schinnerl** — bughunt: change: internal/cli/web.go:218 - class: a flag combination the command accepts although its two values contradict each other: a bind on the network together with an --allow-host that names a loopback address, so the page listens on every interface, answers no request that comes from the network, and prints an address no other machine can open; example: jaira web --bind 0.0.0.0 --allow-host 127.0.0.1 prints on another machine: http://127.0.0.1:7422, and from a container on the docker bridge both Host: 127.0.0.1 and Host: 192.168.0.196 answer 403; the same with --bind 192.168.0.196; ran: the binary built from HEAD, probed from a container on the docker bridge
- **2026-12-29 07:53 · Dietmar Schinnerl** — bughunt: change: internal/cli/web.go:252 - class: a startup line that promises what the configuration cannot deliver: the sentence to decide and write tickets there too: jaira web device add is printed for a bind on the network too, where the address is plain http and nothing there can be signed; example: jaira web --bind 0.0.0.0 --allow-host 192.168.0.196 prints it, but phone.OriginOf (core/phone/verify.go:310) wants scheme https and the browser has no navigator.credentials outside a secure context, so POST /p/<project key>/api/changes from another machine answers 409, the signature refused, and no device can produce one; ran: POST /p/board-0e6390/api/changes from a container with Origin: https://192.168.0.196 answered 409
- **2026-12-29 07:53 · Dietmar Schinnerl** — bughunt: change: internal/cli/web.go:269 - class: a server that the bind puts on the network without an idle timeout: the http.Server has no IdleTimeout and no ReadTimeout, and Go then uses no timeout at all, so a client that sends one request and keeps the connection holds a goroutine and a file descriptor for as long as it likes; before the change only a process on this machine could do that; example: one GET from a container on the docker bridge, the connection left open, was still ESTABLISHED 34 seconds later; ran: ss -tn state established ( sport = :7421 )
- **2026-12-29 07:53 · Dietmar Schinnerl** — bughunt: change: core/web/phone.go:53 - class: a personal read left open on the bind, where the other personal reads are closed: the summary (core/web/summary.go:66) and the workers (core/web/workers.go:63) want a signed look, the messages (core/web/messages.go:144) are refused to a host that is not loopback, and the name (core/web/web.go:734) is not asked - but GET /api/phone is a plain read and answers a client on the network with the credential ids of the registered devices and the decisions the person made (ticket, state, the text, the outcome); example: GET /p/<project key>/api/phone from a container on the docker bridge answered 200; ran: the binary built from HEAD, probed from a container
- **2026-12-29 07:54 · Dietmar Schinnerl** — hunt report: 4 findings, all 4 change, all as notes on ZBHHXD; none is a blocker, so none starts a round by itself; the guard itself holds - from a container on the docker bridge a remote peer reads the board, is refused every write (403, or 409 where a signed path is tried, nothing written) and is refused when it claims a loopback host (403) | read whole: the core/web package (web.go, phone.go, peer.go, write.go, messages.go, summary.go, workers.go, questions.go, waiting.go, hub.go, key.go, log.go, browser.go) and the internal/cli web command (web.go, web_source.go, web_phone.go, web_write.go, web_messages.go, web_waiting.go, web_questions.go, web_summary.go), plus the change files themselves; nothing read as a diff, first hunt | could not check: a rogue device registration - the registry wants a one-time code with five tries and a passkey, so it could not be tried; and the lane files the regeneration commit carried name jaira hunt, which the released 0.8.7 has and this branch source does not - version skew, not this ticket
- **2026-12-29 07:55 · Dietmar Schinnerl** — bughunt: done at fb2611c34 - 4 findings (4 change, 0 pre-existing) in 2 modules, first hunt; concurrency, error paths, input, permissions checked; files: AGENTS.md CLAUDE.md core/release/notes/ZBHHXD.md core/web/messages.go core/web/messages_test.go core/web/web.go core/web/web_test.go docs/COMMANDS.md internal/cli/web.go internal/cli/web_test.go .jaira/lanes/brainstorm.md .jaira/lanes/critique.md .jaira/lanes/in-progress.md .jaira/lanes/optimize.md .jaira/lanes/pre-process.md .jaira/lanes/review.md .jaira/lanes/testing.md
- **2026-12-29 07:56 · Dietmar Schinnerl** — hunt correction: the three internal/cli/web.go line numbers in the notes above are one line low - another session edited that file while the hunt ran, and it may move again; the anchors are stable: the check that --bind on the network needs --allow-host, the startup line that ends with jaira web device add, and the line that builds the http.Server; core/web/phone.go:53 is unchanged
- **2026-12-29 08:06 · Dietmar Schinnerl** — bughunt round 1 found four, all fixed in aa70b1007 and verified by hand:
- a bind on the network with a loopback --allow-host was accepted, and the page then answered nothing from the network while printing an address nobody could reach. Now refused: the two must not be a loopback name and a network bind at once.
- the startup line promised that a registered device can decide there. Over plain http it cannot - phone.OriginOf (core/phone/verify.go:310) wants an https origin, and a page off localhost has no secure context. The line says over https now.
- the server had no idle and no read timeout, so a client from the network held a connection, a goroutine and a file descriptor for as long as it liked (the hunt saw one still ESTABLISHED after 34 s). Both are set now, in webServer() in internal/cli/web.go.
- GET /api/phone answered the network with the registered devices and the decisions they made, where the name, the messages, the summary and the workers are closed to it. It now answers a local connection only - the proxy that passes the page on runs on this machine, so the phone keeps its devices, and a client on the network gets the empty answer. Measured from a container on the docker bridge: the local read answers {"host":"192.168.0.196"}, the one from the network {"host":""}.
- **2026-12-29 08:19 · Dietmar Schinnerl** — bughunt: change: blocker: internal/cli/web.go:219 - class: a bind on the network and an --allow-host whose two values contradict each other, which the new check catches only for a loopback --allow-host, so the command prints and opens an address its own guard refuses; example: jaira web --bind 192.168.0.196 --allow-host board.example.ts.net prints 'jaira web: http://192.168.0.196:17421/' and opens it, and a GET naming that host answers 403 'jaira web answers only on 127.0.0.1' while the same GET naming board.example.ts.net answers 200; and jaira web --bind 0.0.0.0 --allow-host 0.0.0.0 is accepted (the server starts) and prints 'on another machine: http://0.0.0.0:17422', which no other machine can open, while a client that reaches 192.168.0.196 naming it answers 403; the definition of done item 1 (the address printed is one a browser can open) and item 3 (it says what to type on the other machine) are not true for these pairs; ran: the binary built from HEAD (aa70b1007) on this machine and from a container on the docker bridge, exit codes checked
- **2026-12-29 08:19 · Dietmar Schinnerl** — bughunt: change: internal/cli/web.go:308 - class: a server on the network without a write timeout: a client that sends one request and does not read the answer holds a connection, a goroutine and a file descriptor for as long as it likes, and neither of the two timeouts reaches it - the response is not finished, so the connection is not idle, and Go clears the read deadline once the request is read; example: one GET /p/<key>/api/epics from a client that sets a small receive buffer (2048) and never reads left 37230 bytes unsent in the server's socket with rwnd_limited 100% for 72 s, while the idle connection next to it was closed at 60 s by the IdleTimeout; ran: the binary built from HEAD, ss -tni on the server's socket (sport = :17431) at t = 73 s
- **2026-12-29 08:19 · Dietmar Schinnerl** — bughunt: change: core/release/notes/ZBHHXD.md - class: a change a user of jaira can notice that no note tells: the fix commit aa70b1007 changed the CLI output and added a refusal (a bind on the network with a loopback --allow-host is refused with a usage error, and the startup line now ends with 'over https') and touched no note file, so a user on an older build is never told; the same is missing in docs/COMMANDS.md, which says --bind needs --allow-host but not that a loopback --allow-host with a bind on the network is refused; ran: git show --stat aa70b1007 (five files, none of them a note)
- **2026-12-29 08:19 · Dietmar Schinnerl** — bughunt: pre-existing: core/web/phone.go:58 - class: a personal read left open on the loopback bind: the phone state (the ids of the registered devices and the decisions the person made with them) is given to every account of this machine, where the messages next to it are given to the owner alone - local(r) asks whether the peer is on this machine, ownMessages (core/web/messages.go:144) asks whether it is this user; example: a second Unix account on this machine opens http://127.0.0.1:7420/p/<key>/api/phone naming the --allow-host and reads the owner's devices and decisions; blame: 061a8fb4af (2026-12-24, before the ticket) - the endpoint asked nothing at all before, so the exposure to the other accounts is older than this change, and the repair at :58 chose the weaker of the two checks the codebase has; read: core/web/phone.go:58, core/web/messages.go:144, core/web/peer.go:20
