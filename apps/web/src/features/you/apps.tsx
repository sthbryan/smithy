// The chat apps step: the ones smithy can answer in, each opening the same form as Settings, Channels.
import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { Badge, Brand, Btn, I, Row } from "../../kit/kit";
import { loadChannels } from "../../lib/actions";
import type { ChannelList } from "../../lib/api.gen";
import { change, formOf } from "../../lib/channels";

const ChannelDialog = lazy(() =>
  import("../../screens/settings/channelform").then((m) => ({ default: m.ChannelDialog })),
);

export function useApps() {
  const [list, setList] = useState<ChannelList | null>(null);
  const [err, setErr] = useState("");
  const [restart, setRestart] = useState(false);
  const load = () =>
    loadChannels().then(
      (l) => (setList(l), setErr(""), l),
      (e) => (setErr(String(e?.message ?? e)), null),
    );
  useEffect(() => void load(), []);
  return { list, setList, err, restart, setRestart, load, connected: !!list?.channels.length };
}

export function Apps({ a, where }: { a: ReturnType<typeof useApps>; where: string }) {
  const [app, setApp] = useState("");
  const { list } = a;
  return (
    <>
      <section data-step class="wel-list" aria-label="Chat apps">
        {a.err && (
          <p class="wel-err in" role="alert">
            Could not read the chat apps: {a.err}
          </p>
        )}
        {list?.apps.map((x) => {
          const on = list.channels.filter((c) => c.app === x.name);
          return (
            <Row
              key={x.name}
              lead={<span class="ic">{x.name === "slack" ? <I n="hash" /> : <Brand n={x.name} />}</span>}
              t={x.label}
              d={on.length ? on.map((c) => c.name).join(", ") : "Not connected"}
              right={
                <>
                  {!!on.length && <Badge k="ok">Connected</Badge>}
                  {list.editable && (
                    <Btn label={"Connect " + x.label} on={() => setApp(x.name)}>
                      {on.length ? "Add another" : "Connect"}
                    </Btn>
                  )}
                </>
              }
            />
          );
        })}
      </section>
      {list && !list.editable && (
        <p class="wel-note" data-step>
          Only {where} itself can connect a chat app. Open smithy there, then Settings, Channels.
        </p>
      )}
      {a.restart && (
        <p class="wel-note" role="status">
          Saved. It starts to answer when smithy restarts.
        </p>
      )}
      {list && app && (
        <Suspense fallback={null}>
          <ChannelDialog
            list={list}
            start={{ ...change(list, formOf(list, null), { app }), name: list.apps.find((x) => x.name === app)!.label }}
            onList={a.setList}
            onReload={a.load}
            onClose={() => setApp("")}
            onSaved={(s) => (a.setList(s.list), a.setRestart(s.restart), setApp(""))}
          />
        </Suspense>
      )}
    </>
  );
}
