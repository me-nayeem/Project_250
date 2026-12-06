import { requireUser } from "@/lib/dal";
import { getSubscribedFeatureKeys } from "@/lib/feature-subscriptions";
import { ComingSoonPanel } from "@/components/student/coming-soon";

export default async function RoutinePage() {
  const user = await requireUser();
  const subscribedKeys = await getSubscribedFeatureKeys(user.id);

  return (
    <div className="max-w-2xl space-y-5">
      <h1 className="font-display text-foreground text-2xl">Study routine</h1>
      <ComingSoonPanel
        emoji="🗓️"
        title="Weekly routine builder"
        message="Schedule study blocks for each day and get auto-generated to-dos. Coming soon."
        featureKey="routine"
        subscribed={subscribedKeys.includes("routine")}
      />
    </div>
  );
}

