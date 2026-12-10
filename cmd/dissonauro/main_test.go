package main

import (
	"slices"
	"testing"
)

func TestAllOptionsNoReload(t *testing.T) {
	t.Setenv("DZ_NO_RELOAD", "")
	t.Setenv("DZ_BASE_URL", "")
	o, err := allOptions(false, false, true, "", "")
	if err != nil || !slices.Equal(o.Env, []string{"DZ_NO_RELOAD=1"}) {
		t.Errorf("env %v, err %v", o.Env, err)
	}
	if o, _ := allOptions(false, false, false, "", ""); len(o.Env) != 0 {
		t.Errorf("env %v without --no-reload", o.Env)
	}
}

func TestAllOptionsConfigDir(t *testing.T) {
	if _, err := allOptions(false, false, false, "/tmp/x", ""); err == nil || err.Error() != "--config-dir cannot be used with --all" {
		t.Errorf("err %v", err)
	}
}
