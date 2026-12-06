import "server-only";
import { prisma } from "@/lib/prisma";

export async function getSubscribedFeatureKeys(userId: string): Promise<string[]> {
  try {
    const rows = await prisma.featureSubscription.findMany({
      where: { userId },
      select: { featureKey: true },
    });
    return rows.map((r) => r.featureKey);
  } catch (err) {
    console.error("getSubscribedFeatureKeys failed", err);
    return [];
  }
}
