import { List, ListSection, Message, Row } from "@marekbleschke/ui";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { problemMessage } from "../api/client";
import type { components } from "../api/schema";
import { addRecentAgain, fetchRecent, intakeRecentKey, type IntakeDay } from "./intakeData";
import type { IntakeEntry } from "./intakeEntryForm";
import { useReloadHold } from "../useReloadHold";
import { useRequestKey } from "../useRequestKey";
import { useOfflineStatus } from "../offline/offline";

type ApiProblem = components["schemas"]["ErrorModel"];

// The foods, recipes and calorie entries last added in a meal type, newest
// first, each with its last amount or servings. One tap adds it again.
export function RecentList({ date, mealTypeId, detail, onAdded }: { date: string; mealTypeId: number; detail: (entry: IntakeEntry) => string; onAdded: (day: IntakeDay) => void }) {
  const { offline } = useOfflineStatus();
  const client = useQueryClient();
  const sendOnce = useRequestKey();
  const add = useMutation<IntakeDay, ApiProblem, number>({
    networkMode: "always",
    mutationFn: (entryId) => addRecentAgain(date, mealTypeId, entryId, sendOnce),
    onSuccess: async (day) => {
      await client.invalidateQueries({ queryKey: intakeRecentKey(mealTypeId) });
      onAdded(day);
    },
  });
  // After a lost answer the entry may be saved, and would then stand in the list
  // in place of the one it came from. Tapping it again would add a second one.
  const recent = useQuery({ queryKey: intakeRecentKey(mealTypeId), queryFn: () => fetchRecent(mealTypeId), networkMode: "always", staleTime: 0, gcTime: 0, refetchOnWindowFocus: !add.isError });
  useReloadHold(add.isPending);
  if (!recent.data?.length) return null;
  return <ListSection title="Recently used">
    <List label="Recently used entries">
      {recent.data.map((entry) => <Row key={entry.id} name={entry.name} detail={detail(entry)}
        openDisabled={offline || add.isPending} onOpen={() => add.mutate(entry.id)} />)}
    </List>
    {add.isError && <Message kind="error">{problemMessage(add.error, "Couldn't add the entry.")}</Message>}
  </ListSection>;
}
