# GDScript in this repository

From Godot's own GDScript style guide and its page on exporting for the web
([SOURCES.md](SOURCES.md)). Rules marked [error] fail `make check`; the rest are
for the review.

## Names

| What | How | Example |
| --- | --- | --- |
| Files, folders | `snake_case` | `star_field.gd` |
| Classes, nodes, enums | `PascalCase` | `class_name StarField` |
| Functions, variables, signals | `snake_case` | `func catch_star()` |
| Constants, enum members | `CONSTANT_CASE` | `const MAX_LIVES := 3` |
| Private functions and variables | a leading underscore | `var _rng` |

- A signal is named in the past tense: `star_missed`, not `miss_star`.
- A boolean reads as a claim: `is_over`, `has_shield`.

## Types

- Every variable, argument and result has a type. [error]
- `:=` where the type is on the same line (`const FLOOR := 660.0`), else spell it
  (`var score: int = 0`).
- Arrays name what they hold: `Array[Vector2]`.
- A call or a property must exist on the variable's own type, so a node gets its
  real one: `var bar: ProgressBar = $Bar`, not `Node`. [error]
- An unused variable goes, or starts with an underscore when a callback must
  take it. [error]

## Order in a file

1. `class_name`, `extends`, then a `##` comment that says what the script is for
2. signals, enums, constants
3. `@export` variables, other variables, `@onready` variables
4. `_init`, `_ready`, `_process`, `_physics_process`, other callbacks
5. the rest of the functions, public before private

## Format

- Tabs indent. Lines stay under 100 characters, better under 80.
- Two blank lines between functions, one inside them to separate steps.
- `and`, `or`, `not`, never `&&`, `||`, `!`. Double quotes.
- `##` documents a class or function; `#` explains why.

## Time and frames

- `_process(delta)` runs once a frame and `delta` differs each time. Multiply every
  speed by it.
- What must hit exactly, such as fast things against thin ones, is worked out from
  where it was to where it is, not only where it is now.
- Input that starts something once uses `is_action_just_pressed`; movement uses
  `get_axis`.

## Nodes and scenes

- Signals go up, calls go down: a child never looks for its parent.
- Reach a child with `@onready var _label: Label = $Score`, once, not each frame.
- Free what you add: `queue_free()`.
- A script and its `.uid` file stay together in Git.

## In the browser

- Only the Compatibility renderer works (WebGL 2.0).
- This build has no threads, so a server needs no special headers.
- Sound plays as samples: audio effects, reverb and sound made in code don't work.
- Browsers hold sound, full screen and catching the mouse until a key or click.
  Full screen starts inside `_input`, not from a check in `_process`.
- The game pauses in a tab nobody looks at: `_process` stops.
- HTTP, WebSocket (as a client) and WebRTC work. Other sockets don't.
- `user://` is the browser's storage: a private window forgets it.
