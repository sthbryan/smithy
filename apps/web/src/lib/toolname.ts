// How a tool call reads to a person: the tool's name, and what the agent does with it.
import { argLine, argsOf, type Item, taken, type Tool } from "./store";

const MCP = /mcp__(.+?)__([\w-]+)/g;

/** toolName is a tool's name without the machine's spelling: "mcp__smithy__bot" is "smithy: bot". */
export const toolName = (name: string): string =>
  name.replace(MCP, (_, server: string, tool: string) => `${server}: ${tool}`.replace(/_+/g, " "));

/** toolArg is the argument beside the name; a search for tools names them the same way. */
export const toolArg = (t: Tool): string =>
  toolName(argLine(t).replace(/^select:/, "")).replace(/,(?=\S)/g, t.name === "ToolSearch" ? ", " : ",");

export type Word = { to: string; text: string };
/** wordTo is what a call of smithy's own send says and to whom ("parent", a session or a bot), when it went out. */
export function wordTo(t: Tool): Word | undefined {
  if (t.is_error || !/^(mcp__)?smithy(__|[_.:/])send$/.test(t.name)) return;
  const a = argsOf(t);
  if (typeof a.to === "string" && typeof a.text === "string" && a.to && a.text) return { to: a.to, text: a.text };
}
/** talk is a run of calls with what was sent to others on its own, in order. */
export function talk(l: Tool[]): (Tool[] | Word)[] {
  const out: (Tool[] | Word)[] = [];
  for (const t of l) {
    const w = wordTo(t);
    const last = out.at(-1);
    if (w) out.push(w);
    else if (Array.isArray(last)) last.push(t);
    else out.push([t]);
  }
  return out;
}

const VERB: [RegExp, string][] = [
  [/^(read|view|notebookread)$/i, "Reading"],
  [/^(edit|multiedit|write|notebookedit|patch|apply_patch)$/i, "Editing"],
  [/^(bash|shell|exec|exec_command|local_shell)$/i, "Running"],
  [/^(grep|glob|search|list|ls|toolsearch|websearch)$/i, "Looking for"],
  [/^webfetch$/i, "Opening"],
];
const MOST = 60;

/** open is the calls of the turn that runs which have not ended, the first one first. */
export function open(items: Item[] | undefined): Tool[] {
  const it = items?.[taken(items) - 1];
  return it?.kind === "agent"
    ? it.parts.flatMap((p) => (p.kind === "tools" ? p.tools.filter((t) => t.running) : []))
    : [];
}

/** doing is the call that runs now, as "Reading README.md", and how many run with it; "" while none does. */
export function doing(items: Item[] | undefined): string {
  const all = open(items);
  const t = all.at(-1);
  if (!t) return "";
  const more = all.length > 1 ? ` and ${all.length - 1} more` : "";
  const verb = VERB.find(([r]) => r.test(t.name))?.[1];
  const arg = toolArg(t).trim().split("\n")[0];
  if (!verb || !arg) return "Using " + toolName(t.name) + more;
  const what = verb === "Reading" || verb === "Editing" ? (arg.replace(/\/+$/, "").split("/").pop() ?? arg) : arg;
  return `${verb} ${what.length > MOST ? what.slice(0, MOST - 1).trimEnd() + "…" : what}${more}`;
}
