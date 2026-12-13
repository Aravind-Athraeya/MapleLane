# Maple Lane

Roads repeat themselves. The same intersections, the same hours, the same
mistakes. Maple Lane makes that history visible before you drive into it, and
lets drivers tell each other how much practice they have had.

It is two things on top of a map:

1. **Collision history** for the roads you actually drive. Not how busy a road
   is, which every map app already shows, but how often people crash on it and
   when.
2. **A digital learner plate.** Britain and Australia put an L on the back of
   the car. It helps everyone: experienced drivers leave more room, and the
   learner is forgiven for the mistakes learners make. Ontario has graduated
   licensing but no visible signal. Maple Lane is that plate, made mutual.

## Repository layout

| Path | What it holds |
|---|---|
| [`ios/`](ios/) | The iOS app. SwiftUI, Clean Architecture, 36 domain tests |
| [`android/`](android/) | The Android app. Jetpack Compose, three Gradle modules, 45 unit tests |

Both run the same domain model, the same scoring, and the same privacy rules.
Start with [`ios/ARCHITECTURE.md`](ios/ARCHITECTURE.md) for how the layering
works; [`android/README.md`](android/README.md) covers where the two builds
differ.

## Status

Version 0.2.0. The app builds, runs and is tested, but is not yet usable in a
car: there is no GPS, no server, and every collision figure is an invented
placeholder. The intersections are real Hamilton locations and the hourly
distribution matches the real weekday afternoon peak, but the counts are not
official records, and every screen showing one says so.

The next step that matters most is real Ontario collision data. Collision
history is the half of the product that works with zero other users, so it is
what has to carry the app until a network of drivers exists.

## Privacy rules

These are not preferences. They are the reason anyone would turn this on.

- **No identity, ever.** No name, no licence number, no plate, no vehicle. The
  app never asks, so it cannot leak them.
- **Bands out, numbers in.** You see your exact score. Everyone else sees one
  of four words. A number invites ranking; a band invites space.
- **Only while moving.** Position is broadcast while you drive and nowhere else.
- **Learners gain, not lose.** Declaring G1 earns more room from everyone
  around you. If the signal ever costs a learner something, the design failed.

The second rule is enforced by the type system rather than by discipline. See
the privacy section of [`ios/ARCHITECTURE.md`](ios/ARCHITECTURE.md).
