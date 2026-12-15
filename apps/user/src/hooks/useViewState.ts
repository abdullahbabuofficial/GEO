import { useCallback, useMemo } from 'react';
import { useSearchParams } from 'react-router-dom';
import { parseViewState, type ViewState } from '@geo/ui';

export function useViewState(defaultState: ViewState = 'active') {
  const [params, setParams] = useSearchParams();
  const state = useMemo(
    () => parseViewState(params.get('state') ?? defaultState),
    [params, defaultState],
  );

  const setState = useCallback(
    (next: ViewState) => {
      const copy = new URLSearchParams(params);
      if (next === 'active') {
        copy.delete('state');
      } else {
        copy.set('state', next);
      }
      setParams(copy, { replace: true });
    },
    [params, setParams],
  );

  return { state, setState };
}
