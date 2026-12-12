package bench

const (
	OpenAIBase  = "https://api.openai.com/v1"
	OpenAIModel = "gpt-5.4-mini-2026-03-17"
)

var Agents = []struct{ Name, Adapter string }{
	{"opencode", "workshop_agents:PlainOpenCode"},
	{"google", "workshop_agents:GoogleHarness"},
	{"microsoft", "freehand.integrations.harbor:FreehandAgent"},
	{"local-harness", "workshop_agents:LocalHarness"},
	{"local-freehand", "workshop_agents:LocalFreeHand"},
}
