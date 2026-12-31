// A message from one agent to another as you read it: both by their faces, in which conversation it is, how it goes
// there and, when you open it, the whole of it.
import { Md } from "../../components/md";
import { Drop, I, Who } from "../../kit/kit";
import { flat } from "../../lib/home";
import { useLive } from "../../lib/live";
import { reply, topicOf, whoIs } from "../../lib/simple";
import type { Sess } from "../../lib/store";
import { botTitle } from "../../kit/faces";
import "./between.css";

type Side = { bot?: string; s?: Sess };
const face = ({ bot, s }: Side) =>
  bot || s ? <Who bot={bot ?? s?.bot} agent={s?.agent} z={24} /> : <I n="chat" z={16} />;
const name = ({ bot, s }: Side) => (s ? whoIs(s) : botTitle(bot)) || "another session";
const HOW = { working: "Working on it", needs_you: "Needs you", answered: "Answered", failed: "It stopped" };

/** Between is one message in the conversation s. who is the other one: a session, "parent" or a bot, and in is the
 * session it went to when who does not say it. */
export function Between(p: { way: "From" | "To"; who: string; in?: string; s: Sess; text: string; at: string }) {
  const { store } = useLive();
  const { s, way, who, text } = p;
  const x = store.sessions[p.in ?? (who === "parent" ? (s.parent ?? "") : who)];
  const other: Side = { s: x, bot: x || who === "parent" || who.startsWith("s-") ? undefined : who };
  const [a, b] = way === "To" ? [{ s }, other] : [other, { s }];
  const how = way === "To" && x ? reply(store, s, x, p.at) : "";
  // A session of no bot is called by its conversation already.
  const topic = x ? topicOf(x, text) : "";
  return (
    <Drop
      cls="btw"
      label={`${name(a)} to ${name(b)}${topic && ", in " + topic}${how && ". " + HOW[how]}`}
      sum={
        <>
          <span class="btw-f">
            {face(a)}
            <I n="fwd" z={13} />
            {face(b)}
          </span>
          <span class="tx">
            <span class="btw-t">
              <span class="cut">
                <b>{name(a)}</b> to <b>{name(b)}</b>
                {topic && <span class="t3"> in {topic}</span>}
              </span>
              {how && (
                <span class={"btw-s " + how}>
                  {how === "working" ? <span class="shim">{HOW[how]}</span> : HOW[how]}
                </span>
              )}
            </span>
            <span class="btw-p cut">{flat(text.trim().split("\n")[0])}</span>
          </span>
          <I n="chev" z={14} />
        </>
      }
    >
      <div class="btw-in">
        <Md text={text} sid={s.id} />
        {x && (
          <a class="btn g" href={"#/s/" + encodeURIComponent(x.id)}>
            <I n="chat" z={16} />
            Open conversation
          </a>
        )}
      </div>
    </Drop>
  );
}
