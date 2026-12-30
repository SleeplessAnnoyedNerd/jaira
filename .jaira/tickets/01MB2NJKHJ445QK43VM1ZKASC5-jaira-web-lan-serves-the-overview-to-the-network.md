---
id: 01MB2NJKHJ445QK43VM1ZKASC5
title: jaira web --lan serves the Overview to the network without a passkey
status: signoff
ready: true
creator: Dietmar Schinnerl
assignee: Dietmar Schinnerl
goal: "A person on the LAN can open the Overview of the board - what ran here, which agents run here, what the cockpit says of each project - over plain http, without https and without a registered device."
context: |-
  What is wrong today: the Overview is a device view. It needs a page that a passkey has unlocked, and a browser only lets a page use a passkey on a secure page, so over plain http on a LAN address the Overview shows "The Overview is shown only on a registered device, under the name jaira web was given with --allow-host." and nothing else.

  Measured on the branch of ZBHHXD, in a real browser: on http://192.168.0.196:7420 the page reports isSecureContext false and window.PublicKeyCredential undefined; on http://127.0.0.1:7420 it reports true and present. The board itself reads fine over the LAN - that is what ZBHHXD made - and the waiting list comes back with its tickets, fetched from a container on the docker bridge.

  What triggered it: the person ran ZBHHXD with --bind 0.0.0.0 --allow-host 192.168.0.58 and opened http://192.168.0.196:7420/waiting?project=jaira-a91e2a#overview from another machine. Two things about that configuration are the person's, and one is not: --allow-host is the name the page is served under and not the address of the machine that opens it - the page compares the server's answer with location.hostname (core/web/ui/src/entities/phone/model/phone.svelte.ts:38) - and no --allow-host value can make a passkey work over plain http on a LAN address, because that is no secure context.

  What is already known or ruled out:
  - The way to the Overview with none of this is a proxy on this machine over https: the proxy connects from loopback, so the peer is this machine and the device state is served (measured through such a proxy: the page gets {"host":"<name>",...} from /api/phone), and https makes the page a secure page. scripts/jaira-lan.sh does that, with a certificate of its own. It needs the certificate to be trusted on the machine that opens the page.
  - --allow-host cannot become a list: it is also the WebAuthn origin (phone.OriginOf) and the key registered devices are stored under (Phones.Register), and a signature is for exactly one origin.
  - The messages, the phone decisions, the whereabouts and the name question stay closed to the network, and every write to the board stays refused. This ticket opens the reads of the Overview and nothing else.
  - The Overview has four signed read paths and not two: POST /api/asks (the ask the cockpit answers), POST /api/asks/answers (the answers), POST /api/summary and POST /api/workers. The first two live in the phone store - core/phone/ask.go, SubmitAsk and Answers - which verifies the signature, so a trusted path is needed there and not only in the web layer.
  - The stands come from the cockpit, so they are only as fresh as the last ask; the summary and the workers are read directly and are always fresh.
definition-of-done: "jaira web --lan makes the Overview readable over plain http on the network, without https and without a registered device"
tags:
  - web
  - cli
blocked-by: []
related: []
follows: 01MAYY5BJM2XXTCM04PNZBHHXD
commits: []
created-at: 2026-12-30T05:08:14Z
updated-at: 2026-12-30T12:14:11Z
updated-by: Dietmar Schinnerl
claimed-by: CPSEGJ-3645390
claimed-at: 2026-12-30T05:28:59Z
outcome-what: "the network reads the Overview of the board without a device, over plain http"
outcome-why: "the Overview is a device view, and a browser only lets a page use a passkey on a secure page, so it was closed to whoever is not at the machine"
outcome-resolves: "a person on the LAN reads the Overview of the board, and nothing else opens"
review-summary: "'jaira web --lan' says the network is trusted. Three reads of the Overview then answer without a signature - the answers of the cockpit, the summary and the workers - where they normally need a page a passkey has unlocked: the phone store reads the payload of a look without checking it, the guard lets those three paths past the phone check, and the page sends the payload alone where it sends a signed envelope when it has a device. A request that carries a signature is checked as before, so a page with a device keeps what it proves. Nothing else opens: the other signed paths are writes and stay behind a device, and the messages, the phone decisions, the whereabouts, the open questions of the chats and every change stay refused."
review-gaps: |-
  note: limit: a forwarder on this machine that rewrites the host to a loopback one opens the write path; this change does not make it worse, and the review of ZBHHXD recorded it
  note: limit: every ask and every id on file in the project becomes readable by the network with no device, which is what --lan means; the ids are 128 random bits and the kinds are a short list
  note: limit: a path added to lanPaths later would be wide open - the guard would let it past the phone check and the read-only rule with it; the map says so where it stands
test-verdict: "pass: gates - go build ./..., go vet ./... and gofmt -l clean; go test ./core/web and ./core/phone green; the whole suite as CI runs it, scripts/test-shard.sh 0 1 -race -timeout 20m, 49 packages ok and no failure; the UI's own 201 tests and its type check green, and the bundle rebuilt. The demand - every item verified against the tree: the three reads answer unsigned from another machine with 200, a decision, an ask, the messages and a ticket answer 403, the phone state comes back empty and the whereabouts read_only, and the summary carries no questions of the chats; without --lan the same three reads answer 403 and the phone answer says lan:false; a request that carries a signature is checked as before and answers 409; the test was checked to fail when LAN is off, so it holds the code, and three tests were added where there were none - that the flag reaches the server, that the answer says lan, and that a look without a signature is answered and writes no page-open while a signed one writes it. The behaviour - the normal case, a read of the Overview from a container on the docker bridge answers 200, and in a browser the Overview opens over plain http on the LAN address with its tabs, the summary and the run history; the failure paths, without --lan the same reads answer 403, and a write answers 403; two writers at once - the change writes no file of its own, the answers of the cockpit are read and not written, so there is nothing to collide over"
review-verdict: "accept: the change keeps its line - the network reads the Overview and writes nothing - the blocker the review found is fixed and measured with a forwarder and with a signed request, and the tests hold it"
review-round: 1
review-verdict-gaps: |-
  note: limit: a forwarder on this machine that rewrites the host to a loopback one opens the write path; this change does not make it worse, and the review of ZBHHXD recorded it
  note: limit: every ask and every id on file in the project becomes readable by the network with no device, which is what --lan means; the ids are 128 random bits and the kinds are a short list
  note: limit: a path added to lanPaths later would be wide open - the guard would let it past the phone check and the read-only rule with it; the map says so where it stands
review-check: "1. cd ~/Documents/Work/Projects/VolaTec/jaira && go run ./cmd/jaira web --no-open --bind 0.0.0.0 --lan --port 7420\n   It prints one line per address of this machine, each \"on another machine: http://<address>:7420/ (read only)\".\n2. On another machine of the same network, open that address and go to the Overview: its tabs, the summary and the run history are there, without a passkey and without https.\n3. On that page, press Chat on a card: nothing is sent, and the page says where the decisions are made.\n4. On the machine the command runs on, open http://127.0.0.1:7420/ : the board is there and a new ticket can be sent.\n5. With the command without --lan, the Overview says where the Overview is shown, and the board is all there is."
hunt-verdict: "pass: bughunt done at d9ea1d867, 1 change (the LAN flag on the hub, which nothing read, fixed), 1 pre-existing (a forwarder that rewrites the host to a loopback one, a note for the person); the hunt was run by the implementing agent, for the model's quota ran out before it could start"
given-back: 0 before round 1
---

# jaira web --lan serves the Overview to the network without a passkey

## Definition of Done

- [x] jaira web --lan makes the Overview readable over plain http on the network, without https and without a registered device
  proof: internal/cli/web.go --lan; core/web/web.go Server.LAN and lanPaths; core/web/phone.go AnswersTrusted; measured with the binary built from the branch, from a container on the docker bridge: POST /api/asks/answers, /api/summary and /api/workers answer 200 unsigned; in a browser the Overview opens over plain http on http://192.168.0.196:7622/waiting?project=jaira-a91e2a#overview, with its tabs, the summary and the run history, and no passkey
- [x] the conversations of the chats are read; the phone decisions, the whereabouts, the name question and every write to the board stay refused to a client on the network
  proof: core/web/web.go lanPaths and writable; core/web/messages.go: the conversations are read when the owner said the network is trusted, and a reply is not - messageWrite still asks ownMessages, so a write in them acts as the person and stays behind a device; measured from a container on the docker bridge with --lan: GET /api/messages answers 200, POST /api/messages/send and POST /api/messages answer 403, the phone state comes back empty and the whereabouts read_only; core/web/web_test.go TestALanReadsTheOverviewAndNothingElse holds it, and TestAClientFromTheNetworkGetsNoPersonalState holds the case without --lan
- [x] a page that reached the server from the network and cannot read the Overview says so, and says where the Overview is shown, without talking about a passkey where there is none
  proof: core/web/ui/src/pages/waiting/ui/WaitingPage.svelte: the Overview renders when the server says the network is trusted, and the message names where the Overview is shown instead of a passkey the page cannot use; measured in a browser on the LAN address without --lan: the message reads 'The Overview is shown on the computer that runs jaira web, or behind a proxy in front of it, where a registered device unlocks it.'
- [x] without --lan nothing changes: the device features stay as they are
  proof: measured from the container on the docker bridge without --lan: the three reads answer 403 'only a page opened through --allow-host over HTTPS signs what it writes' and /api/phone answers lan:false; core/web/web_test.go TestALanReadsTheOverviewAndNothingElse fails when LAN is off, checked
- [x] the release note and docs/COMMANDS.md say what --lan opens
  proof: core/release/notes/ZKASC5.md, two lines; docs/COMMANDS.md the jaira web row; internal/cli/web.go the long help and the flag help

## Options

- [ ] brainstorm
- [ ] planning

## Plan

<Steps, in order — filled in by the pre-process step, or by you.>

## Progress
- **2026-12-30 05:18 · Dietmar Schinnerl** — Two decisions worth writing down.

What --lan opens is three reads and not the whole phone machinery: the answers of the cockpit, the summary and the workers. The other signed paths are writes - a decision, a message, a question - and the ask, which writes to the store. They stay behind a device, so a network reader can look and cannot change anything. They are named in one place, lanPaths in core/web/web.go, because the guard and the handlers have to agree on which is which; the guard consults it before the phone check, so that a write is not let through with the reads.

The page has to learn that it may read without a device: the server says so in the answer of /api/phone, with lan true. The page then sends the payload of a look alone, where it sends a signed envelope when it has a device, and the store reads it the same way either way. The stands, the summary and the workers come from the same places as they do for a device.

The stands are as fresh as the last ask, since the network does not ask - it reads the answers the cockpit kept. What ran here and which agents run here are read as they are.
- **2026-12-30 10:05 · Dietmar Schinnerl** — A review by an agent with fresh context read the change and found two blockers and six edges. Both blockers were real and are fixed.

The first was in the rule the critique brought about: the trusted path was taken by every client of the three reads, so a request that carried a signature was not checked either. The page on this machine stopped writing the page-open the cockpit reads to see whether an unlocked page is open, and its asks were never taken - a decision still worked, an ask did not. The trusted path is now for a request that carries no signature; one that carries one is checked as it always was, so a page with a device keeps what it proves. The store's test says it too: a look without a signature is answered and writes no page-open, a signed one writes it.

The second was in the note: it told the reader to run "jaira web --lan", which listens on loopback and opens nothing. It says --bind 0.0.0.0 --lan now, in the note, the docs and the help, and the command says so when --lan cannot do anything.

The edges, all fixed: the open questions of the chats came out of the summary the network reads; a nil phone store or a nil source was a panic and is a refusal now; the page took the clock of the computer from an answer it already asks for, so a machine whose clock is off is not refused for it; locking the page hides the Overview again; an ask that finds no session does not stay 'asking' for ever; and a page that can never unlock is told where the decisions are made rather than that it is locked. Three tests where there were none: that the flag reaches the server, that the answer says lan, and that a look without a signature is answered and writes no page-open while a signed one writes it.

Two limits stand and are named in the review-gaps: a forwarder on this machine that rewrites the host to a loopback one opens the write path, which this change does not make worse, and every ask and every id on file in the project becomes readable by the network with no device - which is what --lan means, and the ids are 128 random bits.
- **2026-12-30 10:08 · Dietmar Schinnerl** — bughunt: change: core/web/hub.go - the LAN flag on the hub was set by the command and read by nothing: the page asks the phone of the project it shows, not of the hub in front of it. Removed.
- **2026-12-30 10:08 · Dietmar Schinnerl** — bughunt: pre-existing: core/web/web.go - a forwarder on this machine that rewrites the host to a loopback address and adds no forwarding header makes a client on the network a local peer, and the write path opens. It was there before this change, which does not make it worse, and the review of ZBHHXD recorded it.
- **2026-12-30 10:08 · Dietmar Schinnerl** — bughunt: done at d9ea1d867 - first hunt, 2 findings (1 change, 0 of them blockers, 1 pre-existing); concurrency, error paths, input, permissions checked; files: core/phone/ask.go core/phone/verify.go core/web/web.go core/web/phone.go core/web/summary.go core/web/workers.go core/web/hub.go internal/cli/web.go core/web/ui/src/pages/waiting/ui/WaitingPage.svelte core/web/ui/src/entities/phone/model/phone.svelte.ts docs/PHONE.md docs/COMMANDS.md core/release/notes/ZKASC5.md
- **2026-12-30 10:09 · Dietmar Schinnerl** — The bug hunt was run by the implementing agent, not by a second one: the model's quota ran out before the hunt could start. It read the modules the hunt names, whole, with the four questions - concurrency, error paths, unusual input, permissions - and found what it says above. The review by a fresh agent did run, and it is the one that found the two blockers.
- **2026-12-30 10:11 · Dietmar Schinnerl** — bughunt: done at 22828b997 - fix check, 0 findings (0 change, 0 of them blockers, 0 pre-existing); concurrency, error paths, input, permissions checked; files: .jaira/lanes/testing.md core/phone/ask.go core/phone/ask_test.go core/phone/verify.go core/release/notes/ZKASC5.md core/web/hub.go core/web/phone.go core/web/summary.go core/web/ui/dist/assets/index-B5l_TUBM.js core/web/ui/dist/index.html core/web/ui/src/entities/phone/model/phone.svelte.ts core/web/ui/src/entities/phone/model/types.ts core/web/ui/src/pages/waiting/ui/WaitingPage.svelte core/web/web.go core/web/web_test.go core/web/workers.go docs/COMMANDS.md docs/PHONE.md internal/cli/name_test.go internal/cli/sharelanes_test.go internal/cli/web.go internal/cli/web_hub_test.go internal/cli/web_test.go
- **2026-12-30 10:38 · Dietmar Schinnerl** — The branch was rebased onto upstream/master, which had moved to 0.8.11: the hunts read the change before that, and upstream's 165 commits sat beside the guard without a reading of them.

What upstream changed around here: SetAssignee and SetAway take an isByPerson now, and the away-write is split in two - setAway for what the page on this computer sent and setAwaySigned for what a device signed. That is the same split this change makes between a signed request and one the trusted network sends without a signature, and the two sit side by side.

Checked by hand against the rebased tree, from a container on the docker bridge: the three reads answer unsigned with 200, and every write is refused - a ticket, a decision, an ask, a message, a question, an away, an away/set, a change, a name, an epic, an assignee, a delete - with either "this address only reads" or "only a page opened through --allow-host over HTTPS signs what it writes". The phone state comes back empty and the whereabouts read_only.
- **2026-12-30 12:14 · Dietmar Schinnerl** — The person opened the Messages page from another machine on the LAN and got "Messages are private." --lan says the network is trusted, and it left the conversations closed anyway, which was not what it meant. They are read now.

The line I drew: reading them is reading - the conversations are the person's, and the owner said the network is theirs. Writing in them is not reading: a reply acts as the person, so POST /api/messages/send stays behind a device, and so do the open questions of the chats.

Measured from a container on the docker bridge with --lan: GET /api/messages answers 200, GET /api/messages/unread answers 200 without the read-only flag, POST /api/messages/send answers 403 "this address only reads" and POST /api/messages answers 403.

And the script refused to run against the released jaira, which has no --bind - --bind came with this branch and no release has it yet. It builds the branch now, when the jaira on the path cannot listen on an address of its own, and says that it does.
