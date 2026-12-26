import { useEffect, useEffectEvent, useRef, useState } from "react";
import { Button, Message, Popup } from "@marekbleschke/ui";
import { createScanner } from "./scanner/camera";
import type { ScanError, ScanErrorKind } from "./scanner/decoder";
import { SCAN_BOX } from "./scanner/scanCore";

const messages: Record<ScanErrorKind, string> = {
  denied: "Camera access was refused. Allow the camera for this site in your browser or phone settings, then try again.",
  insecure: "The camera works only over a secure (HTTPS) connection.",
  "no-camera": "No camera was found on this device.",
  camera: "The camera couldn't start. Close other apps that use it, then try again.",
  wasm: "The barcode reader couldn't load. Check your connection, then try again.",
};

// The camera in a sheet. Closing the sheet, or sending the app to the
// background, releases the camera. onCode gets the first code read twice in a
// row; the caller closes the sheet.
export function ScanSheet({ onCode, onClose }: { onCode: (code: string) => void; onClose: () => void }) {
  return <Popup title="Scan barcode" closeLabel="Close scanner" onClose={onClose}
    actions={<Button onClick={onClose}>Cancel</Button>}>
    <ScannerCamera onCode={onCode} />
  </Popup>;
}

// Mount the effect with the video inside the popup's portal.
function ScannerCamera({ onCode }: { onCode: (code: string) => void }) {
  const video = useRef<HTMLVideoElement>(null);
  const [attempt, setAttempt] = useState(0);
  const [error, setError] = useState<ScanError | null>(null);
  const found = useEffectEvent(onCode);

  useEffect(() => {
    if (!video.current) return;
    const scanner = createScanner(video.current, { onCode: found, onError: setError });
    void scanner.scan();
    return () => scanner.stop();
  }, [attempt]);

  return <>
    {error
      ? <Message kind="error" actions={<Button onClick={() => { setError(null); setAttempt(attempt + 1); }}>Try again</Button>}>{messages[error.kind]}</Message>
      : <Message kind="status">Point the camera at the barcode.</Message>}
    <div className="relative overflow-hidden rounded-lg bg-ui-content" hidden={error !== null}>
      <video ref={video} muted playsInline aria-label="Camera" className="block aspect-[4/3] w-full object-cover" />
      <div aria-hidden="true" className="pointer-events-none absolute left-1/2 top-1/2 -translate-x-1/2 -translate-y-1/2 rounded border-2 border-[#fff]"
        style={{ width: `${SCAN_BOX.width * 100}%`, height: `${SCAN_BOX.height * 100}%` }} />
    </div>
  </>;
}
