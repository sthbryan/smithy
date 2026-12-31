// Gone is the last page of smithy: it takes the place of the whole app while smithy removes itself, and
// says how it ended. The daemon is dead by then, so nothing here asks it anything.
import "./gate.css";
import { render } from "preact";
import { useEffect, useState } from "preact/hooks";
import { Btn } from "../kit/kit";
import { sock } from "../lib/live";
import { desktopShell } from "../lib/servers";
import { forgetHere, goneIn, type Uninstall } from "../lib/uninstall";
import { Mark } from "./mark";

type Props = { plan: Uninstall; everything: boolean; log: string };

function Gone({ plan, everything, log }: Props) {
  const [at, setAt] = useState<"going" | "gone" | "stuck">("going");
  const app = desktopShell(window as never);
  useEffect(() => {
    void goneIn().then(async (gone) => {
      if (!gone) return setAt("stuck");
      if (everything) await forgetHere();
      // Its files go right after the daemon does.
      setTimeout(() => setAt("gone"), 2500);
    });
  }, []);
  const title = {
    going: "Removing Smithy",
    gone: "Smithy is gone from this computer",
    stuck: "Smithy is still here",
  }[at];
  return (
    <main class="gate">
      <div class="gate-drag" data-tauri-drag-region />
      <div class="gate-card" role="status">
        <span class="gate-mark">
          <Mark />
        </span>
        <h1>{title}</h1>
        {at === "going" && (
          <>
            <p>It stops first, then its files go. This takes a few seconds.</p>
            <i class="spin" />
          </>
        )}
        {at === "stuck" && (
          <>
            <p>
              It could not remove itself. Why is written in <code>{log}</code>. You can also type this in a terminal:
            </p>
            <code class="gate-cmd">smithy uninstall</code>
            <Btn on={() => location.reload()}>Back to Smithy</Btn>
          </>
        )}
        {at === "gone" && (
          <>
            <p>
              {everything && !plan.home_kept
                ? "Install it again one day and it starts from zero."
                : "Your bots, chats, plans and keys are still in ~/.smithy. Install Smithy again and they are back."}
            </p>
            {plan.stays.length > 0 && <p>Still here, for you to remove:</p>}
            {plan.stays.map((s) => (
              <div class="gate-stay" key={s.what}>
                <b>{s.what}</b>
                {s.command ? <code class="gate-cmd">{s.how}</code> : <p class="gate-note">{s.how}</p>}
              </div>
            ))}
            <p class="gate-note">
              If something could not be removed, <code>{log}</code> says what and why.
            </p>
            {app ? (
              <>
                <Btn k="p" on={() => void app("quit_app").catch(() => {})}>
                  Close Smithy
                </Btn>
                <p class="gate-note">It closes by itself in a minute.</p>
              </>
            ) : (
              <p>You can close this tab.</p>
            )}
          </>
        )}
      </div>
    </main>
  );
}

// showGone takes the app off the page, with everything in it that would call the daemon.
export function showGone(p: Props) {
  sock?.close();
  const root = document.getElementById("app")!;
  render(null, root);
  render(<Gone {...p} />, root);
}
