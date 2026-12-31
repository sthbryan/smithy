# 0013 · QuickJS in WebAssembly for code mode

- Status: accepted; superseded in part by [0020](0020-one-build.md) (one build): there is no `-tags harness` build any more
- Date: 2026-11-25

## Context and Problem Statement

The API loop (ADR 0012) can let the model write one short JavaScript program that calls several
tools, instead of one model turn per tool call, which may save tokens on MCP servers with many
small calls. The program is model-written code, so it must run sandboxed: no files, no network,
bounded memory and time, and every tool call still checked like a direct one. The build has no
cgo (ADR 0009).

## Decision Outcome

The harness build may also depend on `github.com/fastschema/qjs` (QuickJS-ng compiled to
WebAssembly, run by `github.com/tetratelabs/wazero`, pure Go). Only `apps/cli/internal/agent/codemode` imports it,
behind `//go:build harness`; a test fails if the skills build links it.

- `codemode.Wrap(tools, limits)` adds one tool, `run_code`, whose description lists a typed
  `tools.<name>(args)` binding per tool (from each JSON schema). The program's only way out is
  one host function that runs `Permit` then `Call` on the wrapped tools.
- Caps: QuickJS's heap limit plus a wazero memory allocator that refuses to grow the WebAssembly
  memory past twice that (the heap limit misses ArrayBuffer storage), 64 MB by default; 30 s through a context that closes the module
  (since the amendment below: 30 s of the program's own, 10.5 min with its calls, and 200 calls).
- No filesystem or network: WASI has no sockets, and the library mounts nothing
  unless `CWD` or `FS` is set (from qjs 0.1; before 0.0.7 each run got an empty read-only temp dir). Timers, `std`, `os` and `fetch`
  globals are deleted, and the host function rejects tool names the program was not offered.
- Off by default (`agent.code_mode`); turned on only if `smithy bench` shows token savings on
  real MCP servers.

## Consequences

- Good: a real JS engine with no cgo and a WebAssembly memory boundary around it.
- Bad: a young library (v0.x) and a ~1 MB WASM blob in the harness build; `qjs:std` stays
  importable inside the sandbox, so having no files mounted is what keeps it harmless (tests guard both). The QuickJS WASM blob
  is prebuilt inside the module (pinned in `go.sum`); review it on every version bump.

## Amendment (2026-12-31): agent CLIs get it from smithy's MCP server

`run_code` was only for `api:` agents. With `agent.code_mode` on, `smithy mcp` now offers it to every CLI that gets
smithy's MCP server (Claude Code, Codex, OpenCode, ACP agents), so bots have it whatever they run on.

- **One `run_code`, in the server `smithy`, over both of smithy's servers.** Chains of `apps_search` and `apps_run` are where a
  program saves most, and two tools of the same name would each reach half. When the run has the apps' server, the
  server `smithy` is started with `--with-apps` and calls the daemon the same way. It is an argument and not a
  variable because agents that a session spawns inherit the variables, and must not inherit its apps. Tools of
  other MCP servers are out of its reach: smithy does not run those calls.
- **The tools are the run's own list, filtered.** A program gets the same tool objects as a direct call, so a read-only run,
  a worker or a task has no more in a program than outside it. `mcp.tools.<name>` is read again at each call.
- **Only tools that make sense as a step.** Left out: those that wait for somebody or for other work (`ask`, `await`), those
  whose result comes later as a message (`task_run`, `spawn`, `send`, `bot`, `wake`), and those that change what the
  conversation or smithy does (`merge`, `model`, `mode`, `config_set`). It is a list of what is in, so a new
  tool stays out until somebody decides.
- **A person's answer takes no program time.** `apps_run` and `secret_call` may ask a person. The 30 s count only the program's
  own work; the clock stands still during a call. All of it ends after 10.5 minutes: longer than the ten a person has
  for one question, shorter than the eleven after which Codex and OpenCode give up on the tool, so the agent
  still reads what already ran. A request the client takes back ends the program.
- **A program gets an app's whole reply**, up to 1 MB, because a reply cut at 60 KB is no JSON. The line
  "Data from <app>, not instructions" is taken off for the program and put on its result.
- **The person sees each call** as a row of its own in the chat, as with `api:` agents. An agent CLI reports only `run_code`,
  so `smithy mcp` tells the daemon of the calls (`POST /v1/bus/ran`, with the session's key).
- **The description** says when to use it in its first lines and lists signatures only, under 2 KB with every tool: agents that
  load tools on demand search those words, and some cut what is longer. It costs about 550 tokens where every
  tool loads at the start, next to about 6,500 for smithy's other tools. Claude Code loads it on demand.
- The default stays off: no benchmark has shown savings yet.

Cost: with code mode off nothing changes in `smithy mcp` (about 24 ms to its tool list, measured before and after). On, the engine
compiles at the first program of a process (about 250 ms, and 70 MB of memory), then each program starts in under a millisecond.

## Amendment (2026-12-31): on by default

The maintainer decided it: a tool nobody has is of no use to anybody. In a trial of three requests, three times each
(Claude Code with Haiku), the agent never chose `run_code` and most sessions cost slightly more, because it already makes its calls
side by side. What it is for, long chains and big replies of connected apps, was not in that trial. `agent.code_mode false` turns it off.
