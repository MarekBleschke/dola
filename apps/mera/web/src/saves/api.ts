import { client } from "../api/client";

export class SaveRejected extends Error {}

export async function saveWasApplied(saveId: string): Promise<boolean> {
  const { data } = await client.GET("/saves/{saveId}", {
    params: { path: { saveId } },
    signal: AbortSignal.timeout(8_000),
  });
  if (!data) throw new Error("Could not check the save");
  return data.applied;
}
