// The last step before something goes for good: its name, to write again or to copy with a press.
import { useEffect, useState } from "preact/hooks";
import { I } from "../kit/kit";
import { notifyError } from "../lib/notify";
import "./typeword.css";

/** typed reports whether what was written is the word. */
export const typed = (v: string, word: string) => v.trim().toLowerCase() === word.toLowerCase();

export function TypeWord({ word, v, set, end }: { word: string; v: string; set: (v: string) => void; end: string }) {
  const [done, setDone] = useState(false);
  useEffect(() => {
    if (!done) return;
    const t = setTimeout(() => setDone(false), 1600);
    return () => clearTimeout(t);
  }, [done]);
  const copy = () =>
    void (navigator.clipboard?.writeText(word) ?? Promise.reject(new Error("No clipboard here"))).then(
      () => setDone(true),
      (e) => notifyError("Could not copy", e),
    );
  return (
    <div class="typeword">
      <p>
        Type{" "}
        <button
          type="button"
          class={typed(v, word) ? "ok" : ""}
          aria-label={"Copy " + word}
          title="Copy"
          onClick={copy}
        >
          {word}
          <I n={done ? "check" : "copy"} z={13} />
        </button>{" "}
        {end}
      </p>
      <input
        class="inp"
        aria-label={`Type ${word} ${end}`}
        value={v}
        autocomplete="off"
        autoCapitalize="none"
        spellcheck={false}
        onInput={(e) => set(e.currentTarget.value)}
      />
    </div>
  );
}
