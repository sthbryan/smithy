// What is done with a bot or a session from more than one place: its page, a list and the menu of a right click.
import { botTitle } from "../kit/faces";
import { loadSettings, setSetting, unsetSetting } from "./actions";
import type { BotInfo, BotStart } from "./api.gen";
import { botAt, botPath, reloadBots, removeBotFile, saveBotFile, setBots } from "./bots";
import { archiveSession, live } from "./live";
import { fails, notify, notifyUndo, tell } from "./notify";
import { setPref } from "./prefs";
import { route } from "./router";
import type { Sess } from "./store";
import { setSchedule } from "./workflows";

const go = (to: string) => void (location.hash = to);

export function archive(s: Sess, on: boolean, after?: () => void) {
  const name = s.title || "The session";
  archiveSession(s.id, on).then(
    () => {
      const v = route(location.hash);
      if (on && v.name === "session" && v.id === s.id) go("#/new");
      after?.();
      tell({
        k: "ok",
        icon: "archive",
        t: on ? `${name} archived` : `${name} restored`,
        act: [
          "Undo",
          () => void archiveSession(s.id, !on).then(after, fails(on ? "Could not restore" : "Could not archive")),
        ],
      });
    },
    fails(on ? "Could not archive" : "Could not restore"),
  );
}

const running = (b: BotInfo) => b.routines.filter((r) => r.enabled);
const turn = (l: { name: string }[], on: boolean) => Promise.all(l.map((r) => setSchedule(r.name, on)));

/** pauseBot stops the routines of a bot, or starts them again when none runs. */
export function pauseBot(b: BotInfo) {
  const on = running(b);
  const l = on.length ? on : b.routines;
  void turn(l, !on.length).then(() => {
    void reloadBots();
    if (on.length)
      void notifyUndo(
        `The routines of ${botTitle(b.name)} are paused`,
        () => void turn(l, true).then(reloadBots, fails("Could not change its routines")),
      );
    else void notify(`The routines of ${botTitle(b.name)} are on again`);
  }, fails("Could not change its routines"));
}

/** muteBot keeps what a bot says for the inbox, or lets it tell you again. */
export async function muteBot(b: BotInfo, on = !b.muted) {
  try {
    const now = (await loadSettings()).settings.find((r) => r.key === "notify.mute")?.value ?? "";
    const l = now.split(/[\s,]+/).filter((x) => x && x !== "bot:" + b.name);
    if (on) l.push("bot:" + b.name);
    await (l.length ? setSetting("notify.mute", l.join(",")) : unsetSetting("notify.mute"));
    void reloadBots();
    if (on) void notifyUndo(`${botTitle(b.name)} is muted`, () => void muteBot(b, false));
    else void notify(`${botTitle(b.name)} tells you again`);
  } catch (e) {
    fails("Could not change it")(e);
  }
}

/** leadBot makes it the main bot: the one that answers where a channel names none, and who the home writes to first. */
export const leadBot = (b: BotInfo) =>
  void setSetting("bots.main", b.name).then(
    () => (setPref("to", b.name), void reloadBots(), void notify(`${botTitle(b.name)} is your main bot`)),
    fails("Could not change the main bot"),
  );

// Whether the page open is about that bot.
function about(name: string) {
  const v = route(location.hash);
  if (v.name === "session") return live().store.sessions[v.id]?.bot === name;
  return botAt(location.hash) === name || location.hash.startsWith("#/newbot/" + encodeURIComponent(name));
}

/** archiveBot takes a bot away, with its routines paused. One that comes with Smithy is as it came instead. */
export function archiveBot(b: BotInfo) {
  const on = running(b);
  const name = botTitle(b.name);
  void removeBotFile(b.name).then(
    async (l) => {
      const left = l.bots.find((x) => x.name === b.name);
      if (about(b.name)) go("#" + botPath(left?.name));
      setBots(l);
      if (!left) await turn(on, false).catch(fails("Its routines still run"));
      void notifyUndo(
        left ? `${name} is as it came` : `${name} archived`,
        () =>
          void saveBotFile(b.name, { text: b.text, was: left?.text ?? "" })
            .then(() => (left ? undefined : turn(on, true)))
            .then(reloadBots, fails("Could not bring it back")),
      );
    },
    fails(b.shipped ? "Could not reset it" : "Could not archive it"),
  );
}

/** wakeBot brings an archived bot back. Its routines wait for you to start them. */
export const wakeBot = (b: BotStart) =>
  void saveBotFile(b.name, { text: b.text, was: "" }).then((l) => {
    setBots(l);
    const off = l.bots.find((x) => x.name === b.name)?.routines.some((r) => !r.enabled);
    tell({
      k: "ok",
      bot: b.name,
      tile: b.name,
      t: `${botTitle(b.name)} is back`,
      d: off ? "Its routines are paused" : undefined,
    });
  }, fails("Could not bring it back"));
