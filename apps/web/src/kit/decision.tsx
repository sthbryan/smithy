// A question that waits for you, on one line: who asks, what, and its answers. On a chat it is a
// panel over the composer (features/chat/ask); here it is answered when the answers are short.
import { useState } from "preact/hooks";
import { denyOnly, isAsk, option } from "../lib/askview";
import { talkOf } from "../lib/group";
import { decide } from "../lib/live";
import { notifyError, tell } from "../lib/notify";
import { origin, originLabel } from "../lib/origin";
import { useMain } from "../lib/prefs";
import { ago, type Dec, place, primary, type Sess } from "../lib/store";
import { label, shortPR, split } from "../components/ui";
import { Btn, I, type Icon, Who } from "./kit";
import { botTitle } from "./faces";

/** kindIcon is what a question is about. */
export function kindIcon(d: Dec): Icon {
  if (d.id.startsWith("secret:")) return "key";
  if (d.id.startsWith("routine:")) return "clock";
  if (/^(guard|perm|talk):/.test(d.id)) return "shield";
  // What it asks is its first line; the rest is what to know first.
  const q = d.question.split("\n")[0];
  if (/^create the bot/i.test(q)) return "bot";
  if (/\bmerge|integr|pull request/i.test(q)) return "merge";
  if (/\bcommit/i.test(q)) return "commit";
  if (/\bplan|spec\b/i.test(q)) return "layers";
  if (/\bschedule|routine|rutina|every (day|week)/i.test(q)) return "clock";
  return "chat";
}
/** answerIcon is an answer's icon, from what it does; the main one falls back to a check. */
export function answerIcon(o: string, main: boolean): Icon {
  if (/later|not yet|wait|hold|todav/i.test(o)) return "clock";
  if (/^(deny|no|reject|cancel|discard|drop|stop|leave|keep it|dejar)/i.test(o)) return "x";
  if (/merge|integr/i.test(o)) return "merge";
  if (/commit/i.test(o)) return "commit";
  if (/^(run|start|begin|empez)/i.test(o)) return "play";
  if (/always/i.test(o)) return "shield";
  if (/^(allow|yes|approve|accept|ok|s[ií])\b/i.test(o)) return "check";
  if (/change|edit|cambi/i.test(o) && !main) return "edit";
  return main ? "check" : "list";
}
/** short says whether a question can be answered on its line: a few short answers and nothing more to read. An open question is not: it wants words. */
export const short = (d: Dec) =>
  !d.multi &&
  !(d.free && isAsk(d)) &&
  !d.questions?.length &&
  d.options.length > 0 &&
  d.options.length <= 3 &&
  d.options.every((o) => o.length <= 22);

/** worded is an open question: it wants words and has nothing to choose. */
export const worded = (d: Dec) => !!d.free && isAsk(d) && !d.questions?.length;

/** DecisionRow links a long question to its session; onOpen opens it where it is instead (the Decisions page).
 * With whole the picture and the words open it too, and an open question has its field under it (the simple home). */
export function DecisionRow({
  d: asks,
  sessions,
  open,
  onOpen,
  whole,
}: {
  d: Dec;
  sessions: Record<string, Sess>;
  open?: boolean;
  onOpen?: () => void;
  whole?: boolean;
}) {
  const d = denyOnly(asks);
  const [busy, setBusy] = useState("");
  const mainBot = useMain();
  const s = sessions[d.session];
  const at = s && talkOf(sessions, s);
  const from = origin(d, sessions);
  const { title, code } = split(d.question);
  const [head, ...rest] = title.split("\n").filter((l) => l.trim());
  const first = shortPR(head ?? "");
  const name = botTitle(s?.bot) || s?.title || (from ? originLabel(from) : botTitle(mainBot));
  const more = [
    name,
    at !== s && at?.title,
    !s?.bot && s ? place(s) : "",
    code,
    ...rest.filter((l) => !/^https?:\S+$/.test(l.trim())),
  ]
    .filter(Boolean)
    .join(" · ");
  const href = at ? "#/s/" + encodeURIComponent(at.id) : "#/decisions";
  const main = primary(d);
  const say = async (o: string) => {
    setBusy(o);
    const err = await decide(d.id, o).catch(String);
    setBusy("");
    if (err) return notifyError("Could not answer", err);
    tell({
      k: "ok",
      bot: s?.bot,
      agent: s?.agent,
      tile: s?.group || s?.bot || s?.id,
      t: option(label(o)).label,
      d: first,
    });
  };
  const answers = [...d.options].sort((a, b) => Number(a === main) - Number(b === main));
  const pic = (
    <>
      <Who bot={s?.bot || (s ? undefined : mainBot)} agent={s?.agent} z={40} />
      <i>
        <I n={kindIcon(d)} z={12} />
      </i>
    </>
  );
  const words = (
    <>
      <b>{first}</b>
      <span class="d">{more}</span>
    </>
  );
  return (
    <div class="dec row1" data-decision={d.id}>
      {whole ? (
        <span class="em2">{pic}</span>
      ) : (
        <a class="em2" href={href} aria-label={"Open " + name}>
          {pic}
        </a>
      )}
      {whole ? (
        <button type="button" class="tx" aria-expanded={open} title={ago(d.asked)} onClick={onOpen}>
          {words}
        </button>
      ) : (
        <a class="tx" href={href} title={ago(d.asked)}>
          {words}
        </a>
      )}
      <span class="rt">
        {short(d) ? (
          answers.map((o) => (
            <Btn
              key={o}
              k={o === main ? "p" : ""}
              i={answerIcon(o, o === main)}
              load={busy === o}
              off={!!busy && busy !== o}
              on={() => void say(o)}
            >
              {option(label(o)).label}
            </Btn>
          ))
        ) : whole && worded(d) ? null : onOpen ? (
          <button type="button" class="btn" aria-expanded={open} onClick={onOpen}>
            <I n={open ? "x" : "list"} z={16} />
            {open ? "Close" : d.options.length > 1 && !d.free ? `See the ${d.options.length} options` : "Answer"}
          </button>
        ) : (
          <a class="btn" href={href}>
            <I n="list" z={16} />
            {d.options.length > 1 && !d.free ? `See the ${d.options.length} options` : "Answer"}
          </a>
        )}
      </span>
    </div>
  );
}
