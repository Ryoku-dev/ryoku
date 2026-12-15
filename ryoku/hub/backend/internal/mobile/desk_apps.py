import json
from gi.repository import Gio

apps = [{"id": app.get_id(), "name": app.get_display_name()}
        for app in Gio.AppInfo.get_all() if app.should_show() and app.get_id()]
print(json.dumps(sorted(apps, key=lambda app: app["name"].casefold())[:1024]))
