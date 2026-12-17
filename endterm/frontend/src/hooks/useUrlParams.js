import { useCallback, useMemo } from 'react';
import { useSearchParams } from 'react-router-dom';

// Keeps list state (search, filters, sort, page) in the URL query string, so a reload,
// the back button or a shared link shows the same view. Values equal to the default are
// left out of the URL.
export function useUrlParams(defaults, prefix = '') {
  const [searchParams, setSearchParams] = useSearchParams();

  const params = useMemo(() => {
    const out = {};
    Object.keys(defaults).forEach((key) => {
      out[key] = searchParams.get(prefix + key) ?? defaults[key];
    });
    return out;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [searchParams, prefix]);

  const update = useCallback(
    (changes) => {
      const next = new URLSearchParams(searchParams);
      Object.entries(changes).forEach(([key, value]) => {
        if (value === '' || value == null || value === defaults[key]) next.delete(prefix + key);
        else next.set(prefix + key, value);
      });
      // Any change other than the page itself starts again from page 1.
      if (!('page' in changes)) next.delete(`${prefix}page`);
      setSearchParams(next, { replace: true });
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [searchParams, setSearchParams, prefix],
  );

  const page = Math.max(1, parseInt(params.page, 10) || 1);
  return { params, page, update };
}
