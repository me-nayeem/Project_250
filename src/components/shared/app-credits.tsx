import { SITE_NAME } from "@/lib/site-config";

/** Page footer with the copyright line. */
export function AppCredits({ className = "" }: { className?: string }) {
  return (
    <footer className={`border-t border-white/6 pt-5 ${className}`}>
      <p className="text-text-secondary text-xs">
        © {new Date().getFullYear()} {SITE_NAME}. All rights reserved.
      </p>
    </footer>
  );
}
