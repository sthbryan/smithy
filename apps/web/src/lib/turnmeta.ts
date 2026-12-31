import { agentName, type Item, taken } from "./store";

// turnText is an agent turn's prose, what copy and read aloud take.
export const turnText = (it: Item) =>
  it.kind === "agent"
    ? it.parts
        .map((p) => (p.kind === "text" ? p.text : ""))
        .filter(Boolean)
        .join("\n\n")
        .trim()
    : "";

// MAX_TPS is the fastest rate shown; above it the timing is wrong, not the model fast.
const MAX_TPS = 2000;

const SPENT: Record<string, string> = {
  "usage limit": "has reached its usage limit",
  auth: "is not signed in",
  quota: "has no credit left",
};
// spent is the reason when every agent a bot or a session may use said no (roles.Exhausted): "claude:opus (usage limit)".
function spent(detail: string): string {
  const l = [
    ...(/^role \S+: every entry failed: (.+)$/.exec(detail)?.[1] ?? "").matchAll(/([^\s,]+) \(([^)]+)\)(?:, |$)/g),
  ].map(
    ([, who, why]) =>
      `${agentName(/^(api|acp):/.test(who) ? who : who.split(":")[0])} ${SPENT[why] ?? `failed (${why})`}`,
  );
  return l.length ? `${[...new Set(l)].join(", and ")}. Choose another agent, or try again later.` : "";
}

/** failure is why a turn failed, for a person: a command line's own help is no reason, so it goes under more. */
export function failure(detail = ""): { text: string; more?: string } {
  if (/\busage: smithy\b|\bRun smithy help\b/.test(detail)) return { text: "The agent could not start", more: detail };
  const none = spent(detail);
  if (none) return { text: none, more: detail };
  const text = detail.replace(/^smithy agent: /, "");
  return /^exit status \d+$/.test(text) ? { text: "The agent stopped and did not say why", more: text } : { text };
}

type Span = { secs: number; tokens: number; real: boolean } | null;

// ended is when turn k ended: its last event, else the next item or the session's last update. NaN while it runs.
function ended(items: Item[], k: number, updated: string, running: boolean): number {
  const it = items[k];
  const last = k === items.length - 1;
  if (it?.kind !== "agent" || (last && running)) return NaN;
  return Date.parse(it.end ?? (last ? updated : items[k + 1].at));
}

// inTools is how long tools ran between from and to; those that ran at once count once.
function inTools(it: Item, from: number, to: number): number {
  if (it.kind !== "agent") return 0;
  const l = it.parts
    .flatMap((p) => (p.kind === "tools" ? p.tools : []))
    .flatMap((t) => {
      const end = Date.parse(t.at ?? "");
      const took = parseFloat(t.took ?? "") * 1000;
      return end && took ? [[Math.max(from, end - took), Math.min(to, end)]] : [];
    })
    .sort((x, y) => x[0] - y[0]);
  let sum = 0,
    till = from;
  for (const [x, y] of l) {
    if (y > till) sum += y - Math.max(x, till);
    till = Math.max(till, y);
  }
  return sum;
}

// wrote is a turn's pace while its text came, at about four characters a token; null under a second of it.
const wrote = (it: Item): Span =>
  it.kind === "agent" && it.wrote && it.wrote.ms >= 1000
    ? { secs: it.wrote.ms / 1000, tokens: it.wrote.n / 4, real: false }
    : null;

// span is what a finished turn's rate is made of, the best there is: the tokens and the time the model itself
// took, when the harness says both; its pace while it wrote; else the whole turn without its tools, with the
// tokens the daemon counted or an estimate from the text. A turn whose text came whole (agy, cursor, pi, dsh,
// grok…) is timed from its prompt, so its rate shows with ~. Null while it runs or when untimed.
export function span(items: Item[], k: number, updated: string, running: boolean): Span {
  const it = items[k];
  const end = ended(items, k, updated, running);
  if (it?.kind !== "agent" || !(end >= Date.parse(it.at))) return null;
  if (it.gen && it.out) return { secs: it.gen / 1000, tokens: it.out, real: true };
  const pace = wrote(it);
  if (pace) return pace;
  let from = Date.parse(it.at);
  let rough = false;
  const prev = items[k - 1];
  if (end - from < 1000 && prev?.kind === "you" && end - Date.parse(prev.at) >= 1000) {
    from = Date.parse(prev.at);
    rough = true;
  }
  const secs = (end - from - inTools(it, from, end)) / 1000;
  return it.out ? { secs, tokens: it.out, real: !rough } : { secs, tokens: turnText(it).length / 4, real: false };
}

// rateText is the figure in tokens a second, or "" when the time is under a second or the rate is not believable.
export function rateText(tokens: number, secs: number, real: boolean, digits = 0): string {
  if (!(secs >= 1) || !(tokens > 0)) return "";
  const r = tokens / secs;
  if (r < 1 || r > MAX_TPS) return "";
  return (real ? "" : "~") + Number(r.toFixed(real ? digits : 0)) + " tok/s";
}

// turnMeta is the muted line under an answer, as the TUI's turn footer has it: how long the turn
// took (from the prompt before it to its last event) and its output rate (span).
// It stays empty for a turn still running, and the rate for a failed one (its text is an error).
export function turnMeta(items: Item[], k: number, updated: string, running: boolean): { took: string; tps: string } {
  const sp = span(items, k, updated, running);
  if (!sp) return { took: "", tps: "" };
  const prev = items[k - 1];
  const start = Date.parse(items[k].at);
  const from = prev?.kind === "you" && Date.parse(prev.at) <= start ? Date.parse(prev.at) : start;
  const total = (ended(items, k, updated, running) - from) / 1000;
  const took = !(total >= 0.1)
    ? ""
    : total < 60
      ? total.toFixed(1) + "s"
      : Math.floor(total / 60) + "m " + Math.round(total % 60) + "s";
  const r = (items[k] as { failed?: boolean }).failed ? "" : rateText(sp.tokens, sp.secs, sp.real, 1);
  return { took, tps: r };
}

// liveRate is the running turn's rate, as the TUI's liveTPS: what the harness has reported of it, else its pace
// while it writes (~). "" until one is known.
export function liveRate(it: Item | undefined): string {
  if (it?.kind !== "agent") return "";
  if (it.gen && it.out) return rateText(it.out, it.gen / 1000, true);
  const w = wrote(it);
  return w ? rateText(w.tokens, w.secs, false) : "";
}

// running is the turn in progress: the last item when it is an agent turn and the session works.
export const running = (items: Item[] | undefined, working: boolean) => {
  const it = items?.[taken(items) - 1];
  return working && it?.kind === "agent" ? it : undefined;
};

// pace is the rate of the last answer that could be measured, "" before one.
export function pace(items: Item[] | undefined, updated: string, working: boolean): string {
  const l = (items ?? []).slice(0, taken(items ?? []));
  for (let k = l.length - 1; k >= 0; k--) {
    const sp = l[k].kind === "agent" && !(l[k] as { failed?: boolean }).failed ? span(l, k, updated, working) : null;
    const r = sp && rateText(sp.tokens, sp.secs, sp.real);
    if (r) return r;
  }
  return "";
}

// speed is the Session block's "38 tok/s last · 35 avg", as the TUI's work block; "" before a
// measured turn.
export function speed(items: Item[] | undefined, updated: string, working: boolean): string {
  const last = pace(items, updated, working);
  const avg = sessionRate(items, updated, working);
  if (!last || !avg) return "";
  return last + " last · " + (avg.real ? "" : "~") + Math.round(avg.rate) + " avg";
}

// sessionRate is a session's average output tok/s: all output tokens over all streaming time of
// its finished turns that streamed for at least a second. Null when none did.
export function sessionRate(
  items: Item[] | undefined,
  updated: string,
  running: boolean,
): { rate: number; real: boolean } | null {
  let tokens = 0,
    secs = 0,
    real = true;
  const l = (items ?? []).slice(0, taken(items ?? []));
  l.forEach((_, k) => {
    const sp = span(l, k, updated, running);
    if (!sp || (l[k] as { failed?: boolean }).failed || sp.secs < 1 || !(sp.tokens > 0)) return;
    tokens += sp.tokens;
    secs += sp.secs;
    real = real && sp.real;
  });
  const rate = secs ? tokens / secs : 0;
  return rate >= 1 && rate <= MAX_TPS ? { rate, real } : null;
}

// clockFmt is built once: toLocaleTimeString builds a formatter on every call, and every answer's
// footer asks for one on each streamed token.
const clockFmt = new Intl.DateTimeFormat([], { hour: "numeric", minute: "2-digit" });

// clock is when a turn happened: "Just now" in its first minute, else the local time of day.
export function clock(at: string, now = Date.now()): string {
  const t = Date.parse(at);
  if (!t) return "";
  if (now - t < 60_000) return "Just now";
  return clockFmt.format(new Date(t));
}
