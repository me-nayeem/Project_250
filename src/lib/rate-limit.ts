import "server-only";
import { Ratelimit } from "@upstash/ratelimit";
import { Redis } from "@upstash/redis";

const redisUrl = process.env.UPSTASH_REDIS_REST_URL?.trim();
const redisToken = process.env.UPSTASH_REDIS_REST_TOKEN?.trim();
const redis = redisUrl && redisToken ? new Redis({ url: redisUrl, token: redisToken }) : null;

type RateLimitPolicy = {
  key: string;
  limit: number;
  windowMs: number;
  upstash: Ratelimit | null;
};

const OTP_WINDOW_MS = 10 * 60 * 1000;

export const otpRequestLimiter: RateLimitPolicy = {
  key: "ratelimit:otp-request",
  limit: 3,
  windowMs: OTP_WINDOW_MS,
  upstash: redis
    ? new Ratelimit({
        redis,
        limiter: Ratelimit.slidingWindow(3, "10 m"),
        prefix: "ratelimit:otp-request",
        analytics: true,
      })
    : null,
};

export const otpVerifyLimiter: RateLimitPolicy = {
  key: "ratelimit:otp-verify",
  limit: 10,
  windowMs: OTP_WINDOW_MS,
  upstash: redis
    ? new Ratelimit({
        redis,
        limiter: Ratelimit.slidingWindow(10, "10 m"),
        prefix: "ratelimit:otp-verify",
        analytics: true,
      })
    : null,
};

export type RateLimitResult = {
  success: boolean;
  retryAfterSeconds: number;
};

type FallbackEntry = {
  timestamps: number[];
  windowMs: number;
};

const MAX_FALLBACK_ENTRIES = 10_000;
const fallbackEntries = new Map<string, FallbackEntry>();
const warnedPolicies = new Set<string>();

function warnFallback(key: string, reason: unknown): void {
  if (warnedPolicies.has(key)) return;
  warnedPolicies.add(key);
  console.warn(`[rate-limit] ${key}: using in-memory fallback.`, reason);
}

function checkInMemoryRateLimit(policy: RateLimitPolicy, identifier: string): RateLimitResult {
  const now = Date.now();
  const key = `${policy.key}:${identifier}`;
  const cutoff = now - policy.windowMs;
  const entry = fallbackEntries.get(key) ?? { timestamps: [], windowMs: policy.windowMs };
  entry.timestamps = entry.timestamps.filter((timestamp) => timestamp > cutoff);

  if (entry.timestamps.length >= policy.limit) {
    fallbackEntries.set(key, entry);
    const reset = entry.timestamps[0] + policy.windowMs;
    return { success: false, retryAfterSeconds: Math.max(0, Math.ceil((reset - now) / 1000)) };
  }

  if (!fallbackEntries.has(key) && fallbackEntries.size >= MAX_FALLBACK_ENTRIES) {
    for (const [entryKey, candidate] of fallbackEntries) {
      if (candidate.timestamps.every((timestamp) => now - timestamp >= candidate.windowMs)) {
        fallbackEntries.delete(entryKey);
      }
    }
    if (fallbackEntries.size >= MAX_FALLBACK_ENTRIES) {
      return { success: false, retryAfterSeconds: Math.ceil(policy.windowMs / 1000) };
    }
  }

  entry.timestamps.push(now);
  fallbackEntries.set(key, entry);
  return { success: true, retryAfterSeconds: 0 };
}

export async function checkRateLimit(
  policy: RateLimitPolicy,
  identifier: string
): Promise<RateLimitResult> {
  if (!policy.upstash) {
    warnFallback(policy.key, "Upstash credentials are not configured");
    return checkInMemoryRateLimit(policy, identifier);
  }

  try {
    const { success, reset } = await policy.upstash.limit(identifier);
    if (success) {
      return { success: true, retryAfterSeconds: 0 };
    }
    const retryAfterSeconds = Math.max(0, Math.ceil((reset - Date.now()) / 1000));
    return { success: false, retryAfterSeconds };
  } catch (error) {
    warnFallback(policy.key, error);
    return checkInMemoryRateLimit(policy, identifier);
  }
}
