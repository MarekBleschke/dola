// The module boundary around barcode decoding: the rest of the scanner only
// knows a Decoder, which turns one camera frame into the code read in it.

export type Decoder = { detect(frame: ImageData): Promise<string | null> };

declare global {
  interface Window {
    // A decoder that replaces the real one. Browser tests install it before
    // the page loads; nothing in the app sets it.
    __zivaDecoder?: Decoder;
  }
}

// Why the camera or the decoder couldn't start.
// insecure: no HTTPS or no camera API; denied: permission refused;
// no-camera: none found; camera: it failed otherwise; wasm: the decoder didn't load.
export type ScanErrorKind = "insecure" | "denied" | "no-camera" | "camera" | "wasm";

export class ScanError extends Error {
  readonly kind: ScanErrorKind;
  constructor(kind: ScanErrorKind, cause?: unknown) {
    super(`${kind}: ${cause instanceof Error ? cause.message : String(cause ?? "")}`);
    this.kind = kind;
  }
}

const FORMATS = ["ean_13", "ean_8", "upc_a", "upc_e"] as const;

let loading: Promise<Decoder> | undefined;

// The decoder: the browser's own is never used; the vendored zxing wasm is
// served from this origin and precached, so decoding works offline too.
export function loadDecoder(): Promise<Decoder> {
  if (window.__zivaDecoder) return Promise.resolve(window.__zivaDecoder);
  loading ??= (async () => {
    const [{ BarcodeDetector, prepareZXingModule }, { default: wasmUrl }] = await Promise.all([
      import("barcode-detector/ponyfill"),
      import("zxing-wasm/reader/zxing_reader.wasm?url"),
    ]);
    await prepareZXingModule({
      overrides: { locateFile: (path: string, prefix: string) => (path.endsWith(".wasm") ? wasmUrl : prefix + path) },
      fireImmediately: true,
    });
    const detector = new BarcodeDetector({ formats: [...FORMATS] });
    return { detect: async (frame: ImageData) => (await detector.detect(frame))[0]?.rawValue ?? null };
  })().catch((error: unknown) => {
    loading = undefined; // allow a retry
    throw new ScanError("wasm", error);
  });
  return loading;
}
