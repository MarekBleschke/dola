import { DETECT_INTERVAL_MS, createConfirmer, createScanLifecycle, scanRect } from "./scanCore";
import { ScanError, loadDecoder, type Decoder } from "./decoder";

const CONSTRAINTS: MediaStreamConstraints = {
  video: { facingMode: { ideal: "environment" }, width: { ideal: 1280 }, height: { ideal: 720 } },
  audio: false,
};

async function openCamera(): Promise<MediaStream> {
  if (!window.isSecureContext || !navigator.mediaDevices?.getUserMedia) throw new ScanError("insecure");
  try {
    return await navigator.mediaDevices.getUserMedia(CONSTRAINTS);
  } catch (error) {
    const name = error instanceof DOMException ? error.name : "";
    if (name === "NotAllowedError" || name === "SecurityError") throw new ScanError("denied", error);
    if (name === "NotFoundError" || name === "OverconstrainedError") throw new ScanError("no-camera", error);
    throw new ScanError("camera", error);
  }
}

const stopTracks = (stream: MediaStream | null) => stream?.getTracks().forEach((track) => track.stop());

// Drives the camera behind a <video> element: scan() opens it and starts
// decoding, and calls onCode once with the first code read twice in a row.
// stop() releases the camera. It also stops while the page is hidden.
export function createScanner(video: HTMLVideoElement, { onCode, onError }: { onCode: (code: string) => void; onError: (error: ScanError) => void }) {
  const confirmer = createConfirmer();
  const canvas = document.createElement("canvas");
  const context = canvas.getContext("2d", { willReadFrequently: true });
  let decoder: Decoder | null = null;
  let stream: MediaStream | null = null;
  let loop = 0; // id of the running detection loop, 0 when stopped
  let loops = 0;
  let lastDetect = 0;

  const tracksLive = () => stream?.getVideoTracks().some((track) => track.readyState === "live") ?? false;

  const life = createScanLifecycle({
    async acquire() {
      decoder ??= await loadDecoder();
      if (tracksLive()) return;
      const opened = await openCamera();
      if (tracksLive()) return stopTracks(opened); // a concurrent acquire() won
      stream = opened;
      video.srcObject = stream;
    },
    async play() {
      confirmer.reset();
      const id = ++loops;
      loop = id;
      await video.play();
      schedule(id);
    },
    release() {
      loop = 0;
      stopTracks(stream);
      stream = null;
      video.srcObject = null;
    },
  }, {
    hidden: document.hidden,
    onError: (error) => onError(error instanceof ScanError ? error : new ScanError("camera", error)),
  });

  function schedule(id: number) {
    if (loop !== id) return;
    if (video.requestVideoFrameCallback) video.requestVideoFrameCallback(() => void tick(id));
    else setTimeout(() => void tick(id), DETECT_INTERVAL_MS);
  }

  async function readFrame(): Promise<string | null> {
    if (!context || !decoder) return null;
    const rect = scanRect(video.videoWidth, video.videoHeight);
    if (canvas.width !== rect.width || canvas.height !== rect.height) {
      canvas.width = rect.width;
      canvas.height = rect.height;
    }
    context.drawImage(video, rect.x, rect.y, rect.width, rect.height, 0, 0, rect.width, rect.height);
    return decoder.detect(context.getImageData(0, 0, rect.width, rect.height));
  }

  async function tick(id: number) {
    if (loop !== id) return;
    const now = performance.now();
    if (now - lastDetect < DETECT_INTERVAL_MS || video.readyState < 2 || !video.videoWidth) return schedule(id);
    lastDetect = now;
    let raw: string | null = null;
    try {
      raw = await readFrame();
    } catch (error) {
      console.warn("detect failed", error);
    }
    if (loop !== id) return;
    const code = confirmer.push(raw);
    if (!code) return schedule(id);
    life.stop();
    navigator.vibrate?.(50);
    onCode(code);
  }

  const onVisibility = () => void (document.hidden ? life.hide() : life.show());
  document.addEventListener("visibilitychange", onVisibility);

  return {
    scan: life.scan,
    // Closes the scanner for good: the camera is released and stays off.
    stop() {
      document.removeEventListener("visibilitychange", onVisibility);
      life.stop();
    },
  };
}
