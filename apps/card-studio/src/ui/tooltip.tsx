import { Tooltip as Primitive } from "@base-ui/react/tooltip";
import { useId, useState, type ReactElement } from "react";
import { usePopupContainer } from "./popup-container";
import "./tooltip.css";

export const TooltipProvider = Primitive.Provider;

export function Tooltip({ label, target, side = "top", shortcut, disabled, className }: {
  label: string;
  target: ReactElement;
  side?: Primitive.Positioner.Props["side"];
  shortcut?: string;
  disabled?: boolean;
  className?: string;
}) {
  const { anchor, container } = usePopupContainer();
  const id = useId();
  const [visible, setVisible] = useState(false);
  return <Primitive.Root disabled={disabled} onOpenChange={setVisible}>
    <Primitive.Trigger ref={anchor} render={target} aria-describedby={visible ? id : undefined} />
    <Primitive.Portal container={container}>
      <Primitive.Positioner className={className ? `app-tooltip-positioner ${className}` : "app-tooltip-positioner"}
        side={side} sideOffset={6} collisionPadding={8} collisionBoundary={container} positionMethod="fixed">
        <Primitive.Popup id={id} role="tooltip" className="app-tooltip">
          <span>{label}</span>{shortcut && <kbd>{shortcut}</kbd>}
        </Primitive.Popup>
      </Primitive.Positioner>
    </Primitive.Portal>
  </Primitive.Root>;
}
