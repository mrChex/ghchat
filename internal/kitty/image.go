// Package kitty implements the Kitty terminal graphics protocol for inline image rendering.
// Requires a Kitty-compatible terminal (kitty, WezTerm, Ghostty, etc.).
package kitty

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	_ "image/gif"
	_ "image/jpeg"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/image/draw"
)

// Avatar dimensions. Width > height gives a wide, 1-row-tall image that stays
// compatible with viewport's line-based rendering (no cursor-up tricks needed).
// At a standard 8×16 cell: 32px wide = 4 cells, 16px tall = 1 row.
const (
	avatarPixW = 32
	avatarPixH = 16
)

// AvatarCellW is the number of terminal cells the avatar occupies horizontally.
// Assumes an 8px-wide cell (standard for most terminals).
func AvatarCellW() int { return avatarPixW / 8 }

var (
	cacheDir string

	mu          sync.Mutex
	urlToID     = map[string]uint32{}
	transmitted = map[uint32]bool{}
	nextID      uint32 = 1
)

func init() {
	home, _ := os.UserHomeDir()
	cacheDir = filepath.Join(home, ".cache", "ghchat", "avatars")
	os.MkdirAll(cacheDir, 0o755)
}

// Avatar returns the Kitty protocol escape sequence for a user avatar.
// The sequence occupies AvatarCellW() cells wide and 1 row tall.
// Returns empty string on any error so the caller degrades gracefully.
func Avatar(avatarURL string) string {
	seq, _ := renderAvatar(avatarURL)
	return seq
}

// ResetSession clears the transmitted-ID cache. Call when the terminal is reset
// so images are re-sent on next render.
func ResetSession() {
	mu.Lock()
	transmitted = map[uint32]bool{}
	mu.Unlock()
}

func renderAvatar(url string) (string, error) {
	mu.Lock()
	id, ok := urlToID[url]
	if !ok {
		id = nextID
		nextID++
		urlToID[url] = id
	}
	alreadySent := transmitted[id]
	mu.Unlock()

	if alreadySent {
		return fmt.Sprintf("\x1b_Ga=p,i=%d,q=2\x1b\\", id), nil
	}

	data, err := fetchResized(url, avatarPixW, avatarPixH)
	if err != nil {
		return "", err
	}

	seq := buildSequence(data, avatarPixW, avatarPixH, id)

	mu.Lock()
	transmitted[id] = true
	mu.Unlock()

	return seq, nil
}

func fetchResized(url string, w, h int) ([]byte, error) {
	hash := sha256.Sum256([]byte(fmt.Sprintf("%s:%dx%d", url, w, h)))
	cachePath := filepath.Join(cacheDir, fmt.Sprintf("%x.png", hash[:8]))

	if data, err := os.ReadFile(cachePath); err == nil {
		return data, nil
	}

	resp, err := http.Get(url) //nolint:noctx
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	src, _, err := image.Decode(resp.Body)
	if err != nil {
		return nil, err
	}

	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.BiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, err
	}

	data := buf.Bytes()
	_ = os.WriteFile(cachePath, data, 0o644)
	return data, nil
}

func buildSequence(data []byte, w, h int, id uint32) string {
	encoded := base64.StdEncoding.EncodeToString(data)
	const chunkSize = 4096

	var sb strings.Builder
	total := len(encoded)

	for i := 0; i < total; i += chunkSize {
		end := i + chunkSize
		more := 1
		if end >= total {
			end = total
			more = 0
		}
		chunk := encoded[i:end]

		if i == 0 {
			fmt.Fprintf(&sb, "\x1b_Ga=T,f=32,s=%d,v=%d,i=%d,m=%d,q=2;%s\x1b\\",
				w, h, id, more, chunk)
		} else {
			fmt.Fprintf(&sb, "\x1b_Gm=%d,q=2;%s\x1b\\", more, chunk)
		}
	}
	return sb.String()
}
