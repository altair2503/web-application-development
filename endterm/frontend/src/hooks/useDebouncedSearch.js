import { useEffect, useState } from 'react';

// A text box whose value is pushed into the URL 350 ms after typing stops.
// The box also follows the URL (back button, links).
export function useDebouncedSearch(urlValue, onCommit, delay = 350) {
  const [text, setText] = useState(urlValue);

  useEffect(() => setText((t) => (t.trim() === urlValue ? t : urlValue)), [urlValue]);

  useEffect(() => {
    if (text.trim() === urlValue) return undefined;
    const timer = setTimeout(() => onCommit(text.trim()), delay);
    return () => clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [text]);

  return [text, setText];
}
