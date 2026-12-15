import base64
import json
import sys

from gi.repository import Gio, GLib


def icon_theme():
    if "--icons" not in sys.argv:
        return None
    try:
        import gi
        gi.require_version("Gtk", "3.0")
        from gi.repository import Gtk
        if Gtk.init_check()[0]:
            return Gtk.IconTheme.get_default(), Gtk.IconLookupFlags.FORCE_SIZE
    except (ImportError, ValueError):
        pass


theme = icon_theme()
apps = []
budget = 1 << 20
for app in Gio.AppInfo.get_all():
    if not app.should_show() or not app.get_id():
        continue
    entry = {"id": app.get_id(), "name": app.get_display_name()}
    apps.append(entry)
    icon = app.get_icon()
    if theme and budget > 0 and isinstance(icon, Gio.ThemedIcon):
        try:
            info = theme[0].lookup_by_gicon(icon, 64, theme[1])
            if info:
                png = info.load_icon().save_to_bufferv("png", [], [])[1]
                data = base64.b64encode(png).decode("ascii")
                if len(data) <= min(32768, budget):
                    entry["icon"] = data
                    budget -= len(data)
        except GLib.Error:
            pass
    if len(apps) == 1024:
        break
print(json.dumps(sorted(apps, key=lambda app: app["name"].casefold())))
