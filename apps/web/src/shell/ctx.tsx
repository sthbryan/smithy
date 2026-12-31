// The menu of a right click on a bot or a session: what you can do with it without going in.
import { useLayoutEffect, useRef, useState } from "preact/hooks";
import { type Icon, Options, Pop } from "../kit/kit";
import { botTitle } from "../kit/faces";
import { roam } from "../kit/ui";
import { editBot, newTopic, useBots, useBotsNow } from "../lib/bots";
import type { At } from "../lib/ctx";
import { editGroup } from "../lib/group";
import { stopSession, useLive } from "../lib/live";
import { fails } from "../lib/notify";
import { useMain } from "../lib/prefs";
import { archive, archiveBot, leadBot, muteBot, pauseBot } from "../lib/putaway";
import { botHref } from "./dock";

type M = [Icon, string, () => void, boolean?];
const go = (to: string) => () => void (location.hash = to);

export default function Ctx({ at, close }: { at: At; close: () => void }) {
  const { store } = useLive();
  const { list } = useBots();
  const b = useBotsNow().find((x) => x.name === at.bot);
  const main = useMain();
  const [open, setOpen] = useState(true);
  const ref = useRef<HTMLSpanElement>(null);
  const from = useRef<HTMLElement | null>(null);
  useLayoutEffect(() => {
    from.current = document.activeElement as HTMLElement | null;
    ref.current?.focus({ preventScroll: true });
  }, []);
  const shut = () => {
    if (ref.current?.contains(document.activeElement)) from.current?.focus({ preventScroll: true });
    setOpen(false);
    setTimeout(close, 180);
  };
  const s = at.id ? store.sessions[at.id] : undefined;
  const of: M[] = [];
  if (s) of.push(["chat", "Open", go("#/s/" + encodeURIComponent(s.id))]);
  else if (b) of.push(["chat", "Open", go(botHref(b))]);
  if (b) of.push(["plus", "New topic", go("#" + newTopic(b.name))]);
  if (s?.status === "working") of.push(["stop", "Stop", () => void stopSession(s.id).catch(fails("Could not stop"))]);
  if (s?.bots) of.push(["edit", "Name and bots", go(editGroup(s.id))]);
  if (b && list?.editable) of.push(["edit", "Edit", go(editBot(b.name))]);
  if (b?.routines.length) {
    const on = b.routines.some((r) => r.enabled);
    of.push([on ? "pause" : "play", on ? "Pause its routines" : "Resume its routines", () => pauseBot(b)]);
  }
  if (b && list?.editable) of.push(["bell", b.muted ? "Unmute" : "Mute", () => void muteBot(b)]);
  if (b && list?.editable && b.name !== main) of.push(["home", "Make it the main bot", () => leadBot(b)]);
  if (s)
    of.push([
      s.archived ? "undo" : "archive",
      s.archived ? "Bring it back" : s.bot ? "Archive this conversation" : "Archive",
      () => archive(s, !s.archived),
    ]);
  // One that comes with Smithy has nothing to put away, only what you changed in it.
  if (b && list?.editable && !b.shipped) of.push(["archive", `Archive ${botTitle(b.name)}`, () => archiveBot(b)]);
  return (
    <span
      class="an ctx"
      ref={ref}
      tabIndex={-1}
      style={{ left: at.x + "px", top: at.y + "px" }}
      onKeyDown={(e) => roam(e, () => {})}
    >
      <Pop open={open} close={shut} at="start" w={250} cls="menu" menu>
        <Options of={of} pick={shut} />
      </Pop>
    </span>
  );
}
