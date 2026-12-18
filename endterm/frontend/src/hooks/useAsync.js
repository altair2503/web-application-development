import { useCallback, useEffect, useState } from 'react';

// Runs an async function (a service call) whenever `deps` change.
// Returns { data, error, status, loading, reload, setData }. `status` is the HTTP status of a failed call.
// Pass enabled=false to skip loading.
export function useAsync(fn, deps, enabled = true) {
  const [state, setState] = useState({ data: null, error: '', loading: enabled });
  const [version, setVersion] = useState(0);

  useEffect(() => {
    if (!enabled) {
      setState({ data: null, error: '', loading: false });
      return undefined;
    }
    let active = true;
    // Keep the previous data while the next page loads, so the list does not flash empty.
    setState((s) => ({ ...s, loading: true, error: '' }));
    fn()
      .then((data) => active && setState({ data, error: '', loading: false }))
      .catch((err) => active && setState({ data: null, error: err.message, status: err.status, loading: false }));
    return () => {
      active = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, version, enabled]);

  const reload = useCallback(() => setVersion((v) => v + 1), []);
  const setData = useCallback(
    (updater) => setState((s) => ({ ...s, data: typeof updater === 'function' ? updater(s.data) : updater })),
    [],
  );
  return { ...state, reload, setData };
}
