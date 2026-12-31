import { Message } from "@marekbleschke/ui";
import { isApiError } from "../api/errors";
import { useQuery } from "@tanstack/react-query";
import { useParams } from "react-router";
import { PrepGuideContent } from "./PrepGuideContent";
import { fetchPlanView, planViewKey } from "./planData";
import { ZivaPage } from "../ZivaPage";

// A guide belongs to the plan in the address: there is no guide without one.
export function PrepGuide() {
  const id = Number(useParams().id);
  const view = useQuery({ queryKey: planViewKey(id), queryFn: () => fetchPlanView(id), retry: (failures, error) => !isApiError(error, 404) && failures < 3 });
  if (view.isPending) return <ZivaPage title="Prep guide"><Message kind="status">Loading the prep guide…</Message></ZivaPage>;
  if (view.isError) return <ZivaPage title="Prep guide"><Message kind="error">{isApiError(view.error, 404) ? "Plan not found." : "Couldn't load the prep guide."}</Message></ZivaPage>;
  return <ZivaPage title="Prep guide">
    <p className="text-ui-muted">{view.data.plan.name}</p>
    <PrepGuideContent key={view.data.plan.id} view={view.data} />
  </ZivaPage>;
}
