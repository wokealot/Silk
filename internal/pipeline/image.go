package pipeline

import (
	"bytes"
	"regexp"
	"strconv"
)

var decalURL = regexp.MustCompile(`(?:id=|rbxassetid://)(\d+)`)

func DecalImageID(b []byte) (int64, bool) {
	m := decalURL.FindSubmatch(b)
	if m == nil {
		return 0, false
	}
	id, err := strconv.ParseInt(string(m[1]), 10, 64)
	return id, err == nil
}

func sniffImageType(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG")):
		return "image/png"
	case bytes.HasPrefix(b, []byte("\xff\xd8")):
		return "image/jpeg"
	case bytes.HasPrefix(b, []byte("BM")):
		return "image/bmp"
	}
	return "image/tga"
}
