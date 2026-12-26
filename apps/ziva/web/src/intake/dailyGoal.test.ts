import { describe, expect, it } from "vitest";
import { changeGoalForm, copyToWeekdays, emptyGoalForm, goalComparison, goalForms, startingWay, toGoalForm, toGoalRequest, toRegularGoalRequest, macroMismatch, rangeStatus, type GoalVersion } from "./dailyGoal";

const totals = { calories: 2100, protein: 100, carbs: 150, fat: 60 };
const goal = { calories: 2000, protein: 150, carbs: 150, fat: 50 };
const remaining = { calories: -100, protein: 50, carbs: 0, fat: -10 };
const training = { calories: 2600, protein: 160, carbs: 280, fat: 60 };

// From Tuesday 1 December 2026 the same every day; from Monday the 7th by
// weekday, with training on Thursdays.
const same: GoalVersion = { start: "2026-12-01", sameEveryDay: goal };
const weekly: GoalVersion = { start: "2026-12-07", byWeekday: { monday: goal, tuesday: goal, wednesday: goal, thursday: training, friday: goal, saturday: goal, sunday: goal } };

const goalText = { calories: "2000", protein: "150", carbs: "150", fat: "50" };
const trainingText = { calories: "2600", protein: "160", carbs: "280", fat: "60" };

describe("daily goal comparison", () => {
  it("shows eaten, goal and what is left or over for each macro", () => {
    expect(goalComparison({ totals, goal, remaining })).toEqual([
      { key: "calories", label: "Calories", unit: "kcal", eaten: 2100, goal: 2000, left: 0, over: 100 },
      { key: "protein", label: "Protein", unit: "g", eaten: 100, goal: 150, left: 50, over: 0 },
      { key: "fat", label: "Fat", unit: "g", eaten: 60, goal: 50, left: 0, over: 10 },
      { key: "carbs", label: "Carbs", unit: "g", eaten: 150, goal: 150, left: 0, over: 0 },
    ]);
  });

  it("has nothing to compare before any goal", () => {
    expect(goalComparison({ totals })).toBeUndefined();
  });
});

describe("daily goal form", () => {
  it("needs all four values before it asks the server", () => {
    expect(toGoalRequest({ ...emptyGoalForm(), calories: "2000", protein: " " }))
      .toEqual({ problems: { protein: "Enter protein.", fat: "Enter fat.", carbs: "Enter carbs." } });
  });

  it("makes a request of the four typed values", () => {
    expect(toGoalRequest({ calories: "2000", protein: "150", carbs: "200.5", fat: "60" }))
      .toEqual({ body: { calories: 2000, protein: 150, carbs: 200.5, fat: 60 } });
  });

  it("starts from a goal, or blank", () => {
    expect(toGoalForm(goal)).toEqual(goalText);
    expect(toGoalForm(undefined)).toEqual(emptyGoalForm());
  });
});

describe("the way a day's goal is set", () => {
  it("is the one the day uses", () => {
    const versions = [same, weekly];
    expect(startingWay(versions, { date: "2026-12-05", oneDayGoal: false }, "2026-12-10")).toBe("sameEveryDay");
    expect(startingWay(versions, { date: "2026-12-10", oneDayGoal: false }, "2026-12-10")).toBe("byWeekday");
    expect(startingWay(versions, { date: "2026-12-10", oneDayGoal: true }, "2026-12-10")).toBe("oneDay");
  });

  it("is today's on a day before any goal, and the same every day without one", () => {
    expect(startingWay([same, weekly], { date: "2026-11-20", oneDayGoal: false }, "2026-12-10")).toBe("byWeekday");
    expect(startingWay([], { date: "2026-12-10", oneDayGoal: false }, "2026-12-10")).toBe("sameEveryDay");
  });
});

describe("what each way starts with", () => {
  it("gives every weekday the goal that is the same every day", () => {
    const forms = goalForms([same], { date: "2026-12-05", oneDayGoal: false }, "2026-12-05");
    expect(forms.sameEveryDay).toEqual(goalText);
    expect(Object.keys(forms.byWeekday)).toEqual(["monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"]);
    expect(Object.values(forms.byWeekday)).toEqual(Array(7).fill(goalText));
    expect(forms.oneDay).toEqual(goalText);
  });

  it("uses today's weekday for the same every day, and the day's own date for one day", () => {
    // Today is a Friday; the day shown is Thursday the 17th.
    const forms = goalForms([same, weekly], { date: "2026-12-17", oneDayGoal: false }, "2026-12-11");
    expect(forms.sameEveryDay).toEqual(goalText);
    expect(forms.byWeekday.thursday).toEqual(trainingText);
    expect(forms.oneDay).toEqual(trainingText);
  });

  it("starts one day from its one-day goal, and never the regular ways", () => {
    const forms = goalForms([same], { date: "2026-12-05", oneDayGoal: true, goal: training }, "2026-12-05");
    expect(forms.oneDay).toEqual(trainingText);
    expect(forms.sameEveryDay).toEqual(goalText);
  });

  it("is blank without any goal", () => {
    const forms = goalForms([], { date: "2026-12-05", oneDayGoal: false }, "2026-12-05");
    expect([forms.sameEveryDay, forms.byWeekday.sunday, forms.oneDay]).toEqual([emptyGoalForm(), emptyGoalForm(), emptyGoalForm()]);
  });
});

describe("goal by weekday", () => {
  it("gives a weekday's values to the chosen days once", () => {
    const { byWeekday } = goalForms([same], { date: "2026-12-05", oneDayGoal: false }, "2026-12-05");
    const copied = copyToWeekdays(byWeekday, trainingText, ["tuesday", "thursday"]);
    expect([copied.monday, copied.tuesday, copied.thursday, copied.friday]).toEqual([goalText, trainingText, trainingText, goalText]);
    const changed = copyToWeekdays(copied, goalText, ["tuesday"]);
    expect(changed.thursday).toEqual(trainingText);
  });

  it("names the weekday and value that is missing", () => {
    const { byWeekday } = goalForms([same], { date: "2026-12-05", oneDayGoal: false }, "2026-12-05");
    const week = copyToWeekdays(byWeekday, { ...goalText, protein: "" }, ["sunday"]);
    expect(toRegularGoalRequest("byWeekday", { sameEveryDay: goalText, byWeekday: week }))
      .toEqual({ problems: { "byWeekday.sunday.protein": "Enter protein." } });
  });

  it("sends only the chosen way", () => {
    const forms = goalForms([weekly], { date: "2026-12-07", oneDayGoal: false }, "2026-12-07");
    expect(toRegularGoalRequest("byWeekday", forms)).toEqual({ body: { byWeekday: weekly.byWeekday } });
    expect(toRegularGoalRequest("sameEveryDay", forms)).toEqual({ body: { sameEveryDay: goal } });
    expect(toRegularGoalRequest("sameEveryDay", { ...forms, sameEveryDay: { ...goalText, fat: "" } }))
      .toEqual({ problems: { "sameEveryDay.fat": "Enter fat." } });
  });
});

describe("carbs fill the rest of the calories", () => {
  const form = { calories: "2500", protein: "180", carbs: "", fat: "" };

  it("fills them in whole grams once calories, protein and fat are there", () => {
    expect(changeGoalForm(form, "protein", "180").carbs).toBe("");
    // 2500 - 4 × 180 - 9 × 70 = 1150 kcal, which is 287.5 g.
    expect(changeGoalForm(form, "fat", "70").carbs).toBe("288");
  });

  it("follows later changes, and stays at 0 when protein and fat take everything", () => {
    const filled = changeGoalForm(form, "fat", "70");
    expect(changeGoalForm(filled, "calories", "2900").carbs).toBe("388");
    expect(changeGoalForm(filled, "calories", "1000").carbs).toBe("0");
  });

  it("leaves a typed number alone", () => {
    const typed = changeGoalForm(changeGoalForm(form, "fat", "70"), "carbs", "250");
    expect(changeGoalForm(typed, "calories", "2900").carbs).toBe("250");
  });
});

describe("macros that don't add up to the calories", () => {
  // 4 × 150 + 4 × 150 + 9 × 50 = 1650 kcal.
  const form = { calories: "1650", protein: "150", carbs: "150", fat: "50" };

  it("says by how much, over or under", () => {
    expect(macroMismatch({ ...form, calories: "1500" })).toEqual({ macroCalories: 1650, difference: 150 });
    expect(macroMismatch({ ...form, calories: "2000" })).toEqual({ macroCalories: 1650, difference: -350 });
  });

  it("lets 25 kcal pass", () => {
    expect(macroMismatch({ ...form, calories: "1625" })).toBeUndefined();
    expect(macroMismatch({ ...form, calories: "1675" })).toBeUndefined();
    expect(macroMismatch({ ...form, calories: "1624" })).toBeDefined();
  });

  it("waits for all four values", () => {
    expect(macroMismatch({ ...form, carbs: "" })).toBeUndefined();
  });
});

describe("goal ranges", () => {
  const tolerances = { caloriesPercent: 5, proteinGrams: 5, fatGrams: 10 };

  it.each([
    // 5% of 2000 kcal is 100 either side.
    ["calories", 1899, 2000, "below"], ["calories", 1900, 2000, "in"], ["calories", 2100, 2000, "in"], ["calories", 2101, 2000, "above"],
    ["fat", 59.9, 70, "below"], ["fat", 60, 70, "in"], ["fat", 80, 70, "in"], ["fat", 80.1, 70, "above"],
    // Protein is a minimum.
    ["protein", 174.9, 180, "below"], ["protein", 175, 180, "in"], ["protein", 300, 180, "in"],
  ] as const)("%s: %d against %d is %s", (key, eaten, goal, status) => {
    expect(rangeStatus(key, eaten, goal, tolerances)).toBe(status);
  });

  it("counts a sum that only misses an edge by its last decimal as on it", () => {
    // 20.1 + 20.2 + 19.7 adds up to a hair under 60.
    expect(rangeStatus("fat", 20.1 + 20.2 + 19.7, 70, tolerances)).toBe("in");
  });

  it("has none for carbs", () => {
    expect(rangeStatus("carbs", 0, 300, tolerances)).toBeUndefined();
  });
});
