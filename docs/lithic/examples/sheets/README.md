# Design sheets

| Sheet | Pattern | Render path |
|---|---|---|
| [Fleet](fleet.html) | [List pane and work pane](../../layout.md#the-list-pane) | `media/sheet-fleet.png` |
| [Now](now.html) | [Now board](../../layout.md#the-work-pane) | `media/sheet-now.png` |
| [Draft](draft.html) | [Draft columns and aside](../../layout.md#the-work-pane) | `media/sheet-draft.png` |
| [Settings](settings.html) | [Full settings page](../../layout.md#full-pages) | `media/sheet-settings.png` |
| [Memento](memento.html) | [Dialog flow](../../layout.md#overlays-and-the-escape-stack) | `media/sheet-memento.png` |
| [Tile](tile.html) | [Compact class](../../layout.md#size-classes) | `media/sheet-tile.png` |
| [Becoming](becoming.html) | [Resource work pane](../../layout.md#the-work-pane) | `media/sheet-becoming.png` |

## Interaction study

[Open the before/after study](interaction.html) in a browser. It uses the
Ryoport settings sheet's controls and demo data, not a copy of the Hub.
The baseline is a comparison of patterns, not a claim about the shipped app.

| Try | Before | After |
|---|---|---|
| Find **Connections** | Settings for all categories run down a single sheet. | The index chooses one page with its own heading and scroll. **More options** opens next to its trigger, not in another view. |
| Toggle **Check on launch** | The value changes immediately. | The knob moves independently of its fill, the row stays in place and a placard names the change with Undo. |
| Open **Review keys** and press Escape | The dialog appears and closes without travel. | It enters above a scrim, leaves faster and returns focus to the same button. |

Both sides support keyboard input. Try the study in Light and Dark, and turn
on **Reduce motion** to check that the layout, focus, and Undo still work
without transitions. The browser setting is also respected.

See the [dark navigation comparison](../../media/sheet-interaction-dark.png),
the [light disclosure comparison](../../media/sheet-interaction-light.png),
and the [motion recording](../../media/sheet-interaction-motion.mp4).

To run it locally from the checkout:

```sh
python3 -m http.server 4183 --bind 127.0.0.1 --directory docs/lithic
```

Then open <http://127.0.0.1:4183/examples/sheets/interaction.html>.

## Motion study

Open the [side-by-side motion study](overlay-motion.html) from the same
server. Use **Slow motion** to see the intermediate outlines and **Reduce
motion** to check the same controls without travel. All changes stay on the
page.

| Study | What to try |
|---|---|
| Side drawer | Open and close both. The After edge pulls inward on close without forming points at the cuts. |
| Dropdown | Open and close both, then use **Simulate bottom edge** to see the same reveal upwards. |
| Dialog | Compare both, or use either **Review key** button. Press Escape mid-open to see the After dialog return to its exact opener. |
| List selection | Choose different rows quickly. Compare the immediate change with one flowing highlight that follows the latest selection. |

Open [Slider and loaders](control-motion.html) from the motion study:

| Study | What to try |
|---|---|
| Volume | Drag in both directions with **Slow slider motion** on. One continuous track swells behind the moving value, without ticks or a separate thumb. |
| Waiting loader | Choose **Run loaders**. A masked lobe wraps inside a shifting, chamfered seal. Use it only while work is pending and no percentage is known. |
| Measurable progress | Choose **Advance progress**. The blade flexes without passing the reported value, then settles to an 8 px chamfer. |

With system reduced motion enabled, the slider and progress blade snap to
the reported value and the waiting seal stays still. See the
[motion rules](../../motion.md) for the design and behavior contract.
