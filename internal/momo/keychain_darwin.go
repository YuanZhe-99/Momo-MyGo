package momo

import "github.com/ebitengine/purego"

// PrepareHeadlessSecrets disables macOS Keychain dialogs in this process only.
// Call before the first credential probe in an unattended node. If the system
// cannot enforce the policy, leave the OS store detached for this run.
func PrepareHeadlessSecrets() bool {
	lib, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return false
	}
	defer purego.Dlclose(lib)
	set, err := purego.Dlsym(lib, "SecKeychainSetUserInteractionAllowed")
	if err != nil {
		return false
	}
	status, _, _ := purego.SyscallN(set, 0)
	return int32(status) == 0
}
