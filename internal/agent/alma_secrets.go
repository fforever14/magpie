package agent

// Alma's Secrets (Settings › Secrets) are the one place it keeps variables
// for what its agent runs: every local shell its tools start, and its ACP
// agents, get each secret whose env is on as an environment variable
// (secretsService.getEnvSecrets into shellManager's buildShellSpawn and
// acpSessionManager.useSecrets, Alma's electron/). Its API, on the port
// almaAPI is:
//
//	GET    /api/secrets         {"secrets":[{"name","note","env","createdAt","updatedAt","encrypted"},…]}:
//	                            names, never values
//	POST   /api/secrets         {"name","value","note","env"} → {"secret":{…}}: sets one, its
//	                            updatedAt made now
//	DELETE /api/secrets/:name   {"removed":true}, a 404 for none
//
// A name is ^[A-Z][A-Z0-9_]{0,63}$, never starting with ALMA_
// (SECRET_NAME_RE), and a value is never empty. Alma also takes each value
// of six characters or more out of what a command prints before its model
// sees it.

// AlmaSecret is one of Alma's secrets as it lists them: no value.
type AlmaSecret struct {
	Name      string `json:"name"`
	Env       bool   `json:"env"`
	UpdatedAt string `json:"updatedAt"`
}
