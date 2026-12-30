package sessions

// Rollup is Stats summed under a model and a folder ("" for every one),
// as the app's Sessions view sums them: for the CLI and the TUI.
type Rollup struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Model  string `json:"model,omitempty"`
	Folder string `json:"folder,omitempty"`
	Tokens
	Cost     float64  `json:"cost"`     // USD at the effective price, of the priced models
	Unpriced []string `json:"unpriced"` // models that spent tokens and have no known price
	// Active is the seconds the sessions were at work; -1 under a model,
	// as active time isn't kept by model.
	Active   int64      `json:"active"`
	DaysUsed int        `json:"days_used"` // dates with usage
	Days     []DayTotal `json:"days"`      // every date From…To, empty ones too
	Models   []Share    `json:"models"`    // under the folder, the most tokens first
	Folders  []Share    `json:"folders"`   // under the model, the most tokens first
}

// DayTotal is one date's usage under a Rollup's filters.
type DayTotal struct {
	Date string `json:"date"`
	Tokens
	Cost   float64 `json:"cost"`
	Active int64   `json:"active"` // seconds; -1 under a model
}

// Share is one model's or folder's part of a Rollup.
type Share struct {
	Name string `json:"name"`
	Tokens
	Cost float64 `json:"cost"`
}

// Spent is the tokens a Rollup counts: input and output, as the app does.
func (t Tokens) Spent() int { return t.Input + t.Output }
