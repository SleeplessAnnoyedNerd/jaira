---
id: 01MB0Z2XCPXHAXE3ZZ0AEQAJKP
title: "TestTypingAnAtSuggests fails about one run in a thousand: a random milestone id can start with the typed text"
status: backlog
ready: false
creator: Dietmar Schinnerl
goal: "The test passes whatever milestone id the run draws, so a green suite means the code and not the dice."
context: "A whole-suite run over branch devel/dschinnerl on 2026-12-29 failed on this test and nothing else:\n\n    --- FAIL: TestTypingAnAtSuggests (0.24s)\n        chatmention_test.go:150: \"@q4\" suggests \"q4-release,Q4YPT3\", want \"q4-release\"\n\nIt is not the branch under test. internal/tui is untouched by it, and the same test passed three times in a row afterwards (-count=1).\n\nWhat happens: internal/tui/chatmention_test.go:116 creates a milestone named q4-release with m.createMilestone. The id is random - core/milestone/id.go:20 NewID draws 6 ULID characters - and the test then asserts on line 150 that typing \"@q4\" suggests exactly \"q4-release\".\n\nThat assertion holds only while the drawn id does not itself start with \"q4\". On the failing run it was Q4YPT3, which does. Matching by handle is intended behaviour, not a bug: internal/tui/chatmention.go:111 says suggestions match \"by the start of a name, a word of it or a handle\", and the milestone list is searched by handle too. So the id legitimately matched, and the expectation was the thing that was wrong.\n\nChance of a collision is roughly one run in a thousand (two ULID characters out of 32), so it surfaces as an unexplained red CI run about once in a thousand.\n\nRuled out: not a leak from the repository board (.jaira/milestones holds terminal-and-sync-TSD5D3 and web-board-X9ZMCC, neither starts with q4); not the peer/host work on that branch, which touches core/web and internal/cli only."
definition-of-done: "The test asserts what it means: typing \"@q4\" suggests the milestone named q4-release, whatever id the run draws."
tags:
  - tui
blocked-by: []
related: []
commits: []
created-at: 2026-12-29T13:15:56Z
updated-at: 2026-12-29T13:15:56Z
---

# TestTypingAnAtSuggests fails about one run in a thousand: a random milestone id can start with the typed text

## Definition of Done

- [ ] The test asserts what it means: typing "@q4" suggests the milestone named q4-release, whatever id the run draws.
- [ ] go test ./internal/tui -run TestTypingAnAtSuggests -count=20 green.

## Options

- [ ] brainstorm
- [ ] planning

## Plan

<Steps, in order — filled in by the pre-process step, or by you.>

## Progress

