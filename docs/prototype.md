# Design prototype

The visual direction and screen designs this version was built from:

**https://claude.ai/code/artifact/aa4bae7d-3799-45ca-a16b-3cb612096ec0**

It covers the thesis, the four experience bands, six screen designs, three app
icon directions, the privacy rules and the palette.

## Palette as implemented

Defined in `Sources/DesignSystem/Theme.swift`.

| Token | Hex | Role |
|---|---|---|
| Asphalt 900 | `#15171A` | Page ground |
| Asphalt 700 | `#23272C` | Cards |
| Asphalt 600 | `#2E333A` | Hairlines, empty bars |
| Maple brick | `#D4832F` | Accent, peak bars, own lane |
| Brick deep | `#A85C21` | Secondary accent |
| Maple red | `#C2412B` | Hazard only |
| Lane paint | `#E8E4DC` | Primary text |

Band colours are semantic and kept separate from the accent, so a band is never
mistaken for a button: Learning `#E0A33A`, Building `#C9A24B`,
Established `#5E9B7A`, Seasoned `#3E8C64`.

The app forces `.preferredColorScheme(.dark)`. Asphalt is the design, not a
system preference — this app is looked at behind a windshield, frequently at
night.

## Not yet built from the prototype

- The amber brick road launch animation.
- The route drawn as brick on the map.
- An app icon. Three directions are sketched; none is drawn.
