package pipeline

import (
	"errors"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/wokealot/Silk/internal/roblox"
)

func TestExplain(t *testing.T) {
	cases := []struct {
		err    error
		reason string
		retry  bool
	}{
		{fmt.Errorf("%w: bad words", roblox.ErrModerated), "Roblox moderated it", false},
		{fmt.Errorf("%w: limit", roblox.ErrQuota), "Out of sound uploads this month", false},
		{&roblox.StatusError{Code: 403}, "Not allowed to download it", false},
		{&roblox.StatusError{Code: 404}, "Asset not found", false},
		{&roblox.RateLimitError{RetryAfter: time.Second}, "Rate limited by Roblox", true},
		{&net.OpError{Op: "dial", Err: errors.New("refused")}, "Network problem", true},
		{&roblox.StatusError{Code: 503}, "Roblox had a problem", true},
		{errors.New("something odd"), "something odd", true},
	}
	for _, c := range cases {
		reason, retry := explain(c.err)
		if reason != c.reason || retry != c.retry {
			t.Errorf("explain(%v) = %q, %v; want %q, %v", c.err, reason, retry, c.reason, c.retry)
		}
	}
}
