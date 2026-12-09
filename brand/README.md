# Harbinger's brand

The mark, Reaper, is an H whose crossbar is a scythe blade: a crescent that leaves the left stem with a deep heel,
sweeps up past the right one and hooks down to a needle tip, one nick in its edge. A harbinger is the sign that comes
before the thing itself; the mark is the letter and the omen at once. The full guide, with every rule drawn, is
the docs' Brand section (`docs.useharbinger.com/brand`). These are the files.

| File                          | What                                                                                   |
| ----------------------------- | -------------------------------------------------------------------------------------- |
| `harbinger-mark-*.svg`        | The mark alone.                                                                        |
| `harbinger-lockup-*.svg`      | The mark beside the name, on one baseline. Wherever the name is a logo.                |
| `harbinger-lead-lockup-*.svg` | The mark as the name's H, a lead letter, the A clear of its blade. Display sizes only. |
| `harbinger-app-icon.svg`      | The acid mark on a void tile with rounded corners, for app icons.                      |
| `harbinger-favicon.svg`       | The mark hinted to 16 pixels on its tile: acid on void, void on acid in a dark theme.  |

Each comes in `void` (`#0b0a0c`), for light grounds; `bone` (`#ece6da`), for dark ones; and `acid` (`#c6ff3d`), the
signal, for void grounds only. The lead lockup comes in `void` and `bone`.

## Using them

- **Clear space**: keep the gap between the H's stems (about two fifths of the mark's height) clear on every side.
- **Minimum sizes**: the mark 16 pixels (5 mm in print), the lockup set at 18 pixels (26 mm wide). Below 24 pixels,
  use the favicon's hinted drawing. The lead lockup is for display sizes only: a cap height of 24 pixels or more (about
  30-pixel type); smaller, use the lockup.
- **One color, as drawn**: never stretch, recolor outside the palette, add shadows, glows or gradients, or turn the
  blade.

In code, use the design system's `LogoMark` and `Wordmark` (`@harbinger/ui`), which draw the same shapes in the text's
color; `Wordmark`'s `lead` sets the lead lockup. The name is "HARBINGER" in Big Shoulders ExtraBold capitals, outlined in these files, under the SIL Open Font
License.

The name and the marks are Flagon, Inc.'s trademarks, whatever the code's license: see [TRADEMARKS.md](../TRADEMARKS.md).
