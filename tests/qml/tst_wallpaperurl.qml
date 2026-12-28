// Wallpaper addresses for file names holding characters that mean something
// inside an address: a literal #, ?, %, a quote, a tab. Each row asks the
// bridge for the address of a real picture, loads it, and checks Qt writes the
// address back unchanged. The pictures are grabbed into $TMPDIR by the test
// itself, so no odd-named fixture is checked in.
//
//   d=$(mktemp -d); TMPDIR=$d QT_QPA_PLATFORM=offscreen \
//     /usr/lib/qt6/bin/qmltestrunner -input tests/qml/tst_wallpaperurl.qml; rm -rf $d
import QtQuick
import QtTest
import Qt.labs.platform as Labs
import "../../ryoku/shell/quickshell/shell/modules/wallpaper" as Wall
Item {
    id: root
    width: 64
    height: 64
    Rectangle {
        id: swatch
        width: 24
        height: 24
        color: "#2fae5d"
    }
    Component { id: frameFactory; Wall.WallpaperFrame {} }
    Component { id: picFactory; Image { width: 16; height: 16 } }
    TestCase {
        id: suite
        name: "WallpaperUrl"
        when: windowShown
        readonly property string folder: {
            const url = String(Labs.StandardPaths.writableLocation(Labs.StandardPaths.TempLocation));
            return url.startsWith("file://") ? url.slice(7) : url;
        }
        // One row per name: every printable ASCII punctuation character except
        // "/", then the shapes a broken rule writes back differently.
        function files() {
            const rows = [
                { tag: "plain", name: "fil47-plain.png" },
                { tag: "tab", name: "fil47-\t.png" },
                { tag: "delete", name: "fil47-\u007f.png" },
                { tag: "space", name: "fil47-two words.png" },
                { tag: "two spaces", name: "fil47-a  b.png" },
                { tag: "accent", name: "fil47-caf\u00e9.png" },
                { tag: "kanji", name: "fil47-\u5199\u771f.png" },
                { tag: "emoji", name: "fil47-\uD83D\uDE00.png" },
                { tag: "percent run", name: "fil47-100%.png" },
                { tag: "encoded percent", name: "fil47-50%25.png" }
            ];
            for (const sign of "!\"#$%&'()*+,-.:;<=>?@[\\]^_`{|}~")
                rows.push({ tag: "sign " + sign, name: "fil47-" + sign + ".png" });
            return rows;
        }
        function init() {
            verify(suite.folder.length > 0, "the temporary folder resolved");
            const swatchImage = grabImage(swatch);
            for (const file of files())
                swatchImage.save(suite.folder + "/" + file.name);
        }
        function frameFor(path, videoPath, revision) {
            const frame = createTemporaryObject(frameFactory, root, { screenName: "eDP-1" });
            verify(!!frame, "the frame object exists");
            const entry = { path: path, revision: revision };
            if (videoPath !== "")
                entry.videoPath = videoPath;
            verify(frame.apply(JSON.stringify({ default: entry })), "the bridge took the frame");
            return frame;
        }
        function test_names_data() {
            const rows = [];
            for (const file of files())
                rows.push({ tag: file.tag, name: file.name });
            return rows;
        }
        function test_names(data) {
            const frame = frameFor(suite.folder + "/" + data.name, "", 3);
            const url = frame.wallpaperUrl;
            // ?v= is the query and nothing else is: one ? in all, the revision
            // behind it, and no # left over to start a fragment.
            compare(url.split("?").length, 2, "one query only: " + url);
            verify(url.endsWith("?v=3"), "the revision is the query: " + url);
            compare(url.slice(0, url.length - "?v=3".length).indexOf("#"), -1,
                "the name carries no fragment: " + url);
            const picture = createTemporaryObject(picFactory, root, { source: url });
            tryCompare(picture, "status", Image.Ready, 3000);
            compare(picture.status, Image.Ready, "the picture decoded for " + data.tag);
            // Backdrop.qml reveals a wallpaper only when image.source == url,
            // so the address has to be exactly what Qt writes back.
            verify(picture.source == url,
                "Qt writes the address back unchanged for " + data.tag + ": " + url);
        }
        function test_a_clip_address_is_encoded_the_same_way() {
            const clip = suite.folder + "/fil47-#3.png";
            const frame = frameFor(clip, clip, 3);
            const url = frame.videoUrl;
            verify(url.length > 0, "a clip gets an address");
            compare(url.indexOf("#"), -1, "a clip name reaches the player whole: " + url);
            compare(url.indexOf("?"), -1, "a clip carries no query of its own: " + url);
        }
        function test_no_wallpaper_has_no_address() {
            const frame = frameFor("", "", 0);
            compare(frame.wallpaperUrl, "");
            compare(frame.videoUrl, "");
        }
    }
}
