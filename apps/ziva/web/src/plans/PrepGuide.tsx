import { Message } from "@marekbleschke/ui";
import { isApiError } from "../api/errors";
import { useQuery } from "@tanstack/react-query";
import { useParams } from "react-router";
import { PrepGuideContent } from "./PrepGuideContent";
import { fetchPlanView, planViewKey } from "./planData";
import { currentPlanViewKey, fetchCurrentPlanView } from "./currentPlan";
import { ZivaPage } from "../ZivaPage";

export function PrepGuide() {
  const { id } = useParams();
  const selected = useQuery({ queryKey: planViewKey(Number(id)), queryFn: () => fetchPlanView(Number(id)), enabled: !!id, retry: (failures, error) => !isApiError(error, 404) && failures < 3 });
  const current = useQuery({ queryKey: currentPlanViewKey, queryFn: fetchCurrentPlanView, enabled: !id });
  const query = id ? selected : current;
  if (query.isPending) return <ZivaPage title="Prep guide"><Message kind="status">Loading the prep guide…</Message></ZivaPage>;
  if (query.isError) return <ZivaPage title="Prep guide"><Message kind="error">{isApiError(query.error, 404) ? "Plan not found." : "Couldn't load the prep guide."}</Message></ZivaPage>;
  const view = id ? selected.data : current.data?.view;
  return <ZivaPage title="Prep guide">
    {!view && <Message kind="empty">Choose a current plan to see its prep guide.</Message>}
    {view && <>
      <p className="text-ui-muted">{view.plan.name}</p>
      <PrepGuideContent key={view.plan.id} view={view} />
    </>}
  </ZivaPage>;
}
