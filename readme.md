# potter

A scratch pad in the terminal: write markdown, see it rendered as you type,
and never lose a note — everything is autosaved as a draft until you give it
a name.

## Install

With Go 1.27 or newer:

```
go install github.com/ArnabChatterjee20k/potter@latest
```

That puts `potter` in Go's bin folder (`%USERPROFILE%\go\bin` on Windows,
`~/go/bin` elsewhere); make sure it's on your PATH. While the repository is
private, Go needs to be told so, and git needs access to it:

```
go env -w GOPRIVATE=github.com/ArnabChatterjee20k/*
```

Or download a ready-made program from the
[releases](https://github.com/ArnabChatterjee20k/potter/releases) page
(`gh release download -R ArnabChatterjee20k/potter` while it's private),
unpack it and put `potter` (`potter.exe` on Windows) in a folder on your PATH.

`potter --version` shows which version you have.

## Use

```
potter                                     # new untitled note
potter notes.md                            # open (or start) a file, relative to where you run it
potter ~/notes/todo.md                     # ~ is your home folder
potter https://example.com/notes.md        # read a file from the web
potter https://github.com/o/r/blob/main/README.md   # GitHub links open the raw file
```

Named notes are saved in the folder you run potter from. From a checkout,
`go run .` works in place of `potter`.

## Keys

| Key | Does |
|---|---|
| ctrl+s | save (asks for a name the first time) |
| ctrl+p | switch between the rendered view and the raw text |
| ctrl+k | open / close search |
| ctrl+z | undo |
| ctrl+y or ctrl+shift+z | redo |
| esc | open the command line |
| alt+v | paste an image from the clipboard |
| ctrl+c | quit (the draft is saved first) |

On a Mac, cmd works in place of ctrl (cmd+s, cmd+p, cmd+k, cmd+z) in terminals that
pass it through: kitty, Ghostty, WezTerm, or iTerm2 with "Report keys using CSI u"
turned on. Terminal.app keeps cmd for itself, so use ctrl there.

## Commands

Press esc, type a command, then enter. A leading `/` also works (`/goto 12`).

| Command | Does |
|---|---|
| `w` | save |
| `p` | switch between rendered and raw |
| `goto 12:5` | go to line 12, character 5 (`goto 12` = start of the line, `12:5` for short) |
| `open <file or URL>` | open a file (relative to where potter runs, `~` for home) or download an http(s) URL; the current note's draft is saved first |
| `undo` (or `u`), `redo` | same as ctrl+z / ctrl+y |
| `paste` | paste an image from the clipboard (see Images) |
| `serve` | open the note in your browser, updating live as you type (`serve stop` ends it) |
| `instruction` | a help page with all of this (also `help` or `?`); ↑/↓ scroll, esc closes |
| `q` | quit |

esc again closes the command line.

## Writing

- The note is shown **rendered while you type**. The `▍` marks where the cursor is.
  ctrl+p shows the raw text with a normal cursor; typing works the same in both.
- Headings are styled by level (a terminal can't change font size):
  `#` is a coloured bar in capitals, `##` pink and underlined, `###` blue.
- Code blocks are syntax highlighted. Blocks without a language (` ``` ` on its
  own) get one guessed from their contents; tag them (` ```python `) to be sure.

### Images

An image on a line of its own is shown as a card in the rendered view:

```markdown
![a cat](cat.png)
![logo](https://example.com/logo.png)
```

**Pasting an image**: copy a picture (or an image file in Explorer/Finder),
then press **alt+v** or run `:paste`. It's saved as `images/paste-<time>.png`
next to the note and `![](images/paste-….png)` is inserted at the cursor.
ctrl+v does the same in terminals that pass it to the app, and pastes text as
usual when there's no image. (Windows Terminal keeps ctrl+v for its own text
paste, so use alt+v there.) On Linux this needs `wl-clipboard` or `xclip`.

```
╭──────────────────────────╮
│ image  a cat on the sofa │
│ cat.png                  │
│ PNG · 640×480 · 8 KB     │
╰──────────────────────────╯
```

The card shows the alt text, where the picture is, and for a local file its
type, size and file size (or "not found"). In terminals with clickable links
(Windows Terminal, iTerm2, kitty, WezTerm …) ctrl+click the path to open the
picture in your image viewer, or a web image in the browser. Pictures aren't
drawn in the terminal; `:serve` shows them properly in the browser.

Paths are relative to the note's folder (or, for a note opened from the web,
its URL). Web images aren't downloaded for the card. Images in the middle of
a sentence stay as text.

### Diagrams

` ```mermaid ` blocks are drawn as box diagrams: flowcharts (`graph` /
`flowchart`, any direction), sequence diagrams and ER diagrams.

````markdown
```mermaid
graph LR
A[Start] --> B{Ok?}
B -->|yes| C[Done]
```
````

```
┌───────┐     ┌─────┐      ┌──────┐
│ Start ├────►│ Ok? ├─yes─►│ Done │
└───────┘     └─────┘      └──────┘
```

A diagram that can't be drawn shows its source with the reason above it.
Drawing uses [mermaid-ascii](https://github.com/AlexanderGrooff/mermaid-ascii).

### Opening from the web

`go run . <URL>` or `:open <URL>` downloads the file into a **new note**
titled `<name> (from web)`; nothing is sent back to the site, and ctrl+s saves
a copy locally under the same name (`notes.md`, `data.json`, …). Links to a
file's page on GitHub (`github.com/…/blob/…`) and gists are turned into the
raw file. PDFs and Word files are imported like local ones, and images written
relative to the note load from the same site. Downloads time out after 20
seconds and are limited to 10 MB.

### Undo

Undo goes back a word at a time: a version is kept each time you finish a
word (type a space or enter after it), after a second's pause in typing, and
before and after a paste or a bigger delete (ctrl+u, ctrl+w), so those undo
in one step. Typing after an undo drops what you could have redone. The last
200 versions are kept; opening another note starts a fresh history.

## Other file types

The rendered view follows the file's type (raw text is always one ctrl+p away):

| File | Shown as |
|---|---|
| `.md` and untitled notes | rendered markdown |
| `.json` | highlighted; invalid JSON gets a warning with the line:char of the problem; minified JSON is pretty-printed |
| `.csv`, `.tsv` | a table |
| code and config (`.go`, `.py`, `.yaml`, `Dockerfile`, …) | highlighted by its type |
| anything else (`.txt`, …) | plain text |

**PDF and Word (`.docx`) files are imported**: opening one makes a new note with
its text as markdown (Word headings, lists, bold/italic and tables carry over;
a PDF only has text, so paragraphs are guessed from the spacing). ctrl+s offers
to save it as `<name>.md`. The original file is never changed. Scanned PDFs
contain only images, so there's no text to import.

Other binary files (images, programs, non-UTF-8 text) are refused instead of
opened, so saving can't overwrite them with garbled text.

## Saving

Notes are never lost, but nothing becomes a real file until you save it.

1. **Drafts are written automatically**: 1 second after you stop typing, at
   least every 30 seconds while you keep typing, when the terminal loses focus,
   and when you quit.
2. **ctrl+s** on a note that already has a file writes it straight away. On a new
   note it asks for a name, suggesting one from the first line (up to 100
   characters, `.md` added). It won't overwrite an existing file — pick another name.
3. After a successful save the draft is deleted.
4. Files are written atomically (to a temporary file, then renamed), so a crash
   mid-save never leaves a half-written note.

**Untitled notes** exist only as drafts until you save them, and show up in
search as "unsaved draft".

**Recovering**: opening a file that has a draft newer than the file loads the
draft, and the status line says unsaved changes were recovered.

tell### Where files go

| What | Where |
|---|---|
| Saved notes | the folder you run potter from |
| Drafts | your user cache folder, `potter/drafts` (on Windows `%LocalAppData%\potter\drafts`) |

Both are created on first run.

## Search

ctrl+k lists the files in the notes folder and your untitled drafts, newest
first. Type to fuzzy-filter.

| Key | Does |
|---|---|
| ↑ / ↓, shift+tab / tab | previous / next |
| PgUp / PgDn | previous / next page |
| ctrl+home / ctrl+end | first / last |
| enter | open (the current note's draft is saved first) |
| esc or ctrl+k | back to the note |

## Reading in the browser

`:serve` opens the note as a web page and keeps it in step as you type: the
page gets a change event (Server-Sent Events) and fetches the new version.
It renders like the terminal view (code highlighted as blocks, CSV as tables,
diagrams drawn), and images next to the note load too.

It's only on this computer: it listens on `127.0.0.1`, answers only requests
addressed to it, serves only images from the note's folder, and leaves out raw
HTML and `javascript:` links. `serve stop`, or quitting potter, ends it.

## Presentations (ppt mode)

A presentation is a folder of markdown slides plus `index.txt`, which lists
the slide files in order (lines starting with `#` are ignored).

```
potter ppt create talk     # a new folder with index.txt and two starter slides
potter ppt read talk       # present it full-screen
potter talk/02-agenda.md   # edit a slide like any note
```

Without an `index.txt`, every `.md` file in the folder is a slide, sorted by
name. Slides render like the preview, so images, diagrams and code work.

| Key | Does |
|---|---|
| → space enter l pgdn | next slide |
| ← backspace h pgup | previous slide |
| home / end | first / last |
| ↑ / ↓ | scroll a slide taller than the screen |
| r | reload (after editing slides in another window) |
| q / esc | quit |

## Debugging

A TUI owns the terminal, so debug output goes to a file instead. It's off
unless `POTTER_DEBUG` is set:

```powershell
$env:POTTER_DEBUG = "1"; go run .     # writes debug.log here
Get-Content debug.log -Wait           # watch it from a second terminal
```

`POTTER_DEBUG` can also be a file path. Log from code with `debuglog.Printf(...)`.

## Releasing

Push a version tag; GitHub Actions (`.github/workflows/release.yml`) tests
potter, builds it for Windows, macOS and Linux (amd64 and arm64) and
publishes the release with the archives and `checksums.txt`:

```
git tag v0.2.0
git push origin v0.2.0
```

`go run ./tools/release v0.2.0` makes the same `dist/` folder locally, to try
a build without releasing. Every push is also tested on all three systems
(`.github/workflows/test.yml`).

## Development

```
go test ./...
```

| Package | What's in it |
|---|---|
| `main` (`main.go`, `note.go`) | the app: modes, keys, saving, opening, search wiring |
| `components/editor` | the text area |
| `components/preview` | live markdown rendering, cursor mark, code highlighting |
| `components/commandBox` | the `:` command line |
| `components/search` | the note list with fuzzy filtering |
| `components/statusbar` | note name, `[+]` for unsaved changes, messages |
| `storage` | reading, atomic writing and listing files |
| `importer` | PDF and Word to markdown |
| `ppt` | presentations: slide folders and the full-screen presenter |
| `serve` | the live browser view |
| `clipimage` | reading an image from the system clipboard |
| `timeline` | undo/redo history |
| `debuglog` | the debug log file |
| `messages` | messages components send up to the app |
