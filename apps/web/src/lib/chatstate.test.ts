import { describe, expect, it } from "vitest";
import {
  addNote,
  beside,
  clearNotes,
  closeBeside,
  closePage,
  draftOf,
  dropNote,
  isLater,
  notesOf,
  openPage,
  pageOf,
  pageShown,
  setDraft,
  setLater,
  showBeside,
  toggleBeside,
  wants,
  writeIn,
} from "./chatstate";

const memory = () => {
  const m = new Map<string, string>();
  return {
    m,
    getItem: (k: string) => m.get(k) ?? null,
    setItem: (k: string, v: string) => void m.set(k, v),
    removeItem: (k: string) => void m.delete(k),
  };
};

describe("unsent text", () => {
  it("belongs to its session and never shows in another", () => {
    const s = memory();
    setDraft("a", { text: "hello" }, s);
    setDraft("a", { imgs: ["/x.png"] }, s);
    expect(draftOf("a", s)).toEqual({ text: "hello", imgs: ["/x.png"] });
    expect(draftOf("b", s)).toEqual({ text: "", imgs: [] });
  });
  it("is kept for a reload and forgotten once empty", () => {
    const s = memory();
    setDraft("c", { text: "kept" }, s);
    expect(JSON.parse(s.m.get("smithy.draft.c")!).text).toBe("kept");
    setDraft("c", { text: "" }, s);
    expect(s.m.size).toBe(0);
  });
  it("starts empty when what was kept cannot be read", () => {
    const s = memory();
    s.setItem("smithy.draft.d", "{");
    expect(draftOf("d", s)).toEqual({ text: "", imgs: [] });
  });
});

describe("a chat you asked to write in", () => {
  it("has the text, and its box takes the focus once", () => {
    writeIn("w", "About the page: ");
    expect(draftOf("w").text).toBe("About the page: ");
    expect(wants("home")).toBe(false);
    expect(wants("w")).toBe(true);
    expect(wants("w")).toBe(false);
  });
});

describe("notes and questions left for later", () => {
  it("are kept by session and by question", () => {
    const c = { path: "a.ts", line: 3, text: "why" };
    addNote("a", c);
    expect([notesOf("a"), notesOf("b")]).toEqual([[c], []]);
    dropNote("a", c);
    expect(notesOf("a")).toEqual([]);
    addNote("a", c);
    clearNotes("a");
    expect(notesOf("a")).toEqual([]);
    setLater("q1", true);
    expect([isLater("q1"), isLater("q2")]).toEqual([true, false]);
    setLater("q1", false);
    expect(isLater("q1")).toBe(false);
  });
});

describe("what is open beside the chat", () => {
  it("opens on a tab, from closed too, and keeps the tab", () => {
    closeBeside();
    showBeside("Links");
    expect(beside).toMatchObject({ open: true, tab: "Links" });
    toggleBeside();
    expect(beside.open).toBe(false);
    toggleBeside();
    expect(beside).toMatchObject({ open: true, tab: "Links" });
  });
  it("over two chats it closes without closing it for one", () => {
    showBeside();
    toggleBeside(true);
    expect(beside).toMatchObject({ open: true, over: false });
  });
  it("shows the page of each chat, until you close it", () => {
    closeBeside();
    openPage("a", "http://localhost:5173/");
    expect(beside).toMatchObject({ open: true, tab: "Page" });
    expect([pageShown("a"), pageShown("b")]).toEqual([true, false]);
    showBeside("Links");
    expect([pageShown("a"), pageOf("a")]).toEqual([false, "http://localhost:5173/"]);
    closePage("a");
    expect(pageOf("a")).toBe("");
  });
});
