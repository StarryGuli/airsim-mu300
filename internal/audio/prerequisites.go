package audio

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// The signed 6.18 package owns an isolated copy of the scene tools.
// Never change the 5.4 links or pick a vendor copy on a failed lookup.
func SceneTool(name string) string {
	release, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	return sceneTool(strings.TrimSpace(string(release)), name)
}
func sceneTool(release, name string) string {
	if release == "6.18.67" {
		switch filepath.Base(name) {
		case "mu300-voice", "mu300-audio-dsp", "ctlset", "pcmhost":
			return "/usr/lib/airsim/audio618/bin/" + filepath.Base(name)
		}
	}
	return name
}

// CheckTools is read-only: discovering a sound card does not mean that its
// userspace scene manager survived a system update. Never launch a DSP probe
// from health/status requests.
func CheckTools() error {
	return checkTools(func(name string) (string, error) { return exec.LookPath(SceneTool(name)) })
}

func checkTools(lookup func(string) (string, error)) error {
	for _, name := range []string{"/usr/bin/mu300-at", "/usr/bin/mu300-voice", "mu300-audio-dsp", "pcmhost", "ctlset", "amixer", "aplay", "arecord"} {
		if _, err := lookup(name); err != nil {
			return fmt.Errorf("audio dependency unavailable: %s", name)
		}
	}
	return nil
}
