// The first bot of a new install: its name, and a face that follows the name until you like one.
import { useState } from "preact/hooks";
import { Btn } from "../../kit/kit";
import { faceText, isSmith, parse, type Parts, pick, botTitle } from "../../kit/faces";
import { botName, forgetBot, NAMES, removeBotFile, saveBotFile, setBots, useBots } from "../../lib/bots";
import { setHead } from "../../lib/botfile";
import { setPref, useMain } from "../../lib/prefs";

/** useFirstBot is the step's state. who is the bot that speaks, "" while there is none. */
export function useFirstBot(asked: boolean) {
  const { list, error } = useBots();
  const main = useMain();
  const [typed, setTyped] = useState(() => NAMES[Math.floor(Math.random() * NAMES.length)]);
  const [roll, setRoll] = useState(0);
  const [mine, setMine] = useState<Parts | null>(null);
  const [made, setMade] = useState("");
  const [passed, setPassed] = useState(!asked);
  const name = botName(typed);
  const like = list?.starts?.[0]; // what comes with smithy: what it knows how to do, and the face of who skips this
  const face = mine ?? pick(name || "new bot");
  return {
    typed,
    setTyped,
    name,
    face,
    error,
    can: !!name && !!like,
    who: made || (passed ? main : ""),
    /** made is that name kept as a bot; roll counts the faces tried. */
    made,
    roll,
    /** The face to draw before the list has that bot. */
    parts: made ? face : passed && asked && like?.face ? parse(like.face, main) : undefined,
    another: () => {
      setMine(pick((name || "new bot") + (roll + 1)));
      setRoll(roll + 1);
    },
    pass: () => setPassed(true),
    save: async () => {
      if (!like) return;
      // Back here with another name: it is the same bot, so the one before goes.
      if (made && made !== name) (await removeBotFile(made), await forgetBot(made), setMade(""));
      const was = made === name ? (list?.bots.find((b) => b.name === name)?.text ?? "") : "";
      setBots(await saveBotFile(name, { text: setHead(like.text, "face", faceText(face)), was }));
      setMade(name);
      setPref("to", name);
    },
  };
}

export function FirstBot({ b, typing }: { b: ReturnType<typeof useFirstBot>; typing: () => void }) {
  return (
    <>
      <input
        class="inp big"
        data-step
        aria-label="Its name"
        aria-describedby="wel-called"
        placeholder="Its name"
        autocomplete="off"
        autocapitalize="none"
        spellcheck={false}
        enterkeyhint="next"
        maxLength={40}
        value={b.typed}
        onInput={(e) => (b.setTyped(e.currentTarget.value), typing())}
      />
      <p class="wel-called" id="wel-called" role="status">
        {isSmith(b.face)
          ? "You found the smith of the house"
          : b.name && b.name !== b.typed.trim()
            ? `It will be called ${botTitle(b.name)}`
            : b.typed.trim() && !b.name
              ? "A name takes letters from a to z and digits"
              : ""}
      </p>
      <div data-step>
        <Btn i="turn" on={b.another}>
          Another face
        </Btn>
      </div>
      {b.error && (
        <p class="wel-err" role="alert">
          Could not read the bots: {b.error}
        </p>
      )}
    </>
  );
}
