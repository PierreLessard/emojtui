package ops

import "fmt"

// Slack's custom emoji limits.
const (
	SlackMaxBytes = 128 * 1024 // 128 KB upload limit
	SlackMaxDim   = 128        // longest side in pixels
)

// Verdict says whether an encoded file is accepted by Slack as-is.
type Verdict struct {
	Fits    bool
	Reasons []string
}

// CheckSlack validates an encoded image against Slack's limits.
func CheckSlack(e *Encoded) Verdict {
	v := Verdict{Fits: true}
	if len(e.Data) > SlackMaxBytes {
		v.Fits = false
		v.Reasons = append(v.Reasons, fmt.Sprintf("%s over the %s limit", HumanBytes(int64(len(e.Data))-SlackMaxBytes), HumanBytes(SlackMaxBytes)))
	}
	if e.Width > SlackMaxDim || e.Height > SlackMaxDim {
		v.Fits = false
		v.Reasons = append(v.Reasons, fmt.Sprintf("%d×%d exceeds %d×%d", e.Width, e.Height, SlackMaxDim, SlackMaxDim))
	}
	return v
}

// HumanBytes formats a byte count like "87.3 KB".
func HumanBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.2f MB", float64(n)/(1024*1024))
	}
}
