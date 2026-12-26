// Pure scanning logic: no DOM, no camera, no decoder. Ported from the Macro
// Scanner prototype. The server normalises barcodes for lookups; this twin of
// its rule only tells the scanner whether a read is plausible, and both run
// tools/catalog/gtin_fixtures.json.

function isValidCheckDigit(digits: string): boolean {
  let total = 0;
  for (let i = digits.length - 2, weight = 3; i >= 0; i--, weight = 4 - weight) total += Number(digits[i]) * weight;
  return (10 - (total % 10)) % 10 === Number(digits[digits.length - 1]);
}

function expandUpce(upce: string): string {
  const namespace = upce[0], d = upce.slice(1, 7), check = upce[7], last = d[5];
  let body: string;
  if ("012".includes(last ?? "")) body = d.slice(0, 2) + last + "0000" + d.slice(2, 5);
  else if (last === "3") body = d.slice(0, 3) + "00000" + d.slice(3, 5);
  else if (last === "4") body = d.slice(0, 4) + "00000" + d[4];
  else body = d.slice(0, 5) + "0000" + last;
  return `${namespace}${body}${check}`;
}

// Any EAN-8, EAN-13, UPC-A or UPC-E reading as its GTIN-14, or null when it
// doesn't have 8 to 14 digits.
export function normalizeGtin(raw: string): { gtin14: string; validChecksum: boolean } | null {
  let digits = raw.replace(/\D/g, "");
  if (digits.length < 8 || digits.length > 14) return null;
  if (digits.length === 8 && digits.startsWith("0")) {
    const expanded = expandUpce(digits);
    if (isValidCheckDigit(expanded) || !isValidCheckDigit(digits)) digits = expanded;
  }
  const gtin14 = digits.padStart(14, "0");
  return { gtin14, validChecksum: isValidCheckDigit(gtin14) };
}

export const DETECT_INTERVAL_MS = 125; // about 8 detections per second
export const SCAN_BOX = { width: 0.8, height: 0.4 }; // fraction of the frame; the viewfinder outline matches

// The centred scan rectangle in video pixels. Only this crop is decoded.
export function scanRect(videoWidth: number, videoHeight: number) {
  const width = Math.round(videoWidth * SCAN_BOX.width);
  const height = Math.round(videoHeight * SCAN_BOX.height);
  return { x: Math.round((videoWidth - width) / 2), y: Math.round((videoHeight - height) / 2), width, height };
}

// Accepts a code only when it is read identically in consecutive frames and its
// check digit is right. push() once per frame with what was read, or null; it
// returns the accepted code once, then null until reset().
export function createConfirmer({ required = 2 } = {}) {
  let last: string | null = null;
  let streak = 0;
  let accepted = false;
  return {
    push(raw: string | null): string | null {
      if (accepted) return null;
      streak = raw === last ? streak + 1 : 1;
      last = raw;
      if (raw === null || streak < required || !normalizeGtin(raw)?.validChecksum) return null;
      accepted = true;
      return raw;
    },
    reset() {
      last = null;
      streak = 0;
      accepted = false;
    },
  };
}

// The side effects of a camera, injected so that the decisions below can be
// tested without one.
export type Camera = {
  // Loads the decoder and opens the camera unless its stream is still live.
  acquire(): Promise<void>;
  // Plays the video and runs the detection loop.
  play(): Promise<void>;
  // Stops the loop and the camera's tracks.
  release(): void;
};

export type ScanMode = "idle" | "scanning" | "error";

// When the camera runs: from scan() until stop(), except while the page is
// hidden, when its tracks stop; they restart on return. A camera error is
// reported once and not retried.
export function createScanLifecycle(camera: Camera, { onError, hidden = false }: { onError: (error: unknown) => void; hidden?: boolean }) {
  let mode: ScanMode = "idle";
  let run = 0; // every transition bumps it; an enter() with a stale run gives up

  async function enter() {
    mode = "scanning";
    const id = ++run;
    if (hidden) return; // show() enters again
    try {
      await camera.acquire();
      if (id !== run) {
        if (hidden || (mode as ScanMode) === "idle") camera.release(); // it opened after the scanner closed or the page was hidden
        return;
      }
      await camera.play();
    } catch (error) {
      if (id !== run) return;
      mode = "error";
      camera.release();
      onError(error);
    }
  }

  return {
    get mode() {
      return mode;
    },
    scan: enter,
    // The scanner is closed: the camera stays off, whatever the page does.
    stop() {
      mode = "idle";
      run++;
      camera.release();
    },
    hide() {
      hidden = true;
      run++;
      camera.release();
    },
    async show() {
      hidden = false;
      if (mode === "scanning") await enter();
    },
  };
}
