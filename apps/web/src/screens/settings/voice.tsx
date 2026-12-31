// Voice: talking instead of typing, here and in other apps, and what reads the answers.
import type { Settings } from "../../lib/actions";
import { partsOf } from "../../lib/settingsnav";
import { ConfigBoxes, type Ctx } from "./config";
import VoiceInput from "./voiceinput";

export default function Voice({ st, ctx }: { st: Settings; ctx: Ctx }) {
  return (
    <>
      <VoiceInput />
      <ConfigBoxes parts={partsOf("voice", st.settings)} ctx={ctx} />
    </>
  );
}
