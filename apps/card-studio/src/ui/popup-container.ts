import { useCallback, useState } from "react";

export function usePopupContainer() {
  const [container, setContainer] = useState<HTMLElement>();
  const anchor = useCallback((element: HTMLElement | null) => {
    setContainer(element?.closest<HTMLElement>(".dialog-popup") ?? undefined);
  }, []);
  return { anchor, container };
}
