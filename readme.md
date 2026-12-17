first boot -> directory saving for temp files and all(cache)
/locaton -> current locatoin of saving of the file (locations and all to save)
ctrl+k = search
ctrl+s = to save with a name

mac support with cmd instead of ctrl

undo/redo support

saving flow
1. always flush the changes to the temp file
2. ctrl + s -> rename the temp file to the actual file. swap directly
3. if not saved -> then on close , sigterm, background no activity, save to the temp file only
4. ctrl + s -> goes to the cmd input to enter the file name (with first sentence (100 words) max as the filename with md)

opening files
potter <filename> to open that file itself.

ppt mode
1. potter ppt create/read folder -> create markdown files and index file to know what is the order

searching flow
a new tab with listing of the files with fuzzy search
with navigation to go back (esc)

online reading of files
with https or something to open that in the browser(streaming or whatever)


displaying images

displaying diagrams

rendering pdfs, word, json, etc -> different file formats