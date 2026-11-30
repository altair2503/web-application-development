import { useCallback, useEffect, useState } from 'react';
import { api } from './api.js';

// Loads a GET endpoint. Pass null as the path to skip loading.
export function useApi(path) {
  const [state, setState] = useState({ data: null, error: '', loading: Boolean(path) });
  const [version, setVersion] = useState(0);

  useEffect(() => {
    if (!path) return undefined;
    let active = true;
    setState((s) => ({ ...s, loading: true, error: '' }));
    api(path)
      .then((data) => active && setState({ data, error: '', loading: false }))
      .catch((err) => active && setState({ data: null, error: err.message, loading: false }));
    return () => {
      active = false;
    };
  }, [path, version]);

  const reload = useCallback(() => setVersion((v) => v + 1), []);
  const setData = useCallback(
    (updater) => setState((s) => ({ ...s, data: typeof updater === 'function' ? updater(s.data) : updater })),
    [],
  );

  return { ...state, reload, setData };
}
