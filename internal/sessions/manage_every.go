package sessions

// The Sessions page's list of every agent's sessions, newest first (eachg0
// on X). An agent's own list reads what changed in all its files before it
// is placed. Doing that for each agent would read every session file on
// the computer to show one page, so here the rows are placed by what is
// known unread, and only the ones the page shows are read.

// EveryAgent is what ManageAsk.Pick answers for the sessions of every
// agent in one list. No agent has it as its id.
const EveryAgent = "*"

// rowAt is a row of one of ManagedRows' lists.
type rowAt struct{ list, row int32 }
