package pipeline

import (
	"errors"
	"net"

	"github.com/wokealot/Silk/internal/roblox"
)

func explainUpload(err error) (string, bool) {
	var status *roblox.StatusError
	if errors.As(err, &status) && (status.Code == 401 || status.Code == 403) {
		return "Not allowed to upload here, check your API key's permissions", true
	}
	return explain(err)
}

func explain(err error) (string, bool) {
	var status *roblox.StatusError
	var limited *roblox.RateLimitError
	var netErr net.Error
	switch {
	case errors.Is(err, roblox.ErrModerated):
		return "Roblox moderated it", false
	case errors.Is(err, roblox.ErrQuota):
		return "Out of sound uploads this month", false
	case errors.As(err, &limited):
		return "Rate limited by Roblox", true
	case errors.As(err, &netErr):
		return "Network problem", true
	case errors.As(err, &status) && (status.Code == 401 || status.Code == 403):
		return "Not allowed to download it", false
	case errors.As(err, &status) && status.Code == 404:
		return "Asset not found", false
	case errors.As(err, &status) && status.Code >= 500:
		return "Roblox had a problem", true
	}
	return err.Error(), true
}
