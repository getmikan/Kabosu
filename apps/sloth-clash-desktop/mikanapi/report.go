package mikanapi

// The panel's limits of a problem report (mikan #303 §2.5): the body as sent in bytes, the
// subscriber's words in letters (the panel cuts past it) and the logs in bytes (the panel keeps
// their end past it). The app keeps within them on its side: it sends at most MaxReportText
// letters and MaxReportLogs bytes of logs, the newest lines.
const (
	MaxReportBody = 512 << 10
	MaxReportText = 4000
	MaxReportLogs = 256 << 10
)

// Report is a problem report (POST report): the subscriber's words and the app's and the core's
// recent logs, both cleaned of secrets on the device before they leave it.
type Report struct {
	Text string `json:"text"`
	Logs string `json:"logs"`
}

// Size is the bytes of r's JSON as Client.Report sends it: over MaxReportBody it is refused
// (ErrTooLarge), so the app drops the oldest log lines until it fits.
func (r Report) Size() int {
	b, err := encodeJSON(r)
	if err != nil {
		return 0
	}
	return len(b)
}

// ReportReceipt is the panel's answer to a stored report.
type ReportReceipt struct {
	ID int64 `json:"id"`
}
