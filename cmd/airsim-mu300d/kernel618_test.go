package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestDSPProfile(t *testing.T) {
	if audioProfileStatus(dspKernel, dspConfig) != "profile_match" || audioProfileStatus(dspKernel, verifiedAudioConfig) != "config_mismatch" || audioProfileStatus("6.18.60", dspConfig) != "unsupported_kernel" {
		t.Fatal("kernel release and config must match exactly")
	}
	a := testAdmin(t)
	putAdmin(t, a, "/proc/sys/kernel/osrelease", dspKernel)
	for _, p := range catalogProfiles() {
		if p.Kernel != dspKernel {
			continue
		}
		data, err := os.ReadFile(filepath.Join("../../third_party", p.Bundle))
		if err != nil || !p.Available || p.Config != dspConfig || fmt.Sprintf("%x", sha256.Sum256(data)) != p.SHA256 {
			t.Fatal("missing pinned DSP profile")
		}
		if _, err := a.audioInstall(p.ID); err == nil {
			t.Fatal("unknown kernel configuration accepted")
		}
		return
	}
	t.Fatal("no DSP profile")
}

func TestDSPRejectsRepackedOrGenericKernel(t *testing.T) {
	members := goodKernelMembers()
	members[1].body = dspKernel + "\n"
	members[2].body = "AirSIM DSP: reserved 9 MiB at 0xaf700000"
	data := kernelTar(t, members)
	name := filepath.Join(t.TempDir(), "kernel.tar.gz")
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if verify618Bundle(f, fmt.Sprintf("%x", sha256.Sum256(data))) == nil {
		t.Fatal("untrusted bundle with matching tag accepted")
	}
	if supports618Updater([]byte("unknown")) {
		t.Fatal("unknown updater accepted")
	}
}

// Optional offline exercise with the original and DSP bundles. Never calls an updater.
func TestDSPArtifacts(t *testing.T) {
	dir := os.Getenv("AIRSIM_618_FIXTURES")
	if dir == "" {
		t.Skip("set AIRSIM_618_FIXTURES to the offline audit directory")
	}
	for _, name := range []string{"kernel.tgz", "mu300-kernel-6.18.67-dsp.tar.gz"} {
		path := filepath.Join(dir, name)
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		err = verify618Bundle(f, fmt.Sprintf("%x", sha256.Sum256(b)))
		if (err == nil) != (name != "kernel.tgz") {
			t.Fatalf("%s: %v", name, err)
		}
		if verify618Bundle(f, "wrong") == nil {
			t.Fatal("wrong digest accepted")
		}
		f.Close()
	}
	b, err := os.ReadFile(filepath.Join(dir, "updater"))
	if err != nil || !supports618Updater(b) {
		t.Fatal("reviewed updater missing")
	}
}
