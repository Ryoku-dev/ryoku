package shield

// Limits are what the shield does not protect, in plain sentences the app
// and the docs show beside the level.
func Limits() []string {
	return []string{
		"The shield hides only what exists when a session starts: a secret file or folder that appears in the home later stays readable to that session.",
		"A shielded session shares the network, so it can still reach services on this machine and on the local network.",
		"A session can still change its own harness's config, including the Gate wiring and the skill and hook Oni installed there, which Oni then treats as changed outside it.",
		"A session whose workspace holds Oni's settings folder cannot change the settings, but can leave files beside them that make saving settings fail until they are removed.",
		"Anything in the workspace the session can read stays readable to it, apart from .env files.",
	}
}
