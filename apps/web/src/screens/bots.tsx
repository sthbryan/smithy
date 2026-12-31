// Every bot (#/bots), and the page that starts a conversation with one. #/bots/<name> opens the last
// conversation you had with it here, or the start of the first; #/bots/<name>/new always starts another.
import { useEffect, useState } from "preact/hooks";
import { navigate, useHashLocation } from "wouter-preact/use-hash-location";
import BotAbout from "../components/botabout";
import { Loading } from "../components/loading";
import { Composer } from "../features/chat/composer";
import { BotRun } from "../features/chat/modelmenu";
import { useProject } from "../features/chat/projectpick";
import { TypeWord, typed } from "../components/typeword";
import {
  Badge,
  Box,
  Btn,
  Dialog,
  Empty,
  Face,
  Faces,
  Grp,
  I,
  type Icon,
  Page,
  Row,
  Search,
  Seg,
  Who,
} from "../kit/kit";
import {
  botAt,
  botChat,
  type BotNow,
  botPath,
  botWakes,
  editBot,
  forgetBot,
  newsOf,
  newTopic,
  picked,
  reloadBots,
  setBots,
  talkPlace,
  talkTitle,
  useBots,
  useBotsNow,
} from "../lib/bots";
import { APP } from "../lib/channels";
import { groups, MIN, newGroup, who } from "../lib/group";
import { unreadBy } from "../lib/inbox";
import { lastSaid } from "../lib/home";
import { startSession, useLive } from "../lib/live";
import { useNews } from "../lib/news";
import type { BotStart } from "../lib/api.gen";
import { fails, notifyError } from "../lib/notify";
import { wakeBot } from "../lib/putaway";
import { useMain } from "../lib/prefs";
import { href } from "../lib/router";
import { ageShort } from "../lib/sesslist";
import type { Sess } from "../lib/store";
import { look } from "../shell/list";
import "./bots.css";
import { botTitle, parse, pick } from "../kit/faces";

const talk = (id: string) => href({ name: "session", id });

export default function Bots({ onAction }: { onAction: (a: string) => void }) {
  const l = useLive();
  const loc = useHashLocation()[0];
  const name = botAt(loc);
  const { list, error } = useBots();
  const bots = useBotsNow();
  const unread = unreadBy(useNews());
  const bot = bots.find((b) => b.name === name);
  const chat = loc.split("?")[0] === newTopic(name) ? undefined : botChat(bot);
  const [q, setQ] = useState("");
  useEffect(() => {
    if (chat) navigate(talk(chat.id).slice(1), { replace: true });
  }, [chat?.id]);
  // The address the list had for a new bot before the page for it.
  const old = loc.endsWith("?new");
  useEffect(() => {
    if (old) navigate("/newbot", { replace: true });
  }, [old]);
  if (chat || old || (name && !bot && (!l.synced || (!list && !error)))) return <Loading label="Opening it" />;
  if (bot) return <Start b={bot} key={bot.name} edit={!!list?.editable} onAction={onAction} />;
  if (name && !error)
    return (
      <Page t="Bots" up="#/bots">
        <Empty
          i="bot"
          t={`There is no bot ${botTitle(name)}`}
          d="It may be archived or deleted. Its conversations stay in Sessions."
        >
          <a class="btn" href="#/bots">
            See all of them
          </a>
        </Empty>
      </Page>
    );
  const text = q.trim().toLowerCase();
  const shown = text ? bots.filter((b) => (b.name + " " + b.about).toLowerCase().includes(text)) : bots;
  const rooms = groups(l.store).filter((g) => !text || (g.title + " " + who(g)).toLowerCase().includes(text));
  return (
    <Page
      t="Bots"
      tools={
        <>
          {bots.length > 3 && <Search v={q} set={setQ} label="Search bots" />}
          {bots.length >= MIN && (
            <a class="btn" href={newGroup()}>
              <I n="users" z={16} />
              New group
            </a>
          )}
          {list?.editable && (
            <a class="btn p" href={editBot()}>
              <I n="plus" z={16} />
              New bot
            </a>
          )}
        </>
      }
    >
      {error ? (
        <Empty i="warn" t="Could not read the bots" d={error}>
          <Btn i="turn" on={() => void reloadBots()}>
            Try again
          </Btn>
        </Empty>
      ) : !list ? (
        <Loading page={false} label="Reading the bots" />
      ) : shown.length + rooms.length ? (
        <div class="cast bots-cast">
          {rooms.map((g) => (
            <Room g={g} news={unread[g.id] ?? 0} key={g.id} />
          ))}
          {shown.map((b) => (
            <Card b={b} news={newsOf(b, unread).n} key={b.name} />
          ))}
        </div>
      ) : !bots.length ? (
        <Empty i="bot" t="No bot yet" d="A bot is who you write to. It answers you and gives the work to your agents.">
          {list.editable && (
            <a class="btn p" href={editBot()}>
              Make your first bot
            </a>
          )}
        </Empty>
      ) : (
        <Empty i="search" t={`No bot matches “${q.trim()}”`}>
          <Btn on={() => setQ("")}>Show all</Btn>
        </Empty>
      )}
      {!text && list?.editable && !!list.archived?.length && <Archived of={list.archived} />}
    </Page>
  );
}

// The bots you put away: their instructions are kept until you delete them here.
function Archived({ of }: { of: BotStart[] }) {
  const [b, setB] = useState<BotStart>();
  const [sure, setSure] = useState(false);
  const [word, setWord] = useState("");
  const drop = () => {
    if (!b || !typed(word, b.name)) return;
    setSure(false);
    void forgetBot(b.name).then(setBots, fails("Could not delete it"));
  };
  const name = botTitle(b?.name);
  return (
    <Grp t="Archived">
      {of.map((x) => (
        <Row
          key={x.name}
          lead={<Face n="" parts={x.face ? parse(x.face, x.name) : pick(x.name)} z={36} mood="off" />}
          t={botTitle(x.name)}
          d={x.about}
          right={
            <>
              <Btn s i="undo" on={() => wakeBot(x)}>
                Bring back
              </Btn>
              <Btn
                s
                k="g"
                i="trash"
                label={"Delete " + botTitle(x.name)}
                on={() => (setB(x), setWord(""), setSure(true))}
              />
            </>
          }
        />
      ))}
      <Dialog
        open={sure}
        close={() => setSure(false)}
        t={`Delete ${name}?`}
        foot={
          <>
            <Btn k="g" on={() => setSure(false)}>
              Keep it
            </Btn>
            <Btn k="d" i="trash" off={!b || !typed(word, b.name)} on={drop}>
              Delete
            </Btn>
          </>
        }
      >
        <form class="bots-drop" onSubmit={(e) => (e.preventDefault(), drop())}>
          <p>
            This deletes its instructions, its face and what else you set in it. Its conversations stay in Sessions.
          </p>
          {b && <TypeWord word={b.name} v={word} set={setWord} end="to confirm" />}
        </form>
      </Dialog>
    </Grp>
  );
}

const STATE: Record<string, ["wait" | "ember" | "fail", string]> = {
  needs_you: ["wait", "needs you"],
  working: ["ember", "working"],
  off: ["fail", "off"],
};

const Room = ({ g, news }: { g: Sess; news: number }) => {
  const st = STATE[g.status];
  return (
    <button type="button" data-tile={g.id} onClick={() => navigate(talk(g.id).slice(1))}>
      <Faces l={g.bots ?? []} z={76} mood={g.status === "working" ? "busy" : ""} />
      <b>
        {g.title}
        {st ? <Badge k={st[0]}>{st[1]}</Badge> : news > 0 && <Badge>{news} new</Badge>}
      </b>
      <span class="bots-about">{who(g)}</span>
    </button>
  );
};

function Card({ b, news }: { b: BotNow; news: number }) {
  const wakes = botWakes(b);
  const on = b.channels.filter((c) => !c.error);
  const st = STATE[b.state];
  return (
    <button type="button" data-tile={b.name} onClick={() => navigate(botPath(b.name))}>
      <Face n={b.name} z={76} mood={b.state === "working" ? "busy" : b.state === "off" ? "off" : ""} />
      <b>
        {botTitle(b.name)}
        {st ? <Badge k={st[0]}>{st[1]}</Badge> : news > 0 && <Badge>{news} new</Badge>}
      </b>
      <span class="bots-about">{b.error || b.about}</span>
      {(on.length > 0 || wakes) && (
        <span class="bots-facts">
          {on.map((c) => (
            <span key={c.app + c.name} title={(APP[c.app] ?? c.app) + ", " + c.name}>
              <I n="hash" z={13} />
              <span class="cut">{c.name}</span>
            </span>
          ))}
          {wakes && (
            <span title={"Works by itself: " + wakes}>
              <I n="clock" z={13} />
              <span>{wakes}</span>
            </span>
          )}
        </span>
      )}
    </button>
  );
}

// The main bot is the one that does all of smithy, so it is where to ask for these.
const MAIN: [Icon, string][] = [
  ["info", "What can you do here?"],
  ["bot", "Make a bot that reviews my pull requests"],
  ["clock", "Every weekday at nine, tell me what merged"],
];
const FEW = 4;
// The last conversations with it, to go back to one.
const LAST = 3;
// The composer takes a draft when it changes: the same one again has to differ.
const again = (d: string | undefined, t: string) => (d === t ? t + " " : t);

function Start({ b, edit, onAction }: { b: BotNow; edit: boolean; onAction: (a: string) => void }) {
  const l = useLive();
  const main = b.name === useMain();
  const project = useProject(l.host);
  const [tab, setTab] = useState("Talk");
  const [busy, setBusy] = useState(false);
  const [draft, setDraft] = useState<string>();
  const [runs, setRuns] = useState(false); // its menu is open
  const can = !!project.dir && b.state !== "off";
  const say = async (message: string) => {
    const s = await startSession({ bot: b.name, ...picked[b.name], dir: project.dir, message });
    delete picked[b.name];
    navigate(talk(s.id).slice(1));
    return "";
  };
  // What it is for already: what its routines ask of it, then its skills, else what it says of itself.
  const asked = b.routines
    .map((r) => r.task?.prompt.trim() ?? "")
    .filter((t) => t && t.length <= 90 && !t.includes("\n"));
  const asks: [Icon, string][] = main
    ? MAIN
    : [
        ["info", `What do you do, ${botTitle(b.name)}?`],
        ...[...new Set(asked)].slice(0, 2).map((t): [Icon, string] => ["clock", t]),
      ];
  const tell = (t: string) => {
    if (busy || !can) return;
    setBusy(true);
    say(t).catch((e) => (setBusy(false), notifyError("Could not start it", e)));
  };
  return (
    <Page
      t={botTitle(b.name)}
      up="#/bots"
      tools={
        <>
          <Seg v={tab} of={["Talk", "About"]} set={setTab} />
          {edit && (
            <a class="btn bots-edit" href={editBot(b.name)} aria-label={"Edit " + botTitle(b.name)}>
              <I n="edit" z={16} />
              <span>Edit</span>
            </a>
          )}
        </>
      }
    >
      {tab === "About" ? (
        <div class="bots-info">
          <BotAbout b={b} />
        </div>
      ) : (
        <div class="bots-start">
          <div class="hello">
            <Face n={b.name} z={104} cls="in" mood={b.state === "working" ? "busy" : b.state === "off" ? "off" : ""} />
            <p class="bots-does">{b.about || "It answers what you write to it."}</p>
            {b.error && (
              <p class="bots-off" role="alert">
                It is off: {b.error}
              </p>
            )}
            {b.talks.length > 0 && (
              <Box
                t="Conversations"
                r={
                  b.talks.length > LAST && (
                    <button type="button" class="btn g" onClick={() => setTab("About")}>
                      See all {b.talks.length}
                    </button>
                  )
                }
              >
                {b.talks.slice(0, LAST).map((s) => (
                  <Row
                    key={s.id}
                    lead={<Who bot={b.name} z={30} state={look(s)} />}
                    t={talkTitle(s) || "New session"}
                    d={talkPlace(s, b) + (lastSaid(l.store, s) && " · " + lastSaid(l.store, s))}
                    href={talk(s.id)}
                    right={<span class="t3">{ageShort(s.active || s.updated)}</span>}
                  />
                ))}
              </Box>
            )}
            <div>
              {asks.map(([i, t]) => (
                <button type="button" key={t} disabled={!can || busy} onClick={() => tell(t)}>
                  <I n={i} z={17} />
                  {t}
                </button>
              ))}
              {!main && !b.routines.length && (
                <button
                  type="button"
                  disabled={!!b.error}
                  onClick={() => (location.hash = "#/automations?bot=" + b.name)}
                >
                  <I n="clock" z={17} />
                  Give it something to do by itself
                </button>
              )}
              {(b.skills ?? []).slice(0, FEW - asks.length).map((k) => (
                <button type="button" key={k} disabled={!can} onClick={() => setDraft((d) => again(d, `/${k} `))}>
                  <I n="spark" z={17} />
                  Use {k}
                </button>
              ))}
            </div>
          </div>
          <div class="slot bots-comp">
            {project.error && (
              <p class="bots-off" role="alert">
                Could not read the projects: {project.error}
              </p>
            )}
            <Composer
              placeholder={project.none ? "Add a project first" : "Write to " + botTitle(b.name)}
              skills={l.setup?.skills ?? []}
              paths={l.setup?.paths}
              descs={l.setup?.descs}
              draft={draft}
              canSend={can}
              pills={
                <>
                  {project.pick}
                  <BotRun b={b} open={runs} setOpen={setRuns} />
                </>
              }
              onSend={say}
              onAction={onAction}
            />
          </div>
        </div>
      )}
      {project.sheet}
    </Page>
  );
}
