import { expect, test } from "vitest";
import { displayPLN, groupedPLN, parsePLN, plnFormat, shortPLN } from "./amount";

test("interprets Polish PLN input in whole grosz", () => {
  expect(parsePLN("1 234,56")).toBe(123456);
  expect(parsePLN("-0.05")).toBe(-5);
  expect(parsePLN("0")).toBe(0);
  expect(parsePLN("")).toBeNull();
  expect(parsePLN("1,234")).toBeUndefined();
  expect(parsePLN("123 zł")).toBeUndefined();
  expect(parsePLN("10000000000")).toBeUndefined();
});

test("ignores spaces typed anywhere between the digits", () => {
  expect(parsePLN("1 20")).toBe(12000);
  expect(parsePLN("12 34 5,6")).toBe(1234560);
  expect(parsePLN("1\u00a020,5")).toBe(12050);
  expect(parsePLN("1 2 ,5")).toBeUndefined();
});

test("groups thousands in editable PLN text", () => {
  expect(groupedPLN(123456789)).toBe("1\u00a0234\u00a0567,89");
  expect(groupedPLN(-125000)).toBe("-1\u00a0250,00");
  expect(groupedPLN(99999)).toBe("999,99");
  expect(groupedPLN(null)).toBe("");
  expect(parsePLN(groupedPLN(123456789))).toBe(123456789);
});

test("groups thousands in displayed PLN", () => {
  expect(displayPLN(900000)).toMatch(/^9\s000,00\s+zł$/);
});

test("leaves out the grosz of whole złoty in short PLN", () => {
  expect(shortPLN(600000)).toBe("6\u00a0000 zł");
  expect(shortPLN(50050)).toBe("500,50 zł");
});

test("the number fields' format reads back whatever it shows, in whole grosz", () => {
  expect(plnFormat.show(123456789)).toBe("1\u00a0234\u00a0567,89");
  expect(plnFormat.read("1 234 567,89")).toBe(123456789);
  for (const amount of [0, 5, -125000, 999_999_999_999]) expect(plnFormat.read(plnFormat.show(amount))).toBe(amount);
  expect(plnFormat.read(" ")).toBeNull();
  expect(plnFormat.read("1,234")).toBeUndefined();
  expect(plnFormat.read("10 000 000 000")).toBeUndefined();
});
