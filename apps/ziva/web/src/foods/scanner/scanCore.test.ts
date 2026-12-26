import { describe, expect, it } from "vitest";
import fixtures from "../../../../tools/catalog/gtin_fixtures.json";
import { createConfirmer, createScanLifecycle, normalizeGtin, scanRect, type Camera } from "./scanCore";

describe("normalizeGtin", () => {
  // The same cases the Go and Python normalisers run.
  for (const c of fixtures.cases as { name: string; input: string; gtin14?: string; valid_checksum?: boolean; error?: boolean }[]) {
    it(c.name, () => {
      expect(normalizeGtin(c.input)).toEqual(c.error ? null : { gtin14: c.gtin14, validChecksum: c.valid_checksum });
    });
  }
});

// Each push is one detection frame: what was read in it, or null.
const feed = (confirmer: ReturnType<typeof createConfirmer>, frames: (string | null)[]) => frames.map((frame) => confirmer.push(frame));

describe("createConfirmer", () => {
  it("accepts a code on its second identical consecutive read", () => {
    expect(feed(createConfirmer(), ["5900259000002", "5900259000002"])).toEqual([null, "5900259000002"]);
  });

  it("never accepts a code whose check digit fails", () => {
    expect(feed(createConfirmer(), ["4006381333932", "4006381333932", "4006381333932"])).toEqual([null, null, null]);
  });

  it("starts over when a different code or an empty frame comes between", () => {
    expect(feed(createConfirmer(), ["5900259000002", null, "5900259000002", "4006381333931", "5900259000002", null, null]))
      .toEqual([null, null, null, null, null, null, null]);
  });

  it("accepts nothing more until reset", () => {
    const confirmer = createConfirmer();
    expect(feed(confirmer, ["96385074", "96385074", "96385074"])).toEqual([null, "96385074", null]);
    confirmer.reset();
    expect(feed(confirmer, ["96385074", "96385074"])).toEqual([null, "96385074"]);
  });
});

describe("scanRect", () => {
  it("is the centred 80% x 40% of the frame, in whole pixels", () => {
    expect(scanRect(1280, 720)).toEqual({ x: 128, y: 216, width: 1024, height: 288 });
    expect(scanRect(720, 1280)).toEqual({ x: 72, y: 384, width: 576, height: 512 });
  });
});

// A camera that logs its calls and says whether it is live.
function fakeCamera() {
  const log: string[] = [];
  let live = false;
  let gate: Promise<void> | null = null;
  const camera = {
    log,
    get live() { return live; },
    hold() {
      let open = () => {};
      gate = new Promise<void>((resolve) => { open = resolve; });
      return () => { gate = null; open(); };
    },
    async acquire() {
      log.push("acquire");
      if (gate) await gate;
      if (!live) { live = true; log.push("open"); }
    },
    async play() { log.push("play"); },
    release() { live = false; log.push("release"); },
  } satisfies Camera & Record<string, unknown>;
  return camera;
}

const settle = () => new Promise((resolve) => setTimeout(resolve, 0));
const never = () => { throw new Error("unexpected error"); };

describe("createScanLifecycle", () => {
  it("opens the camera and plays when scanning starts", async () => {
    const camera = fakeCamera();
    const life = createScanLifecycle(camera, { onError: never });
    await life.scan();
    expect(camera.log).toEqual(["acquire", "open", "play"]);
    expect(life.mode).toBe("scanning");
  });

  it("releases the camera when scanning stops, even while it is opening, and keeps it off on return", async () => {
    const camera = fakeCamera();
    const life = createScanLifecycle(camera, { onError: never });
    await life.scan();
    life.stop();
    expect(camera.live).toBe(false);
    expect(life.mode).toBe("idle");
    life.hide();
    camera.log.length = 0;
    await life.show();
    expect(camera.log).toEqual([]);

    const open = camera.hold();
    const pending = life.scan();
    life.stop();
    open();
    await pending;
    await settle();
    expect(life.mode).toBe("idle");
    expect(camera.log).not.toContain("play");
    expect(camera.live).toBe(false);
  });

  it("releases the camera when the page goes to the background and restarts on return", async () => {
    const camera = fakeCamera();
    const life = createScanLifecycle(camera, { onError: never });
    await life.scan();
    life.hide();
    expect(camera.live).toBe(false);
    camera.log.length = 0;
    await life.show();
    expect(camera.log).toEqual(["acquire", "open", "play"]);
  });

  it("releases a camera that finishes opening after the page was hidden", async () => {
    const camera = fakeCamera();
    const life = createScanLifecycle(camera, { onError: never });
    const open = camera.hold();
    const starting = life.scan();
    life.hide();
    open();
    await starting;
    expect(camera.log).not.toContain("play");
    expect(camera.live).toBe(false);
  });

  it("opens the camera of a page that starts hidden only once it is shown", async () => {
    const camera = fakeCamera();
    const life = createScanLifecycle(camera, { onError: never, hidden: true });
    await life.scan();
    expect(camera.log).toEqual([]);
    await life.show();
    expect(camera.log).toEqual(["acquire", "open", "play"]);
  });

  it("reports a camera error once and does not retry on return", async () => {
    const camera = fakeCamera();
    camera.acquire = async () => { camera.log.push("acquire"); throw new Error("denied"); };
    const errors: string[] = [];
    const life = createScanLifecycle(camera, { onError: (error) => errors.push((error as Error).message) });
    await life.scan();
    expect(errors).toEqual(["denied"]);
    expect(life.mode).toBe("error");
    life.hide();
    await life.show();
    await settle();
    expect(camera.log.filter((call) => call === "acquire")).toHaveLength(1);
    expect(camera.live).toBe(false);
  });
});
