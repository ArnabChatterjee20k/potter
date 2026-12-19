// Package clipimage reads an image from the system clipboard. Terminals only
// paste text, so an app has to ask the OS for images itself.
package clipimage

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// ErrNoImage means the clipboard holds no image (maybe text, or nothing).
var ErrNoImage = errors.New("no image on the clipboard")

// Read returns the clipboard's image as PNG data.
func Read() ([]byte, error) {
	switch runtime.GOOS {
	case "windows":
		return readWindows()
	case "darwin":
		return readMac()
	default:
		return readLinux()
	}
}

// Windows: .NET's clipboard, through PowerShell. Also takes a copied image
// file (copied in Explorer). Prints base64 so binary survives the pipe.
const windowsScript = `
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$img = [System.Windows.Forms.Clipboard]::GetImage()
if ($img -eq $null) {
  $files = [System.Windows.Forms.Clipboard]::GetFileDropList()
  foreach ($f in $files) {
    if ($f -match '\.(png|jpe?g|gif|bmp|webp)$') { $img = [System.Drawing.Image]::FromFile($f); break }
  }
}
if ($img -eq $null) { exit 3 }
$ms = New-Object System.IO.MemoryStream
$img.Save($ms, [System.Drawing.Imaging.ImageFormat]::Png)
[Convert]::ToBase64String($ms.ToArray())
`

func readWindows() ([]byte, error) {
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-STA", "-Command", windowsScript)
	out, err := cmd.Output()
	if exitCode(err) == 3 {
		return nil, ErrNoImage
	}
	if err != nil {
		return nil, fmt.Errorf("reading the clipboard: %w", err)
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(out)))
	if err != nil || len(data) == 0 {
		return nil, ErrNoImage
	}
	return data, nil
}

// macOS: AppleScript prints the PNG as «data PNGf89504E47...».
func readMac() ([]byte, error) {
	out, err := exec.Command("osascript", "-e", "the clipboard as «class PNGf»").Output()
	if err != nil {
		return nil, ErrNoImage // osascript fails when there's no PNG to give
	}
	return parseAppleData(string(out))
}

func parseAppleData(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "«data PNGf")
	s = strings.TrimSuffix(s, "»")
	data, err := hex.DecodeString(s)
	if err != nil || len(data) == 0 {
		return nil, ErrNoImage
	}
	return data, nil
}

// Linux: wl-paste on Wayland, xclip on X11.
func readLinux() ([]byte, error) {
	tried := false
	for _, args := range [][]string{
		{"wl-paste", "--no-newline", "--type", "image/png"},
		{"xclip", "-selection", "clipboard", "-t", "image/png", "-o"},
	} {
		if _, err := exec.LookPath(args[0]); err != nil {
			continue
		}
		tried = true
		out, err := exec.Command(args[0], args[1:]...).Output()
		if err == nil && bytes.HasPrefix(out, []byte("\x89PNG")) {
			return out, nil
		}
	}
	if !tried {
		return nil, errors.New("install wl-clipboard or xclip to paste images")
	}
	return nil, ErrNoImage
}

func exitCode(err error) int {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return 0
}
