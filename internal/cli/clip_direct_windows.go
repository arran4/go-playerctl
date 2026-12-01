//go:build windows

package cli

import (
	"context"

	"golang.design/x/clipboard"
)

// InternalClipboardOwnerArg is unused on windows where clipboard writes are direct.
const InternalClipboardOwnerArg = "--internal-clipboard-owner"

type directClipboardCopier struct{}

func newPlatformClipboardCopier() ClipboardCopier { return directClipboardCopier{} }

func (directClipboardCopier) Copy(text string) error {
	if err := clipboard.Init(); err != nil {
		return err
	}
	_, err := clipboard.Write(context.Background(), clipboard.FmtText, []byte(text))
	return err
}

func runClipboardOwnerFromRuntime(*Runtime) int { return 0 }
