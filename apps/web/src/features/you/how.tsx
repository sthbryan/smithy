// How smithy works, in four pictures made of the same pieces the app has.
import type { ComponentChildren } from "preact";
import { I } from "../../kit/kit";

const HOW: [string, string, ComponentChildren][] = [
  ["You ask", "In your own words, like to a person.", <q>Make the photos load faster</q>],
  [
    "An agent works",
    "It reads and changes your project.",
    <span class="how-run">
      <I n="terminal" z={16} />
      Working
      <i />
    </span>,
  ],
  [
    "You see the result",
    "What changed, and what was checked.",
    <span class="how-diff">
      <b class="add">+24</b>
      <b class="del">−6</b>
      <span class="how-ok">
        <I n="check" z={14} />
        Tests
      </span>
    </span>,
  ],
  [
    "You decide",
    "Keep it, or ask for something else.",
    <span class="how-ans">
      <b>Keep it</b>
      <b>Not yet</b>
    </span>,
  ],
];

export const How = () => (
  <ol class="how" data-step data-in="3" aria-label="How it works">
    {HOW.map(([t, d, pic]) => (
      <li key={t}>
        <span class="how-pic" aria-hidden="true">
          {pic}
        </span>
        <span class="tx">
          <b>{t}</b>
          <span class="d">{d}</span>
        </span>
      </li>
    ))}
  </ol>
);
