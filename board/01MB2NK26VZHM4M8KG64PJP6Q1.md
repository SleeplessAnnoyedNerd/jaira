---
id: 01MB2NK26VZHM4M8KG64PJP6Q1
title: scripts/jaira-lan.sh serves the page to the LAN over https
status: signoff
ready: true
creator: Dietmar Schinnerl
assignee: Dietmar Schinnerl
goal: "There is a script that serves jaira web to the LAN over https, with a certificate of its own, so that a browser on another machine treats the page as a secure page and the device features work."
context: |-
  What is wrong today: the Overview of the board needs a page a passkey has unlocked, and a browser only lets a page use a passkey on a secure page. So a person on the LAN reads the board over plain http - that is ZBHHXD - but the Overview stays closed to them.

  What triggered it: the person opened the Overview from another machine on ZBHHXD's branch and got "The Overview is shown only on a registered device, under the name jaira web was given with --allow-host." A proxy on this machine answers both halves of that: it connects from loopback, so the peer is this machine and the server serves the device state (measured through such a proxy: the page gets {"host":"<name>",...} from /api/phone), and https makes the page a secure page.

  How it works: jaira web listens on loopback with --allow-host set to the name the page is served under, and ssl-proxy (~/bin/ssl-proxy-linux-amd64) terminates TLS in front of it. The certificate is made once with openssl and kept, so that the passkeys registered under that name stay valid. The name has to be a name and not an address, because a passkey is bound to the name the browser sees; the machine that opens the page has to resolve it to this one.

  What is already known or ruled out:
  - The certificate has to be trusted on the machine that opens the page, or the browser does not treat the page as secure and the passkey cannot be used at all. The script says how on Linux, macOS and Windows.
  - The script needs a jaira that has --bind, which no release has yet; it says so instead of failing obscurely.
  - Without the script the same is done by hand: tailscale serve in front of jaira web, over https, with --allow-host set to the name it serves. The script is the same thing with a certificate of its own, for a LAN without tailscale.
definition-of-done: "scripts/jaira-lan.sh starts jaira web on loopback and a TLS proxy in front of it, and stops both when it is stopped"
tags:
  - web
  - docs
blocked-by: []
related: []
commits: []
created-at: 2026-12-30T05:08:29Z
updated-at: 2026-12-30T10:38:10Z
updated-by: Dietmar Schinnerl
claimed-by: CPSEGJ-3645390
claimed-at: 2026-12-30T05:29:11Z
outcome-what: "there is a script that serves the page to the LAN over https, with a certificate of its own"
outcome-why: "the Overview needs a secure page, and a proxy on this machine gives both that and the device state"
outcome-resolves: "a person on the LAN opens the Overview over https, without the tailnet a proxy of one's own"
review-summary: "A script that serves jaira web to the LAN over https, with a certificate of its own: it starts jaira web on loopback with --allow-host set to the name the page is served under, and ssl-proxy in front of it with a certificate made once by openssl and kept, so that the passkeys registered under that name stay valid. It prints what the machine that opens the page has to do - resolve the name, trust the certificate, register a device - and it stops both processes when it is stopped."
review-gaps: "note: limit: the certificate has to be trusted on the machine that opens the page, or the browser does not treat the page as secure and the passkey cannot be used; the script prints the four ways and does none of them, for trusting a certificate is the machine owner's call and needs root there"
test-verdict: "pass: gates - sh -n on the script, and the whole suite green over the branch with -race, 49 packages ok and no failure; the demand - every item verified by running the script: it brings jaira up on 127.0.0.1 and the proxy on *:8446, https://jaira.lan:8446/ answers 200 through it and /api/projects comes back, the certificate is made once in the state directory and kept, the printed instructions name the address of this machine and the four ways to trust the certificate, and with the installed jaira 0.8.8 - which has no --bind - the script says so and exits 1, as it does when the port is taken; after the hunt: it waits for the proxy and says what it said when the proxy stops. The behaviour - the normal case, the script brings the page up over https and the board answers through it; the failure paths, the two refusals above; two writers at once - the script starts one jaira and one proxy and stops both with a trap, and it refuses to start a jaira on a port that is taken"
hunt-verdict: "pass: bughunt done at e9a4cce15, 2 change (both fixed: the proxy that stopped unnoticed, and the broken hosts line), 0 pre-existing; the hunt was run by the implementing agent, for the model's quota ran out before it could start"
review-verdict: "accept: the script brings the page up over https and says what the machine that opens it has to do; the hunt's two findings are fixed and measured"
review-round: 1
review-verdict-gaps: "note: limit: the certificate has to be trusted on the machine that opens the page, or the browser does not treat the page as secure and the passkey cannot be used; the script prints the four ways and does none of them, for trusting a certificate is the machine owner's call and needs root there"
review-check: "1. JAIRA_BIN=/path/to/jaira-with---bind scripts/jaira-lan.sh\n   It prints the URL to open, the hosts line for the machine that opens it, the certificate and the four ways to trust it, and how to register a device.\n2. On another machine of the same network: add the hosts line, copy the certificate as the instructions say, and open the URL.\n3. The board answers over https there, and the page is a secure page: the browser lets it use a passkey.\n4. Ctrl-C stops the script, and both jaira and the proxy go with it."
given-back: 0 before round 1
---

# scripts/jaira-lan.sh serves the page to the LAN over https

## Definition of Done

- [x] scripts/jaira-lan.sh starts jaira web on loopback and a TLS proxy in front of it, and stops both when it is stopped
  proof: scripts/jaira-lan.sh: jaira web on 127.0.0.1 and ssl-proxy in front of it, both in the background, killed by a trap on exit; measured: the proxy listens on *:8444 and jaira on 127.0.0.1:7430, and https://jaira.lan:8444/ answers 200
- [x] it makes a certificate for the name the page is served under, once, and keeps it, so the passkeys under that name stay valid
  proof: scripts/jaira-lan.sh makes the certificate with openssl once, in ~/.jaira/lan, and keeps it; the certificate is for the name the page is served under, with the name and localhost and 127.0.0.1 as subject alternative names, so a passkey can be bound to it
- [x] it prints what the machine that opens the page has to do: resolve the name, trust the certificate, and how to register a device
  proof: scripts/jaira-lan.sh prints the URL, the hosts line for the machine that opens the page, the certificate path and how to trust it on Linux, macOS and Windows, and how to register a device; measured: the output names the address of this machine and the certificate
- [x] it says clearly when it cannot: no jaira with --bind on the path, no openssl, no ssl-proxy, or a port already taken
  proof: measured: with the installed jaira 0.8.8, which has no --bind, the script says 'jaira web has no --bind; set JAIRA_BIN to a build that has it' and exits 1; with the port taken it says 'jaira web stopped: jaira: cannot listen on 127.0.0.1:7420: ... address already in use' and exits 1
- [x] the release note mentions it
  proof: core/release/notes/PJP6Q1.md

## Options

- [ ] brainstorm
- [ ] planning

## Plan

<Steps, in order — filled in by the pre-process step, or by you.>

## Progress
- **2026-12-30 10:09 · Dietmar Schinnerl** — bughunt: change: scripts/jaira-lan.sh - the proxy was started and then left to a half second's sleep: a proxy that died - a certificate it cannot read, a port that is taken - left the person with an address that answers nothing and no word that it had stopped. It waits for the proxy now, as it waits for jaira.
- **2026-12-30 10:09 · Dietmar Schinnerl** — bughunt: change: scripts/jaira-lan.sh - the hosts line was broken where the address of this machine is not known: it read 'echo " jaira.lan" | sudo tee -a /etc/hosts'. It says to add it by hand there.
- **2026-12-30 10:09 · Dietmar Schinnerl** — bughunt: done at e9a4cce15 - first hunt, 2 findings (2 change, 0 of them blockers, 0 pre-existing); concurrency, error paths, input, permissions checked; files: scripts/jaira-lan.sh core/release/notes/PJP6Q1.md
- **2026-12-30 10:11 · Dietmar Schinnerl** — bughunt: done at 22828b997 - fix check, 0 findings (0 change, 0 of them blockers, 0 pre-existing); concurrency, error paths, input, permissions checked; files: .jaira/lanes/testing.md scripts/jaira-lan.sh core/release/notes/PJP6Q1.md
- **2026-12-30 10:38 · Dietmar Schinnerl** — The branch was rebased onto upstream/master at 0.8.11; the script does not depend on it and was not changed by the rebase.
