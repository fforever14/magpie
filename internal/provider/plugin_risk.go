package provider

import (
	"cmp"
	"github.com/yetone/magpie/internal/plugin"
	"strings"
)

// TeleAgentRisk is what magpie says itself of a plugin that signs in to
// TeleAgent (qtwaiter on X, 12-24: "检测到您的账户存在异常行为（如反代API等），
// 已被封禁"), whose packages declare nothing. The window says it too
// (TELEAGENT_RISK in riskmark.js), on the plugins' cards before one is
// installed as well.
const TeleAgentRisk = "TeleAgent has banned an account used through a plugin, naming API proxying as the reason. Use an account you can afford to lose."

// XingchiRisk is what magpie says itself of every plugin for Xingchi (星驰):
// its site's own notice names magpie among the local gateways it advises
// against and lists what gets an account banned (chen on Discord, 12-26, who
// asked for the warning on all of them, not one author's). XINGCHI_RISK in
// riskmark.js.
const XingchiRisk = "Xingchi's own notice advises against connecting through a local gateway such as magpie, and says converting between protocols, rotating keys or leaving out session ids gets an account banned automatically. Use an account you can afford to lose."

// xingchi is Xingchi's key in pluginRisks.
const xingchi = "xingchi"

// pluginRisks are magpie's own words on a plugin's provider, by the
// plugin's id for it: they stand whatever its package declares.
var pluginRisks = map[string]string{"teleagent": TeleAgentRisk, xingchi: XingchiRisk}

// pluginRiskOf is pluginRisks' words on the plugin provider id, "" for
// none. Xingchi's plugins each name their provider their own way (xingchi,
// xingchiapi, xingchi-pro), so it is every id that starts with its name.
func pluginRiskOf(id string) string {
	if strings.HasPrefix(id, xingchi) {
		id = xingchi
	}
	return pluginRisks[id]
}

// riskyPackages are the plugins that sign in to one of pluginRisks'
// providers, known before one is installed (PLUGIN_OF in riskmark.js),
// beside those riskyPackage tells by their name.
var riskyPackages = map[string]string{
	"opencode-teleagent-auth":    "teleagent",
	"@johorion/magpie-teleagent": "teleagent",
	// Xingchi among other sites
	"magpie-plugin-freemodel": xingchi,
	"magpie-plugin-gateways":  xingchi,
	"magpie-plugin-juhe":      xingchi,
	"magpie-plugin-xin-om":    xingchi,
}

// PluginProviderRisk is whether an account of the installed plugin spec's
// provider id may be banned, and the plugin's own words on it: "" for
// magpie's (pluginRisks, else PluginRiskNote).
func PluginProviderRisk(spec, id string) (risk bool, note string) {
	if pluginRiskOf(id) != "" {
		return true, ""
	}
	return plugin.ProviderRisk(spec, id)
}

// PluginRiskNote is what magpie says before a first account of a plugin's
// provider is signed in, when the plugin's package.json declares that its
// vendor may ban one (magpie.providers.<id>.risk: true, #9171) with no
// note of its own. The window says it too (PLUGIN_RISK in riskmark.js).
const PluginRiskNote = "This plugin's author warns that its vendor may suspend or ban an account it sees used outside the vendor's own apps. Use an account you can afford to lose."

func PluginAddRisk(spec string) (id, note string) {
	if id = riskyPackage(plugin.Name(spec)); id != "" {
		return id, pluginRisks[id]
	}
	r := plugin.PackageRisk(spec)
	if !r.Risk {
		return "", ""
	}
	if own := pluginRiskOf(r.RiskOf); own != "" {
		return r.RiskOf, own
	}
	return r.RiskOf, cmp.Or(r.RiskNote, PluginRiskNote)
}

func riskyPackage(name string) string {
	if strings.Contains(strings.ToLower(name), xingchi) {
		return xingchi
	}
	return riskyPackages[name]
}
