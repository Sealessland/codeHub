import { useEffect, useRef, useState, useCallback } from 'react';

export function usePoll(fn, intervalMs = 5000, options = {}) {
  const { immediate = true, enabled = true } = options;
  const [status, setStatus] = useState('idle');
  const [value, setValue] = useState(null);
  const [error, setError] = useState(null);
  const timerRef = useRef(null);
  const mountedRef = useRef(true);

  const tick = useCallback(async () => {
    setStatus('loading');
    try {
      const res = await fn();
      if (mountedRef.current) {
        setValue(res);
        setError(null);
        setStatus('success');
      }
    } catch (err) {
      if (mountedRef.current) {
        setError(err);
        setStatus('error');
      }
    }
  }, [fn]);

  const refresh = useCallback(() => {
    tick();
  }, [tick]);

  useEffect(() => {
    mountedRef.current = true;
    if (!enabled) return;
    if (immediate) tick();
    timerRef.current = setInterval(tick, intervalMs);
    return () => {
      mountedRef.current = false;
      if (timerRef.current) clearInterval(timerRef.current);
    };
  }, [enabled, intervalMs, immediate, tick]);

  return { status, value, error, refresh };
}
