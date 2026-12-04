package tool

// Sandbox wraps the shell invocation used to run an agent command.
//
// Why a seam instead of a fixed policy: ARTEX runs Bash inside its own container,
// but the container itself is the blast radius. When a target-side artifact makes
// the agent execute code (malicious pickle / .pyc / vendor PoC — see the ArtexPot
// research), the only remaining boundary is what the command is allowed to touch.
// Hosts that can provide that boundary (bwrap, nsjail, a one-shot container) plug
// it in here; hosts that cannot keep the previous behavior by leaving it nil.
//
// The hook is deliberately at the shell level: the command string is already the
// exact text the agent asked to run, so a sandbox only has to decide *how* to
// launch it — it never needs to parse or rewrite the command.
type Sandbox interface {
	// Wrap receives the default shell invocation (e.g. "sh", ["-c", cmd]) and
	// returns the executable and args that actually run it.
	Wrap(exec string, args []string) (string, []string)
}

// applySandbox routes a shell invocation through the sandbox when one is set.
// nil keeps the legacy invocation byte-for-byte.
func applySandbox(sb Sandbox, exec string, args []string) (string, []string) {
	if sb == nil {
		return exec, args
	}
	return sb.Wrap(exec, args)
}
