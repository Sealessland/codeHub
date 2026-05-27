import { useState, useCallback, useRef, useEffect } from 'react';

export function useAsync(fn, options = {}) {
  const { immediate = false, resetOnExecute = true } = options;
  const [status, setStatus] = useState('idle');
  const [value, setValue] = useState(null);
  const [error, setError] = useState(null);
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const execute = useCallback(
    async (...args) => {
      if (resetOnExecute) {
        setValue(null);
        setError(null);
      }
      setStatus('loading');
      try {
        const res = await fn(...args);
        if (mountedRef.current) {
          setValue(res);
          setStatus('success');
        }
        return res;
      } catch (err) {
        if (mountedRef.current) {
          setError(err);
          setStatus('error');
        }
        throw err;
      }
    },
    [fn, resetOnExecute]
  );

  const reset = useCallback(() => {
    setStatus('idle');
    setValue(null);
    setError(null);
  }, []);

  useEffect(() => {
    if (immediate) {
      execute();
    }
  }, [immediate, execute]);

  return { status, value, error, execute, reset };
}
