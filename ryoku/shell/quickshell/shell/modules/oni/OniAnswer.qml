import QtQuick
import Lithic

Label {
    id: root
    property string content: ""

    function format(value) {
        const escaped = String(value || "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
        let code = false;
        return escaped.split("\n").map(line => {
            if (/^\s*```/.test(line)) { code = !code; return ""; }
            if (code) return "<tt>" + line + "</tt>";
            const heading = /^\s{0,3}#{1,6}\s+/.test(line);
            line = line.replace(/^\s{0,3}#{1,6}\s+/, "");
            line = line.replace(/^(\s*)[-*+]\s+/, "$1• ");
            line = line.replace(/`([^`\n]+)`/g, "<tt>$1</tt>");
            line = line.replace(/\*\*([^*\n]+)\*\*/g, "<b>$1</b>");
            line = line.replace(/__([^_\n]+)__/g, "<b>$1</b>");
            return heading ? "<b>" + line + "</b>" : line;
        }).join("<br>");
    }

    text: format(content)
    textFormat: Text.StyledText
    typeRole: "body"
    wrapMode: Text.WrapAtWordBoundaryOrAnywhere
    elide: Text.ElideNone
}
