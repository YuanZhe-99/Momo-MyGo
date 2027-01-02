package momo

import (
	"testing"

	"github.com/ebitengine/purego"
)

// TestHeadlessKeychain checks the OS interaction policy without reading any secrets.
func TestHeadlessKeychain(t *testing.T) {
	lib, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		t.Fatal(err)
	}
	defer purego.Dlclose(lib)
	var get func(*uint8) int32
	var set func(uint8) int32
	purego.RegisterLibFunc(&get, lib, "SecKeychainGetUserInteractionAllowed")
	purego.RegisterLibFunc(&set, lib, "SecKeychainSetUserInteractionAllowed")
	var initial, allowed uint8
	if get(&initial) != 0 {
		t.Fatal("could not read Keychain interaction policy")
	}
	defer set(initial)
	if !PrepareHeadlessSecrets() || get(&allowed) != 0 || allowed != 0 {
		t.Fatal("unattended node could still display Keychain dialogs")
	}
}
