import { expect, it } from "vitest";
import type { Item, Tool } from "./store";
import { doing, talk, toolArg, toolName } from "./toolname";

const turn = (...tools: Tool[]): Item[] => [{ kind: "agent", parts: [{ kind: "tools", tools }], at: "" }];

it("names the tool of any MCP server without the machine's spelling", () => {
  expect(toolName("mcp__smithy__bot")).toBe("smithy: bot");
  expect(toolName("mcp__claude_ai_Gmail__search_threads")).toBe("claude ai Gmail: search threads");
  expect(toolName("Read")).toBe("Read");
  expect(toolArg({ name: "ToolSearch", args: { query: "select:mcp__smithy__bot,mcp__x__y" } })).toBe(
    "smithy: bot, x: y",
  );
  expect(toolArg({ name: "Bash", args: { command: "echo a,b" } })).toBe("echo a,b");
});

it("says which call runs now, and nothing when none does", () => {
  const now = (name: string, args: unknown): Tool => ({ name, args, running: true });
  const ls = { name: "Bash", args: { command: "ls" } };
  expect(doing(turn(ls, now("Read", { file_path: "/w/README.md" })))).toBe("Reading README.md");
  expect(doing(turn(ls))).toBe("");
  expect(doing(turn(now("Read", { path: "a.ts" }), now("Read", { path: "b.ts" })))).toBe("Reading b.ts and 1 more");
  expect(doing(turn(now("edit", { path: "a/b.ts" })))).toBe("Editing b.ts");
  expect(doing(turn(now("Bash", { command: "go test ./...\necho" })))).toBe("Running go test ./...");
  expect(doing(turn(now("Bash", { command: "x".repeat(90) })))).toHaveLength("Running ".length + 60);
  expect(doing(turn(now("mcp__linear__get_issue", { id: "A-1" })))).toBe("Using linear: get issue");
  expect(doing(turn(now("mcp__smithy__bot", { action: "ask", name: "hola", text: "Hi" })))).toBe("Writing to hola");
  expect(doing([{ kind: "you", text: "go", at: "" }])).toBe("");
  expect(doing(undefined)).toBe("");
});

it("takes what was sent to another agent out of the steps, in order", () => {
  const say = (more: object = {}): Tool => ({ name: "mcp__smithy__send", args: { to: "hola", text: "Hi" }, ...more });
  const ls = { name: "Bash", args: { command: "ls" } };
  const word = { to: "hola", text: "Hi" };
  expect(talk([ls, ls, say(), ls])).toEqual([[ls, ls], word, [ls]]);
  expect(talk([say({ name: "smithy_send", args: JSON.stringify(word) })])).toEqual([word]);
  // A question to a bot is one too, and says in which conversation it is.
  const ask = { name: "mcp__smithy__bot", args: { action: "ask", name: "hola", text: "Hi" } };
  expect(talk([{ ...ask, output: 'Asked hola (session s-1f, "Lunch"). Its answer' }])).toEqual([
    { ...word, at: "s-1f" },
  ]);
  expect(talk([say({ output: '{"from": "s-1", "to": "s-2"}' })])).toEqual([{ ...word, at: "s-2" }]);
  const start = { name: "mcp__smithy__start_session", args: { message: "Hi" }, output: '{\n  "id": "s-9f"\n}' };
  expect(talk([start])).toEqual([{ to: "s-new", text: "Hi", at: "s-9f" }]);
  expect(talk([{ ...ask, args: { action: "list" } }])).toHaveLength(1);
  // One that did not go out, and the send of another server, are steps like any other.
  const no = [say({ is_error: true }), say({ name: "mcp__mail__send" })];
  expect(talk(no)).toEqual([no]);
});
