// CardOnlineSwitch.qml: whether this machine keeps its signed card online for friends' binders,
// and the way to delete it from them. The Share place and the Badge tab show the same switch.
import { Popover } from "@base-ui/react/popover";
import { Switch } from "@base-ui/react/switch";
import { InfoIcon, TrashIcon } from "@phosphor-icons/react";
import { useState, useSyncExternalStore } from "react";
import { ask } from "../../../shell/dialogs.tsx";
import { tr } from "../../../shared/i18n.ts";
import { Button } from "../../../ui/button";
import * as badge from "./store.ts";
import "./badge.css";

export const useBadge = () => useSyncExternalStore(badge.subscribe, badge.snapshot);

export function OnlineSwitch({ showsError = true }: { showsError?: boolean }) {
  const state = useBadge();
  const online = !!state.status?.online;
  const shownOn = state.job === "online" && state.wanted !== null ? state.wanted : online;
  const canChange = state.loaded && state.job === "";
  const [erasing, setErasing] = useState(false);
  const withdrawing = state.errorFrom === "online" && state.wanted === false && !online;
  const failed = ["online", "erase", "sync", "status"].includes(state.errorFrom) && state.error !== "";
  const title = tr("Keep my card up to date for friends");

  async function erase() {
    const choice = await ask({
      title: tr("Delete your card from friends?"),
      body: tr("Your card and its designs are deleted from Ryoku's card service and disappear from your friends' binders the next time their Ryoku checks for updates. Your card goes offline. It stays on this computer, and you can share it again later."),
      actions: [tr("Delete from friends"), tr("Cancel")],
    });
    if (choice !== 0) return;
    setErasing(true);
    await badge.erase();
  }
  const set = (on: boolean) => { setErasing(false); return badge.setOnline(on); };

  return <div className="sb-online">
    <div className="sb-slab">
      <div className="sb-row">
        <div className="sb-grow"><strong>{title}</strong></div>
        <Popover.Root>
          <Popover.Trigger render={<Button variant="ghost" size="icon-sm" aria-label={tr("What keeping your card up to date means")}
            title={tr("What keeping your card up to date means")} />}><InfoIcon /></Popover.Trigger>
          <Popover.Portal>
            <Popover.Positioner sideOffset={6} collisionPadding={8}>
              <Popover.Popup className="sb-popup">
                {tr("Off: your card is just the picture you send. On: your card also lives online, so friends who added it see your changes without you sending it again. Only your computer can change your card. Turning this off takes your card offline, and so does leaving it unchanged for three months. Friends keep their copy until three months after you last shared it, then it disappears from their binders. To remove it from their binders sooner, delete your card from friends. If you delete your Ryoku Account or uninstall Ryoku, your card and its designs are deleted and disappear from your friends' binders the next time their Ryoku checks for updates. If Ryoku is removed without its uninstaller or while offline, they are removed when the card expires, three months after it was last shared. Friends' binders check for changes now and then; the time of the next check is shown in the binder.")}
              </Popover.Popup>
            </Popover.Positioner>
          </Popover.Portal>
        </Popover.Root>
        <Switch.Root className="sb-switch" data-slot="switch" aria-label={title} disabled={!canChange}
          checked={shownOn} data-state={shownOn ? "checked" : "unchecked"} onCheckedChange={set}>
          <Switch.Thumb data-slot="switch-thumb" />
        </Switch.Root>
      </div>
    </div>
    {showsError && failed && <p className="sb-note" data-error role="alert">
      {withdrawing
        ? tr("Sync is off on this computer. Ryoku could not confirm that your online card was removed. %1", state.error)
        : state.error}
    </p>}
    <div className="sb-actions">
      {(withdrawing || (online && state.errorFrom === "sync") || state.errorFrom === "status") &&
        <Button variant="outline" size="sm" disabled={!canChange} onClick={() => {
          if (withdrawing) void set(false);
          else if (state.errorFrom === "status") void badge.refresh(true);
          else if (online) void badge.sync();
        }}>{withdrawing ? tr("Retry taking my card offline") : tr("Retry")}</Button>}
      <Button variant="destructive-outline" size="sm" disabled={state.job !== ""} onClick={() => void erase()}>
        <TrashIcon />{tr("Delete my card from friends")}
      </Button>
    </div>
    {showsError && erasing && state.job === "" && state.errorFrom === "" && state.message !== "" &&
      <p className="sb-note" role="status">{state.message}</p>}
  </div>;
}
