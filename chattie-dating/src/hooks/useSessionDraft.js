import { useCallback, useEffect, useState } from 'react';

const readDraft = key => {
  if (!key) return '';
  try {
    return sessionStorage.getItem(key) || '';
  } catch (error) {
    console.warn('Could not restore a message draft.', error);
    return '';
  }
};

export default function useSessionDraft(key) {
  const [entry, setEntry] = useState(() => ({ key, value: readDraft(key) }));

  useEffect(() => {
    setEntry({ key, value: readDraft(key) });
  }, [key]);

  const setValue = useCallback(nextValue => {
    setEntry(current => {
      const currentValue = current.key === key ? current.value : '';
      const value = typeof nextValue === 'function' ? nextValue(currentValue) : nextValue;
      try {
        if (key && value) sessionStorage.setItem(key, value);
        else if (key) sessionStorage.removeItem(key);
      } catch (error) {
        console.warn('Could not save a message draft.', error);
      }
      return { key, value };
    });
  }, [key]);

  return [entry.key === key ? entry.value : '', setValue];
}
