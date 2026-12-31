import { describe, expect, it } from "vitest";
import { appCSP } from "../../vite.config";
import { artifactAt, artifactHref, ownArtifact, pageUrl, reachable } from "./artifacts";

const id = "abcdefghijklmnopqrstuvwx23";

describe("artifacts", () => {
  it("reads the artifact an address opens", () => {
    expect(artifactAt(artifactHref(id))).toBe(id);
    expect(artifactAt("/artifacts")).toBe("");
    expect(artifactAt("/artifacts/../v1")).toBe("");
    expect(artifactAt("/plans/" + id)).toBe("");
  });
  it("opens the page where this browser reaches the daemon", () => {
    expect(pageUrl({ path: `/a/${id}/` }, "https://box.ts.net")).toBe(`https://box.ts.net/a/${id}/`);
    expect(reachable(`http://127.0.0.1:4100/a/${id}/`, "https://box.ts.net")).toBe(`https://box.ts.net/a/${id}/`);
  });
  it("knows a link to a page of its own, to open it here", () => {
    expect(ownArtifact(`http://127.0.0.1:4100/a/${id}/`)).toBe(id);
    expect(ownArtifact(`http://127.0.0.1:4100/a/${id}`)).toBe(id);
    for (const u of [`http://127.0.0.1:4100/a/${id}/data.csv`, `http://evil.dev/a/${id}/`, "http://127.0.0.1:4100/"])
      expect(ownArtifact(u)).toBe("");
  });
  it("the desktop's page may frame the same daemons it talks to", () => {
    expect(appCSP()).toContain("; frame-src https: http://localhost:* http://127.0.0.1:*;");
    expect(appCSP("https://box.ts.net")).toContain(
      "; connect-src 'self' https://box.ts.net wss://box.ts.net; frame-src https://box.ts.net;",
    );
  });
  it("leaves every other link as written", () => {
    for (const u of ["http://127.0.0.1:4100/", `http://evil.dev/a/${id}/`, "http://127.0.0.1:3000/a/b/"])
      expect(reachable(u, "https://box.ts.net")).toBe(u);
  });
});
