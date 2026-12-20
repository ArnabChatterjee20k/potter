package main

import (
	tea "charm.land/bubbletea/v2"
)

// helpText is the page :instruction shows. Keep it in step with readme.md.
const helpText = `# potter

A scratch pad: write markdown, see it rendered as you type. Notes are
autosaved as drafts until you save them with a name.

## Keys

| Key | Does |
| --- | --- |
| ctrl+s | save (asks for a name the first time) |
| ctrl+p | switch between the rendered view and the raw text |
| ctrl+k | open / close search |
| ctrl+z | undo (a word at a time) |
| ctrl+y | redo (ctrl+shift+z too) |
| esc | open the command line |
| alt+v | paste an image from the clipboard (ctrl+v too, where the terminal allows) |
| ctrl+c | quit (the draft is saved first) |

On a Mac, cmd works in place of ctrl in kitty, Ghostty, WezTerm and iTerm2
(with "Report keys using CSI u" on).

## Commands

Press esc, type one, then enter. A leading / works too (/goto 12).

| Command | Does |
| --- | --- |
| undo, redo | same as ctrl+z / ctrl+y (u for short) |
| w | save |
| p | switch between rendered and raw |
| goto 12:5 | go to line 12, character 5 (goto 12, or just 12:5) |
| open notes.md | open a file, or a URL: open https://example.com/a.md |
| paste | paste an image from the clipboard (or alt+v) |
| serve | open the note in your browser, updating live (serve stop ends it) |
| instruction | this page (also help or ?) |
| q | quit |

## Saving

- Drafts are written 1 second after you stop typing, at least every 30
  seconds, when the terminal loses focus, and when you quit.
- ctrl+s on a new note suggests a name from its first line, and won't
  overwrite an existing file.
- Opening a file whose draft is newer recovers the unsaved changes.
- Saved notes go in the folder you run potter from; drafts in your user
  cache folder, under potter/drafts.

## Search (ctrl+k)

Lists the notes folder and your unsaved drafts, newest first. Type to filter.

| Key | Does |
| --- | --- |
| ↑ ↓ / tab shift+tab | move |
| pgup pgdn | page |
| ctrl+home ctrl+end | first / last |
| enter | open |
| esc or ctrl+k | back |

## What the rendered view shows

- Markdown, with code blocks highlighted (untagged ones get a guessed language).
- ` + "`![alt](pic.png)`" + ` on its own line: a card with the alt text, a
  clickable link to the picture, and its type and size (serve shows it).
- ` + "```mermaid" + ` blocks: flowcharts, sequence and ER diagrams, drawn.
- .json highlighted and checked, .csv/.tsv as tables, code files highlighted.
- .pdf and .docx open as a new note with their text; ctrl+s saves it as .md.

## Presentations

| Command | Does |
| --- | --- |
| potter ppt create talk | a folder with index.txt (slide order) and two slides |
| potter ppt read talk | present it: ← → slides, ↑ ↓ scroll, r reload, q quit |

## Debugging

Set POTTER_DEBUG=1 before starting to log to debug.log.
`

// startHelp shows the instructions page.
func (m model) startHelp() (tea.Model, tea.Cmd) {
	m.mode = HELP
	m.prompt = promptCommand
	m.editor.Blur()
	m.command.Blur()
	m.help.RenderNow("", helpText)
	m.status.Info("instructions · ↑/↓ pgup/pgdn scroll · esc back")
	return m, nil
}

// helpUpdate handles keys on the instructions page.
func (m model) helpUpdate(msg tea.Msg) (tea.Model, tea.Cmd) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	page := max(1, m.height-2)
	switch k.String() {
	case "esc", "q":
		m.status.Clear()
		return m.backToEditor()
	case "up", "k":
		m.help.Scroll(-1)
	case "down", "j":
		m.help.Scroll(1)
	case "pgup", "b":
		m.help.Scroll(-page)
	case "pgdown", "space", "f":
		m.help.Scroll(page)
	case "home", "g":
		m.help.ResetScroll()
	case "end", "G":
		m.help.Scroll(1 << 20)
	}
	return m, nil
}
