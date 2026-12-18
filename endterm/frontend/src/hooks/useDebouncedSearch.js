import { useEffect, useRef, useState } from 'react';

// A text box whose value is pushed into the URL 350 ms after typing stops.
// The box also follows the URL (back button, links).
export function useDebouncedSearch(urlValue, onCommit, delay = 350) {
  const [text, setText] = useState(urlValue);
  // Keep the latest callback: the URL may have changed during the delay (another filter),
  // and the commit must not write back parameters captured before that change.
  const onCommitRef = useRef(onCommit);
  useEffect(() => {
    onCommitRef.current = onCommit;
  });

  useEffect(() => setText((t) => (t.trim() === urlValue ? t : urlValue)), [urlValue]);

  useEffect(() => {
    if (text.trim() === urlValue) return undefined;
    const timer = setTimeout(() => onCommitRef.current(text.trim()), delay);
    return () => clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [text]);

  return [text, setText];
}
