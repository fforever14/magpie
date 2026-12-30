package agent

// What the gateway knows a request's client by, apart from the agents it
// configures: recognition (Revision F) is its own light registry. The
// adapters below are gone — magpie writes them no config — but an agent
// of the user's own still reaches the gateway, and its request is drawn
// with the client's name and mark rather than the cube. Each entry is
// what the gateway reads of a client: its id, name, other names and the
// User-Agents it sends. Nothing else: no wiring, no fields, no sync.
//
// Two kinds of entry live here, deliberately: the fifteen clients that
// were only ever identified, never wired (修订 F's "仅识别客户端" count),
// and the kept UA recognition of adapters whose writer was deleted, so a
// user's own still-connected one keeps its name in Routing and Usage
// (droid's factory-cli among them). The count 15 refers to the first
// kind; this registry holds both.

var recognized = []*Agent{
	{ID: "goose", Name: "Goose", Icon: "goose", UA: []string{"goose"}},
	{ID: "cursor", Name: "Cursor CLI", Icon: "cursor", UA: []string{"cursor"}},
	{ID: "copilot", Name: "GitHub Copilot", Icon: "githubcopilot", Aliases: []string{"gh-copilot", "github-copilot"}, UA: []string{"copilot", "github-copilot"}},
	{ID: "copilot-app", Name: "GitHub Copilot (app)", Icon: "copilot-app", UA: []string{"github-app"}},
	{ID: "crush", Name: "Crush", Icon: "crush", UA: []string{"crush"}},
	{ID: "cline", Name: "Cline", Icon: "cline", Aliases: []string{"cline-cli"}, UA: []string{"cline"}},
	{ID: "kigi", Name: "Kigi", Icon: "kigi", Aliases: []string{"kigi-cli"}, UA: []string{"kigi"}},
	{ID: "commandcode", Name: "Command Code", Icon: "commandcode", Aliases: []string{"command-code", "cmd"}, UA: []string{"command-code", "commandcode"}},
	{ID: "droid", Name: "Droid", Icon: "factory", UA: []string{"factory-cli"}},
	{ID: "hermes", Name: "Hermes", Icon: "hermes", Aliases: []string{"hermes-agent"}, UA: []string{"hermes-agent"}},
	{ID: "cindy", Name: "Cindy", Icon: "cindy", UA: []string{"cindy"}},
	{ID: "atomcode", Name: "AtomCode", Icon: "atomcode", UA: []string{"atomcode"}},
	{ID: "lody", Name: "Lody", Icon: "lody", UA: []string{"lody"}},
	{ID: "muse", Name: "Muse", Icon: "meta-color", UA: []string{"muse-build", "muse-code"}},
	{ID: "vibe", Name: "Mistral Vibe", Icon: "mistral-color", UA: []string{"mistral-vibe"}},
	{ID: "hanako", Name: "OpenHanako", Icon: "hanako", UA: []string{"hanaagent"}},
	{ID: "nanobot", Name: "Nanobot", Icon: "nanobot-color", UA: []string{"nanobot"}},
	{ID: "open-code-review", Name: "Open Code Review", Icon: "open-code-review", UA: []string{"open-code-review"}},
	{ID: "paimon", Name: "Paimon", Icon: "paimon", UA: []string{"paimon/"}},
	{ID: "popagent", Name: "PopAgent", Icon: "popagent", UA: []string{"popagent"}},
	{ID: "reasonix", Name: "Reasonix", Icon: "reasonix-color", UA: []string{"reasonix"}},
	{ID: "shelley", Name: "Shelley", Icon: "shelley-color", UA: []string{"shelley"}},
	{ID: "tinycast", Name: "Tinycast", Icon: "tinycast", UA: []string{"tinycast"}},
	{ID: "wox", Name: "Wox", Icon: "wox", UA: []string{"wox"}},
	{ID: "morph", Name: "Morph", Icon: "mistermorph-color", Aliases: []string{"mistermorph", "mister-morph"}, UA: []string{"mistermorph"}},
	{ID: "grok", Name: "Grok", Icon: "grok", Aliases: []string{"grok-shell", "grok-pager"}, UA: []string{"grok-shell", "grok-pager", "xai-grok-build"}},
	{ID: "claude-science", Name: "Claude Science", Icon: "claude-color", Aliases: []string{"operon", "science"}},
	{ID: "cursor-local", Name: "Cursor Private Inference", Icon: "cursor", Aliases: []string{"cursor-private-inference"}},
	{ID: "infinitary", Name: "Infinitary", Icon: "infinitary-color"},
	{ID: "ante", Name: "Ante", Icon: "generic"},
	{ID: "pencil", Name: "Pencil", Icon: "generic", Aliases: []string{"pen.dev", "pen-dev", "pendev"}},
	{ID: "openpencil", Name: "OpenPencil", Icon: "generic", Aliases: []string{"open-pencil", "openpencil-desktop"}},
	{ID: "newmax", Name: "NewMax", Icon: "generic", Aliases: []string{"newmax-ai", "newmaxai"}},
	{ID: "kirocrew", Name: "Kiro Crew", Icon: "generic", Aliases: []string{"kiro-crew", "crew"}},
	{ID: "raft", Name: "Raft", Icon: "generic"},
	{ID: "fx", Name: "fx", Icon: "fx"},
}

// recognizedIn merges recognized into out, for the entries the caller's
// list doesn't carry (a retired adapter's client, its request still
// naming itself by its User-Agent).
func recognizedIn(out []*Agent) []*Agent {
	have := map[string]bool{}
	for _, a := range out {
		have[a.ID] = true
	}
	for _, r := range recognized {
		if !have[r.ID] {
			out = append(out, r)
		}
	}
	return out
}
