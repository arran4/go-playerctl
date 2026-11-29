package cli

import "errors"

// ClipboardCopier copies rendered CLI text to the system clipboard.
type ClipboardCopier interface {
	Copy(text string) error
}

// DefaultClipboardCopier is the active platform clipboard implementation.
var DefaultClipboardCopier ClipboardCopier = newPlatformClipboardCopier()

// CopyToClipboard copies text using DefaultClipboardCopier.
func CopyToClipboard(text string) error {
	if DefaultClipboardCopier == nil {
		return errors.New("clipboard copier is not initialized")
	}
	return DefaultClipboardCopier.Copy(text)
}
