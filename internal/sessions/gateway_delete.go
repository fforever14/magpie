package sessions

import (
	"encoding/json"
	"errors"
	"github.com/yetone/magpie/internal/settings"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Deleting a gateway session (lc on Discord: a Claude Code session seen only
// through magpie's gateway was listed "read only"). Such a session has no
// file of the agent's on this computer, so what magpie can delete is what it
// keeps of it: its row in the session lists, and the conversation text it
// recorded, if any. The text is moved into magpie's trash like a native
// session's files, under trash/sessions/gateway/, and the row is hidden up
// to the last request it had; Restore moves the text back and shows the row
// again. The usage ledger is never touched, so Usage's totals stay as they
// were, and a request under the same session after the delete lists it
// again. Trashed text still expires as the recording does
// (GatewayKeepDays), and clearing the recorded conversations clears it too:
// the recording promises that much.

// gatewayTrash is the trash folder (and key prefix) of deleted gateway
// sessions; no agent has this id.
const gatewayTrash = "gateway"

var hiddenMu sync.Mutex

func gatewayHiddenPath() string { return filepath.Join(settings.Dir(), "gateway-sessions-hidden.json") }

type hiddenGateway struct {
	Agent string    `json:"agent"`
	ID    string    `json:"id"`
	Last  time.Time `json:"last"`
}

func readHidden() []hiddenGateway {
	var out []hiddenGateway
	b, err := os.ReadFile(gatewayHiddenPath())
	if err == nil {
		json.Unmarshal(b, &out)
	}
	return out
}

// GatewayHidden says whether a gateway session was deleted: true when it
// was, and had no request after its last one then.
func GatewayHidden() func(agent, id string, last time.Time) bool {
	hiddenMu.Lock()
	list := readHidden()
	hiddenMu.Unlock()
	return hiddenIn(list)
}

// hiddenIn is GatewayHidden over list, a read of the hidden list.
func hiddenIn(list []hiddenGateway) func(agent, id string, last time.Time) bool {
	m := map[string]time.Time{}
	for _, h := range list {
		m[h.Agent+"|"+h.ID] = h.Last
	}
	return func(agent, id string, last time.Time) bool {
		if len(m) == 0 {
			return false
		}
		// asked of every session a list shows: no string made for it
		var room [96]byte
		at, ok := m[string(append(append(append(room[:0], agent...), '|'), id...))]
		return ok && !last.After(at)
	}
}

// gatewayTrashFiles are the trashed gateway text folders, each with the
// date it was recorded on ("" when its name isn't one).
func gatewayTrashFiles() (paths, dates []string) {
	paths, _ = filepath.Glob(filepath.Join(TrashDir(), gatewayTrash, "*", "files", "*"))
	for _, p := range paths {
		d := filepath.Base(p)
		if _, err := time.Parse(time.DateOnly, d); err != nil {
			d = ""
		}
		dates = append(dates, d)
	}
	return paths, dates
}

// clearGatewayTrash erases the text of deleted gateway sessions, all of it,
// or (expired) what is past the recording's retention. Called under
// gatewayMu. The trash notes are kept, so Restore still lists the session
// again.
func clearGatewayTrash(expired func(date string) bool) error {
	paths, dates := gatewayTrashFiles()
	var errs []error
	for i, p := range paths {
		if expired == nil || (dates[i] != "" && expired(dates[i])) {
			if err := os.RemoveAll(p); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}
