#!/usr/bin/env python3

import email.message
import io
import json
import contextlib
import os
import re
import shutil
import subprocess
import sys
import tempfile
import unittest
import urllib.error
from unittest import mock

import sync


class InstalledLayoutTest(unittest.TestCase):
    def test_installed_copy_reads_the_packaged_data_dir(self):
        with tempfile.TemporaryDirectory() as tmp:
            bindir = os.path.join(tmp, "usr", "bin")
            data = os.path.join(tmp, "share", "ryoku", "i18n")
            os.makedirs(bindir)
            os.makedirs(data)
            tool = os.path.join(bindir, "ryoku-i18n")
            shutil.copy(sync.__file__, tool)
            with open(os.path.join(data, "langs.json"), "w", encoding="utf-8") as fh:
                json.dump({"languages": [{"code": "en", "name": "English", "google": "en"},
                                         {"code": "es", "name": "Spanish", "google": "es"}]}, fh)
            env = dict(os.environ, RYOKU_I18N_DIR=data)
            out = subprocess.run([sys.executable, "-I", tool, "langs"], env=env,
                                 capture_output=True, text=True, check=True).stdout
            self.assertEqual(out.split(), ["en", "es"])


class OrpheusTranslationTest(unittest.TestCase):
    def test_settings_and_cards_have_spanish_copy(self):
        root = os.path.join(sync.QML_ROOT, "shell", "quickshell", "shell",
                            "subshells", "orpheus", "qml")
        keys = set()
        sync._scan_qml(keys, root)
        spanish = sync.load_json(os.path.join(sync.TRANS, "es.json"))
        for key in ("Shape the bar and choose when it stays in view.",
                    "Drop a module here", "Alert level", "Hold to run",
                    "Nothing on this day", "Levels", "Up %1"):
            self.assertIn(key, keys)
            self.assertNotEqual(spanish[key], key)
            self.assertEqual(sync._ph(spanish[key]), sync._ph(key))


class CopyDetectionTest(unittest.TestCase):
    def test_leading_placeholder_sentence_is_copy(self):
        self.assertTrue(sync._copy("%d orphaned package(s)"))
        self.assertTrue(sync._copy("%s is unavailable: %s"))

    def test_bare_placeholder_is_not_copy(self):
        self.assertFalse(sync._copy("%s"))
        self.assertFalse(sync._copy("%02d"))

    def test_placeholder_tokens_survive_translation_roundtrip(self):
        protected, tokens = sync.shield("%1m %2s left")
        self.assertEqual(protected, "__RYOKU_PH_0__m __RYOKU_PH_1__s left")
        self.assertEqual(sync.unshield("queda __RYOKU_PH_0__m __RYOKU_PH_1__s", tokens),
                         "queda %1m %2s")



class SchemaShapesTest(unittest.TestCase):
    def test_quoted_keys_and_positional_rows_are_catalogued(self):
        # the Bar page's rows are written as JSON and the sound rows by position,
        # so both stayed English in every language
        with tempfile.TemporaryDirectory() as hub:
            os.makedirs(os.path.join(hub, "schema"))
            with open(os.path.join(hub, "schema", "bar.js"), "w", encoding="utf-8") as fh:
                fh.write('var rows = [{ "id": "more", "label": "Get more bars" }];\n'
                         'var cues = [cue("battery-low", "power", "Battery very low", "Battery very low sound",\n'
                         '    "Repeats every minute", ["warning"], true)];\n')
            keys = set()
            sync._scan_hub_data(keys, hub)
        self.assertEqual(keys, {"Get more bars", "Battery very low", "Battery very low sound",
                                "Repeats every minute"})


class BrokenTranslationTest(unittest.TestCase):
    def test_what_must_survive_a_translation(self):
        # shipped machine text once told people to run `تحديث ryoku`
        for src, tr in (("%1 left", "queda"), ("Hi {name}", "Hola {nombre}"),
                        ("Run `ryoku update`.", "Ejecuta `ryoku actualizar`."),
                        ("<b>Stop</b>", "Parar"), ("Press Super + K", "Pulsa la tecla K")):
            self.assertTrue(sync.broken(src, tr), (src, tr))
        for src, tr in (("%1 left", "quedan %1"), ("Run `ryoku update`.", "`ryoku update` ejecutar"),
                        ("Press Super + K", "Pulsa Super + K"), ("<command>", "<orden>")):
            self.assertEqual(sync.broken(src, tr), "", (src, tr))
        self.assertEqual(sync.broken("Shift+Del", "Mayús+Supr", human=True), "")
        self.assertTrue(sync.broken("ddd, d MMM", "TTT, T. MMM"))
        self.assertTrue(sync.broken("Press space", "Нажмите 切换"))
        self.assertTrue(sync.broken("type ERASE to confirm", "digite APAGAR"))
        self.assertTrue(sync.broken("Run sudo ryoku track unstable", "Ejecuta sudo ryoku canal inestable"))
        self.assertTrue(sync.broken("Filter with type:video", "Filtra con tipo:vídeo"))
        self.assertTrue(sync.broken("Continue? [y/N]", "Weiter? [j/N]"))
        self.assertTrue(sync.broken("Edit /etc/mkinitcpio.conf.d/ryoku.conf", "Modifiez /etc/mkinitcpio.d/ryoku.conf"))
        self.assertTrue(sync.broken("~/Pictures/Wallpapers", "~/Bilder/Hintergrundbilder"))
        self.assertEqual(sync.broken("Saved in ~/Pictures.", "~/Pictures में सहेजा गया।"), "")
        self.assertEqual(sync.broken("/boot images", "/boot-Abbilder und /boot"), "")
        self.assertTrue(sync.broken("radio_button_checked", "ボタン"))
        self.assertTrue(sync.broken("%d streams on %s", "%s पर %d स्ट्रीम"))
        self.assertEqual(sync.broken("%1 of %2", "%2 中的 %1"), "")
        for good in ("d 'de' MMMM", "MMM d日(ddd)"):
            self.assertEqual(sync.broken("ddd, d MMM", good), "", good)

    def test_icon_names_are_not_looked_up(self):
        # a translated icon name draws nothing: tray checkboxes and radios
        icon = re.compile(r'tr\("(?:check_box|radio_button)\w*"\)')
        for folder, _, files in os.walk(sync.QML_ROOT):
            for name in files:
                if name.endswith(".qml"):
                    with open(os.path.join(folder, name), encoding="utf-8") as fh:
                        self.assertNotRegex(fh.read(), icon, name)

    def test_shipped_catalogues_are_not_broken(self):
        self.assertEqual(sync.check_broken(), [])

    def test_pseudo_keeps_what_a_translation_must(self):
        for src in ("Hold to %1", "Run `ryoku update` with {name}", "Super + K"):
            out = sync.pseudo(src)
            self.assertEqual(sync.broken(src, out), "", out)
            self.assertGreater(len(out), len(src))

    def test_pseudo_rtl_stands_in_for_hebrew(self):
        out = sync.pseudo("Ready in %1 minutes", True)
        self.assertIn("%1", out)
        self.assertNotRegex(out, "[A-Za-z]")
        self.assertRegex(out, "[\u05d0-\u05ea]")
        self.assertLessEqual(len(out), len("Ready in %1 minutes") + 2)
        self.assertEqual(sync.pseudo("yyyy-MM-dd", True), "yyyy-MM-dd")
        plain = sync.pseudo("Ready in %1 minutes")
        self.assertTrue(plain.startswith("\u27e6") and plain.endswith("\u27e7"))
        self.assertIn("lorem", plain)


class CatalogueExtractionTest(unittest.TestCase):
    def test_command_catalogue_extracts_only_displayed_copy(self):
        with tempfile.TemporaryDirectory() as catalog:
            with open(os.path.join(catalog, "commands.json"), "w", encoding="utf-8") as source:
                json.dump({"commands": [{"id": "ignored-id", "title": "Show a version",
                           "description": "Read the installed version.", "command": "version --raw",
                           "tags": ["ignored-tag"]}],
                           "libraries": [{"label": "Linux", "groups": [{"label": "Files & folders"}]}]}, source)
            keys = set()
            sync._scan_command_catalogue(keys, catalog)
        self.assertEqual(keys, {"Show a version", "Read the installed version.", "Linux", "Files & folders"})

    def test_launcher_action_names_and_descriptions_are_catalogued(self):
        with tempfile.TemporaryDirectory() as folder:
            path = os.path.join(folder, "catalog.js")
            with open(path, "w", encoding="utf-8") as source:
                source.write('var CATALOG = [\n'
                             '    { id: "lock-screen", name: "Lock Screen", '
                             'description: "Locks the screen right away", category: "System", '
                             'icon: "lock", verb: "lock" }\n];\n')
            keys = set()
            sync._scan_launcher_actions(keys, path)
        self.assertEqual(keys, {"Lock Screen", "Locks the screen right away"})

    def test_no_direction_is_named_like_a_running_server(self):
        # Ryoport says Up and Down for a server, Russian reads online and offline
        wrong = []
        for root, _, files in os.walk(os.path.join(sync.REPO, "ryoku")):
            for name in files:
                if name.endswith((".qml", ".js")):
                    with open(os.path.join(root, name), encoding="utf-8") as fh:
                        if re.search(r'\btr\(\s*["\'](Up|Down)["\']', fh.read()):
                            wrong.append(name)
        self.assertEqual(sorted(wrong), [])

    def test_gestures_and_mouse_buttons_reach_the_catalogue(self):
        keys = sync.extract_keys()
        for word in ("left and right", "a pinch in", "on no direction", "DPI up", "Thumb back", "Side 12"):
            self.assertIn(word, keys)

    def test_translation_bridge_call_is_catalogued(self):
        calls = sync.TR_CALL.findall('text: Translation.tr("Dock settings")\n'
                                     'accessibleName: Lithic.tr("Reset %1").arg(title)')
        self.assertEqual([body for _, body in calls], ["Dock settings", "Reset %1"])

    def test_installer_gui_copy_is_catalogued(self):
        # The graphical installer reads the shared catalogues through T.tr; its
        # words were never extracted, so a Spanish install showed English (#1159).
        keys = sync.extract_keys()
        for s in ("The install stopped", "Hide log", "Change choices"):
            self.assertIn(s, keys)
        self.assertEqual([b for _, b in sync.TR_CALL.findall('ST.tr("x") + T.tr("y")')], ["y"])

    def test_catalogue_qml_and_dynamic_model_copy_are_catalogued(self):
        with tempfile.TemporaryDirectory() as store:
            qml = os.path.join(store, "barstyles", "demo", "qml", "panels")
            os.makedirs(qml)
            with open(os.path.join(qml, "Panel.qml"), "w", encoding="utf-8") as fh:
                fh.write('text: I18n.tr("Open panel")\n'
                         'property var rows: [{ label: "Pieces", '
                         'description: "Choose what this shell shows." }]\n')
            ignored = os.path.join(store, "profiles", "demo", "qml")
            os.makedirs(ignored)
            with open(os.path.join(ignored, "Ignored.qml"), "w", encoding="utf-8") as fh:
                fh.write('text: I18n.tr("Ignore profile QML")\n')

            keys = set()
            for root in sync._catalogue_qml_roots(store):
                sync._scan_qml(keys, root, include_model_fields=True)

        self.assertEqual(keys, {
            "Open panel", "Pieces", "Choose what this shell shows.",
        })

    def test_hub_registry_and_schema_copy_are_catalogued(self):
        with tempfile.TemporaryDirectory() as hub:
            os.makedirs(os.path.join(hub, "registry"))
            os.makedirs(os.path.join(hub, "schema"))
            os.makedirs(os.path.join(hub, "components", "mouse"))
            with open(os.path.join(hub, "components", "mouse", "buttons.js"), "w", encoding="utf-8") as fh:
                fh.write('function stepText(step, tr) { return tr("Hold %1 down").replace("%1", step.keys); }\n')
            with open(os.path.join(hub, "registry", "summaries.js"), "w", encoding="utf-8") as fh:
                fh.write('var still = {\n    "fonts-icons": "Fonts and the pointer",\n};\n'
                         'function corners(ctx) { return ctx.tr("%1 px corners").replace("%1", 4); }\n')
            with open(os.path.join(hub, "schema", "demo.js"), "w", encoding="utf-8") as fh:
                fh.write('var title = "Demo";\nvar lead = "What this page changes.";\n'
                         'var sections = [{ id: "glass", title: "Glass", missing: "Needs blur" }];\n'
                         'var rows = [{ id: "blur", section: "glass", label: "Blur", detail: "Frosted glass",\n'
                         '    keywords: ["frost"], control: "segmented", actionText: "Open", changeLabel: "Blur strength",\n'
                         '    options: [{ value: "strong", label: "Strong" }] },\n'
                         '    { id: "opts", section: "glass", label: "Options", control: "text", placeholder: "None" },\n'
                         '    { id: "dev", section: "glass", label: "Device", control: "text", placeholder: "/dev/video10" }];\n')

            os.makedirs(os.path.join(hub, "studio", "templates"))
            with open(os.path.join(hub, "studio", "Palettes.js"), "w", encoding="utf-8") as fh:
                fh.write('var list = [{ id: "gold", name: "Gold leaf" }, { name: "art0" }];\n')
            with open(os.path.join(hub, "studio", "templates", "oni.json"), "w", encoding="utf-8") as fh:
                fh.write('{"name": "Oni night", "layers": [{"name": "Moon"}]}')

            keys = set()
            sync._scan_hub_data(keys, hub)

        self.assertEqual(keys, {
            "Gold leaf", "Oni night",
            "Fonts and the pointer", "%1 px corners", "Demo", "What this page changes.",
            "Glass", "Needs blur", "Blur", "Frosted glass", "Open", "Strong", "Hold %1 down",
            "Blur strength", "Options", "None", "Device",
        })

    def test_provider_rows_copy_is_catalogued(self):
        with tempfile.TemporaryDirectory() as wm:
            os.makedirs(os.path.join(wm, "demo"))
            with open(os.path.join(wm, "demo", "schema_anim.json"), "w", encoding="utf-8") as fh:
                json.dump([{"group": "WORKSPACE SWITCH", "key": "wm.demo.anim.mode",
                            "label": "Style", "desc": "How this animation runs",
                            "opts": ["default", "ease_out"],
                            "optLabels": {"default": "Demo default"}},
                           {"key": "", "label": "Key sounds", "ctl": "install",
                            "actionLabel": "Install sound engine"},
                           {"key": "wm.demo.anim.items[leaf=fade].enabled",
                            "label": "Fades (group) \u00b7 enabled", "desc": "All window fading"}], fh)

            keys = set()
            sync._scan_provider_rows(keys, wm)

        self.assertEqual(keys, {"Style", "How this animation runs", "Demo default", "Ease out",
                                "Key sounds", "Install sound engine",
                                "Fades (group) \u00b7 enabled", "All window fading", "Fades"})

    def test_store_environment_selects_catalogue_root(self):
        with tempfile.TemporaryDirectory() as store:
            qml = os.path.join(store, "subshells", "demo", "qml")
            os.makedirs(qml)
            with mock.patch.dict(os.environ, {"RYOKU_STORE_SRC": store}):
                self.assertEqual(sync._catalogue_qml_roots(), [qml])

    def test_store_argument_is_removed_from_command_arguments(self):
        root, args = sync._parse_store_arg(
            ["sync", "--engine", "llm", "--store", "../ryostore"])
        self.assertEqual(root, "../ryostore")
        self.assertEqual(args, ["sync", "--engine", "llm"])


class StoreLinesTest(unittest.TestCase):
    def test_a_subshells_line_and_its_launchers_are_taken(self):
        with tempfile.TemporaryDirectory() as store:
            item = os.path.join(store, "subshells", "demo")
            os.makedirs(item)
            with open(os.path.join(item, "item.toml"), "w", encoding="utf-8") as fh:
                fh.write('summary = "A bar"\ndescription = "Long words nobody sees"\n'
                         '[[provides.launcher]]\ndescription = "A launcher"\n'
                         '[[provides.preset]]\ndescription = "A preset"\n')
            self.assertEqual(sync.store_lines(store), ["A bar", "A launcher"])

    def test_every_kept_store_line_reads_in_every_language(self):
        lines = sync.load_json(os.path.join(sync.APPS, "store-items.json"))
        self.assertIn("Matugen signal bar", lines)
        for lang in ("en", "de", "es", "fr", "hi", "it", "pt_BR", "ru"):
            catalog = sync.load_json(os.path.join(sync.TRANS, lang + ".json"))
            self.assertEqual([s for s in lines if not catalog.get(s)], [], lang)


class GoExtractionTest(unittest.TestCase):
    def test_a_string_split_across_lines_is_one_key(self):
        with tempfile.TemporaryDirectory() as root:
            with open(os.path.join(root, "a.go"), "w", encoding="utf-8") as fh:
                fh.write('i18n.T("Ryoku ships packages, and\\n" +\n\t"every update re-lays them.")\n')
            with mock.patch.object(sync, "GO_ROOTS", [root]):
                self.assertIn("Ryoku ships packages, and\nevery update re-lays them.", sync.extract_keys())


class AppStringsTest(unittest.TestCase):
    def test_an_apps_strings_are_kept_and_its_store_items_are_not(self):
        with tempfile.TemporaryDirectory() as app:
            os.makedirs(os.path.join(app, "content"))
            for rel, text in (("Main.qml", 'text: I18n.tr("Open folder")'),
                              ("main.go", 'i18n.T("Start the machine")'),
                              ("content/Item.qml", 'text: I18n.tr("Someone else\'s plugin")')):
                with open(os.path.join(app, rel), "w", encoding="utf-8") as fh:
                    fh.write(text)
            with open(os.path.join(app, "senses.go"), "w", encoding="utf-8") as fh:
                fh.write('var senses = map[string]string{"Play": "Play\\u0004game"}')
            with open(os.path.join(app, "Screen.kt"), "w", encoding="utf-8") as fh:
                fh.write('Text(tr("Paired phones")); trf("%1\\$d files", count); attr("class")')
            self.assertEqual(sync.app_keys(app), {"Open folder", "Start the machine", "Play\x04game",
                                                  "Paired phones", "%1$d files"})

    def test_the_phones_catalog_adds_only_the_strings_its_code_still_holds(self):
        with tempfile.TemporaryDirectory() as app:
            words = os.path.join(app, "app/src/main/assets/i18n")
            os.makedirs(words)
            with open(os.path.join(app, "Screen.kt"), "w", encoding="utf-8") as fh:
                fh.write('said("%1\\$s is away.", " Saved %s.")')
            sync.write_json(os.path.join(words, "es.json"), {"%1$s is away.": "a", " Saved %s.": "b", "Likes": "c"})
            self.assertEqual(sync.app_keys(app), {"%1$s is away.", "Saved %s."})

    def test_an_app_on_the_lithic_kit_gets_the_kits_words(self):
        with tempfile.TemporaryDirectory() as app:
            with open(os.path.join(app, "go.mod"), "w", encoding="utf-8") as fh:
                fh.write('module ryoku.example\n\n'
                         'require github.com/ryoku-dev/ryoku/docs/lithic/library/go v0.0.0\n')
            keys = sync.app_keys(app)
        self.assertIn("Home", keys)
        self.assertIn("Reset %s", keys)
        with tempfile.TemporaryDirectory() as app:
            with open(os.path.join(app, "go.mod"), "w", encoding="utf-8") as fh:
                fh.write('module ryoku.example\n')
            keys = sync.app_keys(app)
        self.assertNotIn("Home", keys)


class AppExportTest(unittest.TestCase):
    def test_export_writes_only_that_apps_translations(self):
        with tempfile.TemporaryDirectory() as tmp:
            apps, trans, out = (os.path.join(tmp, d) for d in ("apps", "catalog", "out"))
            os.makedirs(apps)
            os.makedirs(trans)
            sync.write_json(os.path.join(trans, "es.json"), {"Open": "Abrir", "Bar": "Barra", "Same": "Same"})
            with open(os.path.join(apps, "phone.json"), "w", encoding="utf-8") as fh:
                fh.write('["Open", "Same"]')
            with mock.patch.multiple(sync, APPS=apps, TRANS=trans, OVERRIDES=os.path.join(trans, "overrides")):
                with mock.patch.object(sys, "argv", ["sync.py", "export", "phone", out, "es"]):
                    with contextlib.redirect_stdout(io.StringIO()):
                        self.assertEqual(sync.main(), 0)
            self.assertEqual(sync.load_json(os.path.join(out, "es.json")), {"Open": "Abrir"})

    def test_export_keeps_the_word_the_app_already_has(self):
        with tempfile.TemporaryDirectory() as tmp:
            apps, trans, out = (os.path.join(tmp, d) for d in ("apps", "catalog", "out"))
            for d in (apps, trans, out):
                os.makedirs(d)
            sync.write_json(os.path.join(trans, "es.json"),
                            {"Ready": "Listo", "Open": "Abrir", "Saved %s.": "Guardado %s."})
            sync.write_json(os.path.join(out, "es.json"),
                            {"Ready": "Lista", " Saved %s.": " Guardado %s.", "Gone": "Ido"})
            with open(os.path.join(apps, "phone.json"), "w", encoding="utf-8") as fh:
                fh.write('["Open", "Ready", "Saved %s."]')
            said = io.StringIO()
            with mock.patch.multiple(sync, APPS=apps, TRANS=trans, OVERRIDES=os.path.join(trans, "overrides")):
                with contextlib.redirect_stdout(said):
                    self.assertEqual(sync.cmd_export(["phone", out, "es"]), 0)
            self.assertEqual(sync.load_json(os.path.join(out, "es.json")),
                             {"Ready": "Lista", " Saved %s.": " Guardado %s.", "Open": "Abrir"})
            self.assertIn("'Ready': the app says 'Lista', the desktop 'Listo'", said.getvalue())
            self.assertIn("kept 1 words", said.getvalue())
            with open(os.path.join(out, "es.json"), "w", encoding="utf-8") as fh:
                fh.write('{"Ready": "Lista"')
            with mock.patch.multiple(sync, APPS=apps, TRANS=trans, OVERRIDES=os.path.join(trans, "overrides")):
                with self.assertRaises(ValueError):
                    sync.cmd_export(["phone", out, "es"])

    def test_export_stops_on_an_app_it_does_not_know(self):
        with tempfile.TemporaryDirectory() as tmp:
            apps, trans, out = (os.path.join(tmp, d) for d in ("apps", "catalog", "out"))
            for d in (apps, trans, out):
                os.makedirs(d)
            sync.write_json(os.path.join(trans, "es.json"), {"Ready": "Listo"})
            sync.write_json(os.path.join(out, "es.json"), {"Ready": ""})
            with open(os.path.join(apps, "phone.json"), "w", encoding="utf-8") as fh:
                fh.write('["Ready"]')
            with mock.patch.multiple(sync, APPS=apps, TRANS=trans, OVERRIDES=os.path.join(trans, "overrides")):
                with self.assertRaises(SystemExit):
                    sync.cmd_export(["fone", out, "es"])
                self.assertEqual(sync.load_json(os.path.join(out, "es.json")), {"Ready": ""})
                # an empty word is no word of the app's
                sync.cmd_export(["phone", out, "es"])
            self.assertEqual(sync.load_json(os.path.join(out, "es.json")), {"Ready": "Listo"})


class CardStudioExtractionTest(unittest.TestCase):
    def test_tr_calls_in_the_apps_typescript_are_catalogued(self):
        with tempfile.TemporaryDirectory() as app:
            def put(rel, text):
                path = os.path.join(app, rel)
                os.makedirs(os.path.dirname(path), exist_ok=True)
                with open(path, "w", encoding="utf-8") as fh:
                    fh.write(text)
            put("src/sections/a.tsx", r"""<Button title={tr("Save")}>{tr('It\'s saved')}</Button>
toast(tr("Ready in %1 minutes", n)); words.tr("Member call");
tr(
  "Across lines",
  n);
tr("Say \"hi\"\nthen \u00e9 \x41 \u{1F600} \uD83D\uDE00");
attr("Not a word"); ctr("Nor this"); $tr("Nor that"); tr(`Template`);
""")
            put("electron/gates.mts", 'reason: tr("Update Ryoku to edit designs here.")\n')
            put("src/vendor/lib/x.ts", 'tr("Vendored")\n')
            put("src/shell/shell.test.tsx", 'tr("In a test")\n')
            put("src/test/helper.ts", 'tr("In a test folder")\n')
            put("src/legacy.js", 'tr("Plain JavaScript")\n')
            put("test/app.test.ts", 'tr("Outside src")\n')
            keys = set()
            sync._scan_app(keys, app)
        self.assertEqual(keys, {"Save", "It's saved", "Ready in %1 minutes", "Member call", "Across lines",
                                'Say "hi"\nthen \u00e9 A \U0001F600 \U0001F600',
                                "Update Ryoku to edit designs here."})

    def test_card_studio_words_reach_the_catalogue(self):
        # the real tree's words, whatever they say today, so no package's wording is pinned here
        app = set()
        sync._scan_app(app, sync.APP_ROOT)
        self.assertTrue(app, "no tr() words under " + sync.APP_ROOT)
        self.assertLessEqual({s for s in app if sync._copy(s)}, sync.extract_keys())


class ShortcutCatalogueExtractionTest(unittest.TestCase):
    def test_bind_row_copy_is_catalogued(self):
        row = '{ID: "shell.launcher", Category: "Shell", Label: "App launcher", Hint: "Open apps", Chord: "SUPER + Space"}'
        self.assertEqual(sync.BIND_FIELD.findall(row), ["Shell", "App launcher", "Open apps"])

    def test_compositor_reasons_are_catalogued(self):
        niri = '"window.pin": {reason: "niri has no pin-window action."},'
        self.assertEqual(sync.BIND_FIELD.findall(niri), ["niri has no pin-window action."])
        hypr = ('var hyprUnhonored = map[string]string{\n'
                '\t"column.first": "Hyprland has no column model.",\n}\n')
        blocks = sync.UNHONORED_MAP.findall(hypr)
        self.assertEqual([v for b in blocks for v in sync.MAP_VALUE.findall(b)],
                         ["Hyprland has no column model."])

    def test_plugin_descriptions_are_catalogued(self):
        roster = '{ID: "hyprglass", Name: "Glass", Desc: "Frosted glass windows.", Repo: "https://x"}'
        self.assertEqual(sync.PLUGIN_DESC.findall(roster), ["Frosted glass windows."])


class LLMUnavailableTest(unittest.TestCase):
    def test_cmd_sync_returns_three_without_writing_catalog(self):
        lang = next(iter(sync.TARGETS))
        with tempfile.TemporaryDirectory() as trans:
            with open(os.path.join(trans, "en.json"), "w", encoding="utf-8") as fh:
                json.dump({"Power limit": "Power limit"}, fh)

            error = urllib.error.HTTPError(
                "https://example.invalid", 402, "Payment Required", email.message.Message(),
                io.BytesIO(b"insufficient credits"))
            stderr = io.StringIO()
            with mock.patch.object(sync, "TRANS", trans), \
                    mock.patch.object(sync, "OVERRIDES", os.path.join(trans, "overrides")), \
                    mock.patch.object(sync, "load_llm_cfg", return_value={"key": "test"}), \
                    mock.patch.object(sync.urllib.request, "urlopen", side_effect=error), \
                    mock.patch("sys.stderr", stderr):
                result = sync.cmd_sync(["--engine", "llm", lang])

            self.assertEqual(result, 3)
            self.assertFalse(os.path.exists(os.path.join(trans, f"{lang}.json")))
            self.assertIn("translation provider unavailable: HTTP 402", stderr.getvalue())


class LanguageTableTest(unittest.TestCase):
    CODES = ["en", "de", "es", "fr", "hi", "it", "pt_BR", "ru"]
    FORMATS = ["ar_SA", "bn_IN", "cs_CZ", "de_DE", "el_GR", "es_ES", "fa_IR", "fi_FI",
               "fr_FR", "he_IL", "hi_IN", "hu_HU", "id_ID", "it_IT", "ja_JP", "ko_KR",
               "ml_IN", "mr_IN", "nb_NO", "nl_NL", "pl_PL", "pt_PT", "pt_BR", "ro_RO",
               "ru_RU", "sv_SE", "ta_IN", "te_IN", "th_TH", "tr_TR", "uk_UA", "vi_VN",
               "zh_CN", "zh_TW"]

    def test_table_and_catalogues_agree(self):
        # every row has a catalog and every catalog has a row
        self.assertEqual([lang["code"] for lang in sync.LANGS], self.CODES)
        files = {n[:-5] for n in os.listdir(sync.TRANS) if n.endswith(".json")}
        self.assertEqual(files, set(self.CODES))

    def test_formats_keep_every_regional_choice(self):
        # the removed languages' formats stay: a format needs no catalog
        with open(sync.LANGS_FILE, encoding="utf-8") as fh:
            self.assertEqual(json.load(fh)["formats"], self.FORMATS)
        self.assertEqual(len(self.FORMATS), 34)
        for kept in ("pl_PL", "ja_JP", "pt_PT"):
            self.assertIn(kept, self.FORMATS)


class GlossaryTest(unittest.TestCase):
    # the short Settings titles a context-blind pass got wrong: a verb for a
    # page about monitors, side effects for software updates, and so on
    SETTINGS_TERMS = ("Displays", "Updates", "Windows", "Sounds", "Power", "Graphics",
                      "Accent", "Focus", "Look", "Recording", "Credits", "Keyring",
                      "Media", "Theme", "Wallpaper", "Shortcuts", "Home")

    def test_settings_titles_have_a_sense(self):
        for term in self.SETTINGS_TERMS:
            self.assertIn(term, sync.SENSE, term)
        self.assertIn("never the verb", sync.SENSE["Displays"])
        self.assertIn("side effects", sync.SENSE["Updates"])

    def test_prompt_carries_senses_and_the_heading_rule(self):
        prompt = sync.build_prompt("German", ["Displays", "Updates"])
        for term in self.SETTINGS_TERMS:
            self.assertIn(f'"{term}": {sync.SENSE[term]}', prompt)
        self.assertIn("noun phrase", prompt)
        for brand in ("Rashin", "RyoStore", "Ryogami"):
            self.assertIn(brand, sync.KEEP)


class OverridesTest(unittest.TestCase):
    def test_overrides_are_written_without_translating(self):
        lang = next(iter(sync.TARGETS))
        with tempfile.TemporaryDirectory() as trans:
            os.makedirs(os.path.join(trans, "overrides"))
            with open(os.path.join(trans, "en.json"), "w", encoding="utf-8") as fh:
                json.dump({"Displays": "Displays", "Keyboard": "Keyboard"}, fh)
            with open(os.path.join(trans, f"{lang}.json"), "w", encoding="utf-8") as fh:
                json.dump({"Displays": "Zeigt an", "Keyboard": "Tastatur"}, fh)
            with open(os.path.join(trans, "overrides", f"{lang}.json"), "w", encoding="utf-8") as fh:
                json.dump({"Displays": "Bildschirme", "Gone": "Weg"}, fh)

            with mock.patch.object(sync, "TRANS", trans), \
                    mock.patch.object(sync, "OVERRIDES", os.path.join(trans, "overrides")), \
                    mock.patch.object(sync, "google_translate_all", side_effect=AssertionError), \
                    mock.patch.object(sync, "llm_translate", side_effect=AssertionError), \
                    mock.patch("sys.stdout", io.StringIO()):
                self.assertEqual(sync.cmd_overrides([]), 0)
                with open(os.path.join(trans, f"{lang}.json"), encoding="utf-8") as fh:
                    got = json.load(fh)

        # the override wins, the rest of the catalog stays, and a string
        # English no longer has is not resurrected
        self.assertEqual(got, {"Displays": "Bildschirme", "Keyboard": "Tastatur"})

    def test_unknown_language_is_refused(self):
        with mock.patch("sys.stderr", io.StringIO()):
            self.assertEqual(sync.cmd_overrides(["xx"]), 2)


class ShippedOverridesTest(unittest.TestCase):
    """The repository's catalogs, which are what ships: every human fix is in
    them, keeps its placeholders, and the wrong senses stay gone."""

    def _overrides(self):
        for lang in sync.TARGETS:
            o = sync.load_json(os.path.join(sync.OVERRIDES, f"{lang}.json"))
            if o:
                yield lang, o

    def test_every_override_is_in_its_catalog(self):
        en = sync.load_json(os.path.join(sync.TRANS, "en.json"))
        for lang, overrides in self._overrides():
            catalog = sync.load_json(os.path.join(sync.TRANS, f"{lang}.json"))
            stale = sorted(k for k, v in overrides.items() if k in en and catalog.get(k) != v)
            self.assertEqual(stale, [], f"{lang}: run `sync.py overrides`")

    def test_overrides_keep_their_placeholders(self):
        for lang, overrides in self._overrides():
            for k, v in overrides.items():
                self.assertEqual(sync._ph(v), sync._ph(k), f"{lang}: {k!r}")

    def test_weather_words_are_translated_everywhere(self):
        # the kairos glance showed English weather words and "%1 in %2" (#1170)
        keys = ("%1 in %2", "Clear sky", "Cloudy", "Fog", "Thunderstorm", "Snow", "Rain")
        for lang in sync.TARGETS:
            catalog = sync.load_json(os.path.join(sync.TRANS, f"{lang}.json"))
            missing = [k for k in keys if k not in catalog]
            self.assertEqual(missing, [], f"{lang}: run `sync.py overrides`")

    def test_settings_titles_are_nouns(self):
        wrong = {("de", "Displays"): "Zeigt an", ("de", "Look"): "Schauen Sie",
                 ("de", "Focus"): "Konzentrieren Sie sich"}
        for (lang, key), bad in wrong.items():
            catalog = sync.load_json(os.path.join(sync.TRANS, f"{lang}.json"))
            self.assertNotEqual(catalog.get(key), bad, f"{lang}: {key}")


class TextOutsideQmlTest(unittest.TestCase):
    """Words held in JSON, scripts and Go that a screen shows through a variable."""

    def test_they_are_extracted_and_half_sentences_are_not(self):
        keys = sync.extract_keys()
        for key in ("Clock island", "Slide vertically", "Names beside pictures", "Niri can't dim windows.",
                    "Three fingers up", "the Arch Linux extra repository", "Authentication prompt"):
            self.assertIn(key, keys)
        for half in ("Niri can't set", "Not installed: the"):
            self.assertNotIn(half, keys)


class LlmTargetTest(unittest.TestCase):
    def test_llm_refuses_a_language_ryoku_does_not_show(self):
        with tempfile.TemporaryDirectory() as gen:
            written = os.path.join(gen, "pl.json")
            with open(written, "w", encoding="utf-8") as fh:
                fh.write("{}")
            with mock.patch.object(sync, "GEN_DIR", gen), \
                    mock.patch.object(sync, "LLM_CFG", os.path.join(gen, "i18n-llm.json")), \
                    mock.patch.object(sync, "llm_translate", side_effect=AssertionError), \
                    mock.patch("sys.stderr", io.StringIO()) as err:
                self.assertEqual(sync.cmd_llm(["pl"]), 2)
            with open(written, encoding="utf-8") as fh:
                self.assertEqual(fh.read(), "{}")
            self.assertIn('llm: Ryoku does not show "pl"', err.getvalue())
            self.assertIn("Choose one of: de, es, fr, hi, it, pt_BR, ru.", err.getvalue())


if __name__ == "__main__":
    unittest.main()
