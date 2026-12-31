// How a tool call reads to a person: the tool's name, and what the agent does with it.
import { botTitle } from "../kit/faces";
import { argLine, argsOf, type Item, taken, type Tool } from "./store";

const MCP = /mcp__(.+?)__([\w-]+)/g;

/** toolName is a tool's name without the machine's spelling: "mcp__smithy__bot" is "smithy: bot". */
export const toolName = (name: string): string =>
  name.replace(MCP, (_, server: string, tool: string) => `${server}: ${tool}`.replace(/_+/g, " "));

/** toolArg is the argument beside the name; a search for tools names them the same way. */
export const toolArg = (t: Tool): string =>
  toolName(argLine(t).replace(/^select:/, "")).replace(/,(?=\S)/g, t.name === "ToolSearch" ? ", " : ",");

/** Word is what an agent says to another. at is the conversation it went to, once the call says which. */
export type Word = { to: string; text: string; at?: string };
/** wordTo is what a call of smithy's own send, its question to a bot or a session it starts, says and to whom ("parent", a session or a
 * bot), when it went out. */
export function wordTo(t: Tool): Word | undefined {
  const tool = /^(?:mcp__)?smithy(?:__|[_.:/])(send|bot|start_session)$/.exec(t.name)?.[1];
  if (t.is_error || !tool) return;
  const a = argsOf(t);
  const to = tool === "start_session" ? "s-new" : tool === "send" ? a.to : a.action === "ask" && a.name;
  const text = tool === "start_session" ? a.message : a.text;
  if (typeof to !== "string" || typeof text !== "string" || !to || !text) return;
  const at = /(?:\(session |"(?:to|id)": ?")(s-[\w-]+)/.exec(t.output ?? "")?.[1];
  return { to, text, ...(at && { at }) };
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
  const to = wordTo(t)?.to;
  if (to) return `Writing to ${/^(s-|parent$)/.test(to) ? "another session" : botTitle(to)}` + more;
  const verb = VERB.find(([r]) => r.test(t.name))?.[1];
  const arg = toolArg(t).trim().split("\n")[0];
  if (!verb || !arg) return "Using " + toolName(t.name) + more;
  const what = verb === "Reading" || verb === "Editing" ? (arg.replace(/\/+$/, "").split("/").pop() ?? arg) : arg;
  return `${verb} ${what.length > MOST ? what.slice(0, MOST - 1).trimEnd() + "…" : what}${more}`;
}
