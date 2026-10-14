# drawer

[![check](https://github.com/sureffi/drawer/actions/workflows/check.yml/badge.svg)](https://github.com/sureffi/drawer/actions/workflows/check.yml)

A ```dot fence in Claude Code becomes a drawing, in place, as the reply
streams. So does a ```pikchr fence, and an ```svg one.

![a live session](demo/session.gif)

## install

    /plugin marketplace add Sureffi/cyberware.sh
    /plugin install drawer@cyberware

Then ask for a graph. The model writes DOT; you see the picture.

Linux and macOS. Nothing else to install: graphviz, pikchr, resvg, the
type and the painting are all in the binary.

drawer is for kitty and ghostty, the terminals that draw the placeholder
cells a picture lives in. drawer does not ask a terminal what it is: in
any other terminal a picture is a block of empty boxes.

A graph is a picture on every screen that can carry one: the live turn,
through tmux and over ssh, and a background job watched from a window.
A reply is drawn as you watch it stream. Claude Code shows replies in
other places too: a fork's or a subagent's view, a session brought back
with `--resume`, the transcript, a background job attached. A hooks
module draws those, as Claude Code's own `Image`. Hooks modules are early
access in Claude Code: where a build loads them, the module draws those
screens; where it does not, the live turn still draws and those screens
show the fence as source.

Where no picture can reach the screen, the graph is box drawing, which
every terminal draws with its own hand. On Claude Code 2.1.293 that is:

- the module's screens behind tmux or screen. Claude Code draws no
  `Image` there, and refuses the hook's placeholder cells in a module's
  text.
- anything behind mosh, which passes no picture.
- the live turn behind screen, which drawer has no way through.
- a background job watched from behind tmux, screen or mosh: the job
  cannot see the multiplexer that window is in.
- the module's screens in a background job that Claude Code is not forced
  to draw an `Image` in, and its live turn with nobody watching (settings).

A ```pikchr or ```svg fence is a picture or a notice: markup has no box
drawing, so wherever the list above draws box drawing, it is its source
under a notice saying so.

Everywhere else a graph that is not a picture is a notice saying why,
over its source: a DOT syntax error, a layout past the deadline, a tmux
pane that will not pass a picture. `claude -p` into a file or a pipe gets
the fence as the model wrote it: a pipe is text for a program.

## settings

Two environment variables, set for `claude` in `settings.json` or the shell:

    { "env": { "DRAWER_THEME": "/home/me/.config/drawer/theme.dot",
               "DRAWER_TEE":   "/home/me/drawer-deltas.jsonl" } }

- `DRAWER_THEME` names a theme file.
- `DRAWER_TEE` records every payload the hook receives, for `drawer -deltas` to replay.

One of Claude Code's own, for background jobs:

    { "env": { "CLAUDE_CODE_FORCE_TERMINAL_IMAGES": "1" } }

Claude Code draws no `Image` in a background job without it. With it, the
hook leaves a job's fences to the module, which draws them as Claude
Code's `Image`, and Claude Code sends them again when `claude attach` opens
the job in a new window. Without it the hook draws a job's pictures as the
reply streams, for the windows attached to the job then; a window that
attaches later has blank boxes where they were, a job nobody is watching
gets box drawing, and so do the module's screens in a job. A job watched
from behind tmux, screen or mosh gets box drawing either way: the job
cannot see that window's tmux to wrap a picture for it. Under tmux and
screen the module draws box drawing whether it is set or not: forced
there, Claude Code writes a picture tmux does not pass.

`drawer -doctor` prints what this terminal gets and why: what the hook
and the module make of a fence here. The binary the
last session started with is linked at
`~/.claude/plugins/data/drawer-cyberware/drawer`.

## theme

Pictures use Claude Code's own theme: `theme` in `~/.claude/settings.json`,
custom themes included. Nodes take `userMessageBackground` and `text`,
strokes `claude`, edge labels `success`, clusters `inactive` and `subtle`.
What the model coloured itself stays as written. Switching theme repaints
the pictures already drawn, at the next reply.

A theme file is DOT defaults, applied to every graph:

    drawer -show-theme                            # the current theme as DOT; start a file from it
    drawer -theme t.dot -dot g.dot -png out.png   # render a graph with it, no session needed

`themes/tokyonight.dot` and `themes/tokyonight-day.dot` are examples. A file
replaces the theme; anything it leaves out is graphviz's default. `fontname`
may point at a font file (`.ttf`, `.otf`, `.ttc`); otherwise text is set in
the bundled Go Mono. Layout is measured in Courier, so use a monospace face.

## how it works

Claude Code's `MessageDisplay` hook hands a command each piece of an
assistant message before it is displayed and takes back replacement text.
drawer replaces a ```dot fence with the drawing, in a fence labelled
`text`: Claude Code 2.1.280 and later paints an unlabelled fence in one
colour, and `text` is a language its highlighter leaves alone. The
transcript keeps the fence; only the display changes. Pieces arrive split
wherever Claude Code splits them, one process each, so the fence is
reassembled through a state file keyed by message id.

That hook is asked only about the live turn of the main conversation.
`hooks/render.tsx` is a hooks module whose `ui.render` hook, where Claude
Code loads it, is asked about every assistant message, on every screen
Claude Code draws one. Where the hook has drawn, the module is handed the
drawing, finds no fence, and passes it on. Anywhere else it cuts the message at its graph fences, lets Claude
Code draw the prose, and puts each graph where its fence was, as
`drawer -element` draws it. A change of width asks again, and the graph is
drawn again for the new width.

The same module draws lists with rails: a hairline at each level's marker
column, so a wrapped item's lines say which marker they hang from. The
rows come from the binary's `-list` door, wrapped and styled by the same
hand that draws the rail — bold, italic, strikethrough, code in the
theme's suggestion colour, and a link as a real terminal hyperlink,
clickable where the terminal clicks. The hairline is the theme's subtle
colour; a marker inside a fence is code and gets no rail. Where the
binary has no list door, each level falls back to a one-cell column
painted in the theme's user-message background (`drawer -rail`), the
items drawn by Claude Code's own markdown. Both read the theme as Claude
Code resolves it — a custom theme's overrides move the rails with it.

`SessionStart` finds the binary or puts one in place, and hands the model
one line: a ```dot fence draws in place. Without the line the model writes
mermaid.

Layout is graphviz, compiled to WebAssembly and embedded
(`goccy/go-graphviz`). A layout takes about a millisecond.

A ```pikchr fence is pikchr's: its C, compiled to WebAssembly, answers SVG,
and its black is put in the theme — type in the node text colour, every
other line in the node stroke. A ```svg fence is that SVG itself, painted
as written. One painter serves both: resvg, compiled to WebAssembly, the
type in Go Mono, or the theme's font file where it names one. 16 pixels of
an SVG's text are one glyph a cell, so a picture is its width over 9.6
pixels in columns. Both blobs run on the wazero graphviz runs on, in this
process, loaded only when such a fence is drawn. Their machine code is
kept in `~/.cache/drawer/wasm` (`~/Library/Caches` on macOS): measured on
a Ryzen 7 5800X, a process that draws an svg fence takes 0.7 s the first
time a version compiles it and 66 ms after, a pikchr 0.8 s and 84 ms, and
a dot fence's 29 ms is what it was.

Pictures are painted in the binary from graphviz's own drawing operations,
with the bundled Go Mono at the size that puts one glyph in one cell. The
PNG itself rides in kitty graphics escapes, in the 4096-character chunks
Claude Code sends its own pictures in, written down the parent's tty one
chunk to a write, because Claude Code strips graphics escapes out of hook
output. A terminal that does not take the picture by the hook's deadline,
slow or stopped, gets a notice instead.
The bytes are in the escape, so a terminal across ssh draws them. The
terminal shows the image in Unicode placeholder cells, which ride through
Claude Code as ordinary text. Under tmux each chunk is wrapped in tmux's
passthrough, once for every tmux between claude and the terminal, and
`allow-passthrough` is set to `all` for the pane claude is in: on `on`,
tmux drops a picture sent while its pane is not on screen. tmux 3.3 has no
`all`, and there it is set to `on`.

The module needs none of that: it hands Claude Code the PNG as an `Image`.
Claude Code draws one outside tmux and screen, and in a background job only
where `CLAUDE_CODE_FORCE_TERMINAL_IMAGES` is set. Everywhere else, under
mosh, and in a job watched from behind tmux, screen or mosh, the module
draws box drawing.

A graph wider than the window is laid out top-down instead, where that
keeps more of its type. A picture is at most 255 cells and 4096 pixels
each way and 2 MiB: a graph bigger than that at its width is drawn
smaller, in type smaller than the text around it, and one that would be
under four columns that way is a notice. A terminal that does not
report its cell size is taken to have kitty's stock 9x20; kitty and
ghostty fit a picture to its cells either way, so only the type size can
be off. In box drawing a graph taller than 120 rows is not drawn; the
source shows under a notice saying why. A fence labelled `dot` or
`graphviz` is drawn, and so is an unlabelled fence that opens with
`digraph {` or `graph {`; so is a fence labelled `pikchr` or `svg`. Other
fences pass through untouched. A graph is drawn as soon as graphviz reads
it whole and an svg as soon as its root element closes, before the
closing ``` arrives; a pikchr has no such moment, and is drawn at its
closer.

## known wrong

- A drawing the hook made is correct at the width it was drawn for. Claude
  Code re-wraps hook output on resize without asking again, so it shreds
  narrower and comes back when the window does. The module's drawings are
  drawn again at the new width.
- Where a Claude Code build does not load hooks modules, a fork's or a
  subagent's view, `--resume` and a background job show every fence as
  source.
- Under tmux or screen, a graph the module draws is box drawing: Claude Code
  draws no `Image` there, and forced, it writes one tmux does not pass.
  Under tmux the hook's pictures still come through, but for a pane whose
  own `allow-passthrough` is off, which drawer leaves alone: there each
  graph is a notice over its source. Under screen the hook's graphs are
  box drawing too; nothing under screen has been measured. Under mosh
  every graph is box drawing: mosh passes no picture, and is found by
  mosh-server among claude's parents or the tmux client's.
- In a background job without `CLAUDE_CODE_FORCE_TERMINAL_IMAGES`, the
  hook's pictures are blank boxes in a window that attaches after they were
  drawn, and the module's screens are box drawing (settings).
- A background job's drawing is picked for the windows attached to it when
  it is drawn, and a window behind tmux, screen or mosh is told from the
  others by its environment and its parents. A window that attaches is
  sent what was drawn, and nothing is drawn again for it (measured, Claude
  Code 2.1.293): one that attaches later from behind one of them gets a
  blank box where a forced job's picture is, and the picture's bytes in
  tmux's status line.
- A graph too big for 255 cells or 4096 pixels at its width is drawn
  smaller, and its type is smaller than the text around it.
- macOS runs the whole test suite in CI, but a runner has no terminal, so
  the terminal path on a Mac is unverified, and so is how it reads
  claude's environment and the processes watching a background job. Where
  it reads no terminal the hook leaves the fence as it came, and where it
  reads no window it draws at 100 columns.
- A session keeps the plugin version it started with. After an update,
  sessions already running draw with the old version until they end.
- Installed mid-session and reloaded with `/reload-plugins`, `SessionStart`
  does not fire, so the model is not told about the hook until a new session.
  A ```dot fence it writes anyway is drawn.
- A ```pikchr that names black as a colour is drawn in the theme, as one that
  names no colour is: pikchr writes both the same.
- A ```svg fence is painted in the colours it names, and the theme does not
  reach it: black on a dark terminal is black on black. Its text is Go Mono
  whatever family it names.
- Text is Go Mono. Characters it lacks, CJK and emoji among them, draw as
  the replacement character. Box drawing still shows them.
- A theme switch repaints at the next reply, not at the switch. A theme that
  changes the type changes the layout, and a picture that no longer fits its
  old cut is left as it was.
- Claude Code's `auto` theme draws dark. The hook cannot ask the terminal.
- The stock palettes are copied from Claude Code 2.1.257 and drift when
  Claude Code changes them.
- A fence under a list item is drawn at the window's width less its indent.
  What Claude Code actually gives it is unmeasured.

## developing

    git clone https://github.com/sureffi/drawer && cd drawer
    scripts/check.sh
    claude --plugin-dir /path/to/drawer

`--plugin-dir` loads the checkout as it stands, the module included, and
in that session it stands in for an installed drawer. A checkout with
`bin/drawer` built runs that binary, linked, so what `scripts/check.sh`
rebuilds is what the next reply runs. One without it gets a binary in its
data directory at `SessionStart`: the release binary downloaded, or a
`go build`.

The checkout carries no marketplace. An install comes from the shelf's,
Sureffi/cyberware.sh, which names the release zip.

`scripts/check.sh` is every check in one command: build, vet, a vet
cross-compiled for macOS, the import graph held to a table and box drawing
to the one file that draws it, the tests under `-race`, the theme files
painted, the plugin manifests and wrapper, the module's door, two pictures
to PNG, and recorded hook streams replayed. Where `claude` is on the PATH
it also validates the hooks and runs the module's laws in `tests/` with
`claude plugin test`. CI runs it on Linux and macOS on every push.

Offline, without a session:

    ./bin/drawer -dot FILE -png OUT [-cell 10x24] [-width 100]   # the picture, to a file
    ./bin/drawer -pikchr FILE -png OUT                           # the same, for a pikchr
    ./bin/drawer -svg FILE -png OUT                              # and for an SVG
    ./bin/drawer -deltas FILE [-width 100]                       # replay a recorded turn; nonzero if damaged
    ./bin/drawer -element -cols 80 [-tag pikchr|svg] < FILE      # the module's drawing, as JSON
    ./bin/drawer -context                                        # the line the model is handed
    ./bin/drawer -doctor                                         # what this terminal gets and why

`DRAWER_TEE` records a live session as a `-deltas` fixture. A replay draws
what the hook draws in a window — the picture, cut for kitty's stock cell,
its escapes written down a pipe and read back — and checks that prose
outside a fence comes back byte for byte, every fence comes back untouched
or as one drawn block that fits its width, and the stream shows and paints
what the whole reply handed over at once would, but for the name each
picture goes by.

`scripts/drawer` holds the plugin's three doors: `session` and `hook` for
the command hooks, `element` for the module. Each runs its own version's
binary, the first that is there: a checkout's `bin/drawer`; the one shipped
in the release zip; one downloaded at `SessionStart`, checked against the
sha256 pinned in the script; or one built with `go build`. An organisation
that can only point a marketplace at git gets the download. Every version
shares the data directory, and a session keeps the version it started with,
so a downloaded or built binary is named for its version, and no version
runs another's.

`scripts/release.sh VERSION` builds the four binaries, pins their sums into
the wrapper, zips the plugin, commits, tags, pushes and creates the GitHub
release, then prints the shelf entry: drawer's plugin entry for
Sureffi/cyberware.sh's marketplace, the zip's url and sha256 in it. The
release reaches an install when the shelf lands that entry.

`scripts/blobs.sh` builds the two blobs again from source: pikchr at the
check-in it pins, and `blobs/resvg` at the versions its `Cargo.lock`
pins. Each blob's package has a `SOURCE` line, the blob's sha256 and the
commit it came from, and `scripts/check.sh` holds the blob to it. The
toolchain is clang with wasi-libc, and cargo with the wasm32 target; the
script's head says what each takes.

The tree, one binary and twelve packages, every import pointing down:

    cmd/drawer/          the binary
    internal/drawer      the flags, the hook wire, what a fence becomes where, the wall, the ledger
    internal/pixel       the picture: the themed drawing, the painter, the cut, the send, the placeholders; markup's cut
    internal/pikchr      the PIC language to SVG: pikchr's C in wasm
    internal/svg         the painter for markup: resvg in wasm
    internal/wasm        the host both run on: wazero, its machine code kept on disk
    internal/theme       Claude Code's theme, and a theme file
    internal/cells       box drawing, behind the wall: edges routed on the grid, clusters framed
    internal/notice      why there is no picture, drawn over the source
    internal/fence       a fence in, a drawing or the same bytes out
    internal/layout      graphviz: the one door, its drawing as data, the scale to cells
    internal/grid        a row of terminal cells, and what text costs in one
    internal/term        the parent's terminal: how big it is, where its output goes
    hooks/               the hook table, and the module that draws where no hook is asked
    blobs/resvg/         the shim resvg is built into a blob from
    scripts/             the hooks, the checks, the release, the blobs
    themes/              two theme files to start from
    demo/                the session the README shows, and how it was made
    testdata/            two graphs, a pikchr, an SVG, and the recorded hook streams
    tests/               the module's laws

Windows does not build; the hook wire is Unix.

## license

MIT. The embedded graphviz is under the Eclipse Public License 1.0, pikchr
under the Zero-Clause BSD licence, resvg and the crates in its blob under
MIT, Apache-2.0, BSD and zlib licences, and the embedded Go Mono under the
Go project's licence; a built binary redistributes them all. NOTICE has
the details.
