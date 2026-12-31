import { describe, expect, it } from "vitest";
import { aloud, keepVoice, langOf, voiceOf } from "./voice";

const v = (name: string, lang: string, kind = "compact") =>
  ({ name, lang, voiceURI: `com.apple.voice.${kind}.${lang}.${name}` }) as SpeechSynthesisVoice;

describe("read-aloud voice", () => {
  const list = [
    v("Samantha", "en-US"),
    v("Daniel", "en-GB"),
    v("Mónica", "es-ES"),
    v("Flo", "es-MX", "eloquence"),
    v("Paulina", "es-MX"),
  ];
  it("keeps the chosen voice for its language, and finds one for another", () => {
    keepVoice("Daniel");
    expect(voiceOf(list, "en")?.name).toBe("Daniel");
    expect(voiceOf(list, "es", undefined, ["en-US"])?.name).toBe("Paulina");
    expect(voiceOf(list, "es", "", ["es-ES"])?.name).toBe("Mónica");
    expect(voiceOf(list, "", "")).toBeNull();
    expect(voiceOf(list, "fr", "Gone")).toBeNull();
  });
  it("takes the better voice when one is installed", () => {
    const l = [...list, v("Jorge", "es-ES", "enhanced"), v("Angélica", "es-MX", "premium")];
    expect(voiceOf(l, "es", "", ["es-ES"])?.name).toBe("Angélica");
    expect(voiceOf([v("Paulina", "es_MX")], "es", "", [])?.name).toBe("Paulina");
  });
});

describe("the language of an answer", () => {
  it("is told by its small words, with words of another in between", () => {
    expect(langOf("Listo, ya hice el merge del pull request y el build pasó sin errores.")).toBe("es");
    expect(langOf("The build is green and the pull request is ready for you.")).toBe("en");
    expect(langOf("OK")).toBe("");
  });
});

describe("what is read aloud", () => {
  it("leaves out code, addresses and marks", () => {
    const md =
      "## Listo\n\nHice el **merge** de `main`, mira [el PR](https://x.test/1).\n\n```go\nfunc main() {}\n```\n- https://x.test/2\n- uno_dos\n\n| Voz | Peso |\n|---|---|\n| A | 2 |";
    expect(aloud(md)).toEqual(["Listo", "Hice el merge de main, mira el PR.", "uno_dos", "Voz, Peso.", "A, 2."]);
  });
  it("leaves out code that is not closed, and says nothing of only code", () => {
    expect(aloud("Mira:\n```\nx = 1\n\ny = 2")).toEqual(["Mira:"]);
    expect(aloud("```\nx\n```")).toEqual([]);
  });
});
