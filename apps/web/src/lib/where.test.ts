import { describe, expect, it } from "vitest";
import { HERE, placeOf } from "./where";

describe("where smithy runs", () => {
  it("is this computer only when it is", () => {
    expect(placeOf({ server: "", host: "127.0.0.1" })).toBe(HERE);
    expect(placeOf({ server: "", host: "localhost" })).toBe(HERE);
    expect(placeOf({ server: "", host: "127.0.0.1", container: true })).toBe("smithy's container");
    expect(placeOf({ server: "office", host: "127.0.0.1" })).toBe("office");
    expect(placeOf({ server: "", host: "mini.tail1234.ts.net" })).toBe("mini");
    expect(placeOf({ server: "", host: "192.168.1.20" })).toBe("192.168.1.20");
  });
});
