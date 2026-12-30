package agent

// The schemes of apps magpie is added to by an import link, whose rows are
// gone: a link in one of them still opens (the app's own page says to),
// and the web page hands it to the system as it is.

const (
	CindyScheme        = "cindy://provider/import?"
	AionUiScheme       = "aionui://add-provider?"
	CherryStudioScheme = "cherrystudio://providers/api-keys?"
	LodyScheme         = "lody://provider/import?"
)

// OpenLody opens link with open, which runs the program; on Linux the
// system's xdg-open turns a lody:// link away (lody.go), so it is run with
// the link instead. A var so a test can stand in for the opener.
var OpenLody = func(link string, open func(string) error) error {
	return open(link)
}
