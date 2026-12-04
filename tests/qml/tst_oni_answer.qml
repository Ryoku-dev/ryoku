import QtQuick
import QtTest
import "../../ryoku/shell/quickshell/shell/modules/oni"

TestCase {
    name: "OniAnswer"
    when: windowShown
    width: 300
    height: 400

    OniAnswer { id: answer; width: 200 }

    function test_formattingAndWrapping() {
        answer.content = "## Result\n- **Primary action:** Finished\n- `" + "longword".repeat(40) + "`";
        verify(answer.text.indexOf("<b>Primary action:</b>") >= 0);
        verify(answer.text.indexOf("• ") >= 0);
        verify(answer.text.indexOf("<tt>") >= 0);
        verify(answer.implicitHeight > answer.font.pixelSize * 3);
        verify(answer.paintedWidth <= answer.width + 1);
    }
    function test_fencedCode() {
        answer.content = "Run:\n```sh\nprintf '<ok> **text**'\n```";
        verify(answer.text.indexOf("```") < 0);
        verify(answer.text.indexOf("<tt>printf '&lt;ok&gt; **text**'</tt>") >= 0);
        verify(answer.text.indexOf("<ok>") < 0);
    }
    function test_untrustedMarkupIsText() {
        answer.content = '<img src="https://example.invalid/pixel">';
        verify(answer.text.indexOf("<img") < 0);
        verify(answer.text.indexOf("&lt;img") >= 0);
    }
}
