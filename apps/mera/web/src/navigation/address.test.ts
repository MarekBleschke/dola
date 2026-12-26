import { describe, expect, it } from "vitest";
import { monthAddress, monthIn, screenIn, withMonth, withScreen } from "./address";

describe("the address names the screen and the month", () => {
  it.each([
    ["", "budget"],
    ["?widok=budzet", "budget"],
    // A screen Mera used to have is as unknown as any other name.
    ["?widok=fwd", "budget"],
    ["?widok=salda", "snapshot"],
    ["?miesiac=2026-03&widok=fwn", "fwn"],
    ["?widok=oplaty", "oplaty"],
  ])("%s opens %s", (search, screen) => {
    expect(screenIn(search)).toBe(screen);
  });

  it.each([
    ["?miesiac=2026-03", "2026-03"],
    ["?miesiac=9999-12&widok=salda", "9999-12"],
    ["", undefined],
    ["?miesiac=2026-13", undefined],
    ["?miesiac=0000-01", undefined],
    ["?miesiac=2026-3", undefined],
  ])("%s selects the month %s", (search, month) => {
    expect(monthIn(search)).toBe(month);
  });
});

describe("an address to another screen", () => {
  it("keeps the month", () => {
    expect(withScreen("?miesiac=2026-03", "snapshot")).toBe("/?miesiac=2026-03&widok=salda");
    expect(withScreen("?miesiac=2026-03&widok=salda", "oplaty")).toBe("/?miesiac=2026-03&widok=oplaty");
  });

  it("is the bare one for Budżet, the first screen", () => {
    expect(withScreen("?miesiac=2026-03&widok=salda", "budget")).toBe("/?miesiac=2026-03");
    expect(withScreen("?widok=oplaty", "budget")).toBe("/");
  });
});

it("an address to another month keeps the screen", () => {
  expect(withMonth("?widok=fwn", "2027-03")).toBe("/?widok=fwn&miesiac=2027-03");
  expect(withMonth("?miesiac=2026-03", "2027-03")).toBe("/?miesiac=2027-03");
});

it("an address names a screen and a month", () => {
  expect(monthAddress("snapshot", "2027-03")).toBe("/?widok=salda&miesiac=2027-03");
  expect(monthAddress("budget", "2027-03")).toBe("/?miesiac=2027-03");
});
