import { useRef } from "react";

type RequestKeyHeader = { "Request-Key": string };

// Makes a request key. Also works on a plain http address, where crypto.randomUUID doesn't exist.
export function newKey() {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) => byte.toString(16).padStart(2, "0")).join("");
}

// For a form whose submission makes something new: submitted again after its
// answer was lost, it is still saved once. The returned function sends the
// submission through `send`, which must pass the header on and make one API
// call. `content` is everything that call asks for. Submissions with the same
// content share a key until the server answers that it saved one, or that what it
// saved is deleted by now; after that, the same content is a new submission.
export function useRequestKey() {
  const unsettled = useRef<{ content: string; key: string }>(undefined);
  return async function sendOnce<Answer extends { response: Response }>(content: unknown, send: (header: RequestKeyHeader) => Promise<Answer>): Promise<Answer> {
    const text = JSON.stringify(content);
    const submission = unsettled.current?.content === text ? unsettled.current : { content: text, key: newKey() };
    unsettled.current = submission;
    // Throws when the answer is lost, so the key stays for the next try. Another
    // error keeps it too: a proxy may have answered instead of ziva.
    const answer = await send({ "Request-Key": submission.key });
    if ((answer.response.ok || answer.response.status === 410) && unsettled.current === submission) unsettled.current = undefined;
    return answer;
  };
}

export type SendOnce = ReturnType<typeof useRequestKey>;
