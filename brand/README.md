# Harbinger's brand

The mark, Reaper, is an H whose crossbar is a scythe blade, reaching past the right stem. A harbinger is the sign that
comes before the thing itself; the mark is the letter and the omen at once. The full guide, with every rule drawn, is
the docs' Brand section (`docs.useharbinger.com/brand`). These are the files.

| File                       | What                                                                     |
| -------------------------- | ------------------------------------------------------------------------ |
| `harbinger-mark-*.svg`     | The mark alone.                                                          |
| `harbinger-wordmark-*.svg` | The mark as the H of Harbinger. The default wherever the name appears.   |
| `harbinger-lockup-*.svg`   | The mark beside the whole word, for where the mark as the H reads wrong. |
| `harbinger-app-icon.svg`   | The bone mark on a void tile with rounded corners, for app icons.        |
| `harbinger-favicon.svg`    | The mark hinted to 16 pixels, void, or bone in a dark theme.             |

Each comes in `void` (`#0b0a0c`), for light grounds; `bone` (`#ece6da`), for dark ones; and `blood` (`#c42b1f`), the
accent, for a single mark used sparingly.

## Using them

- **Clear space**: keep the gap between the H's stems (about half the mark's height) clear on every side.
- **Minimum sizes**: the mark 16 pixels (5 mm in print), the wordmark 18 pixels tall (20 mm wide), the lockup 20 pixels
  tall (25 mm wide). Below 24 pixels, use the favicon's hinted drawing.
- **One color, as drawn**: never stretch, recolor outside the palette, add shadows, glows or gradients, or turn the
  blade.

In code, use the design system's `LogoMark` and `Wordmark` (`@harbinger/ui`), which draw the same shapes in the text's
color. The letters are Cormorant Garamond Bold, outlined, under the SIL Open Font License.

The name and the marks are Flagon, Inc.'s trademarks, whatever the code's license: see [TRADEMARKS.md](../TRADEMARKS.md).
