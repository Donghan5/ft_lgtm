import { useEffect, useState } from "react";

const TICK_MS = 1000;

export function useElapsedMs(startedAt: number): number {
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    setNow(Date.now());
    const timer = window.setInterval(() => {
      setNow(Date.now());
    }, TICK_MS);
    return () => {
      window.clearInterval(timer);
    };
  }, [startedAt]);

  return Math.max(0, now - startedAt);
}
