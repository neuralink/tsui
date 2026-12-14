package main

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// minimalELF64 builds a minimal 64-bit little-endian ELF executable header with
// a single PT_INTERP program header pointing at interpreter. This gives `file`
// (and `readelf`) a real ELF64 executable without needing a cross-compiler.
func minimalELF64(machine uint16, interpreter string) []byte {
	const (
		elfHeaderSize = 64
		phdrSize      = 56
		interpOffset  = elfHeaderSize + phdrSize
	)

	interpBytes := append([]byte(interpreter), 0)
	buf := make([]byte, interpOffset+len(interpBytes))

	// e_ident: magic, ELFCLASS64 (2), ELFDATA2LSB (1), EV_CURRENT (1)
	copy(buf[0:4], []byte{0x7f, 'E', 'L', 'F'})
	buf[4] = 2
	buf[5] = 1
	buf[6] = 1

	binary.LittleEndian.PutUint16(buf[16:18], 2) // ET_EXEC
	binary.LittleEndian.PutUint16(buf[18:20], machine)
	binary.LittleEndian.PutUint32(buf[20:24], 1)             // EV_CURRENT
	binary.LittleEndian.PutUint64(buf[24:32], 0x401000)      // e_entry
	binary.LittleEndian.PutUint64(buf[32:40], elfHeaderSize) // e_phoff
	binary.LittleEndian.PutUint16(buf[52:54], elfHeaderSize) // e_ehsize
	binary.LittleEndian.PutUint16(buf[54:56], phdrSize)      // e_phentsize
	binary.LittleEndian.PutUint16(buf[56:58], 1)             // e_phnum

	// Program header 0: PT_INTERP (3), PF_R (4)
	ph := buf[elfHeaderSize : elfHeaderSize+phdrSize]
	binary.LittleEndian.PutUint32(ph[0:4], 3) // PT_INTERP
	binary.LittleEndian.PutUint32(ph[4:8], 4) // PF_R
	binary.LittleEndian.PutUint64(ph[8:16], interpOffset)
	binary.LittleEndian.PutUint64(ph[16:24], 0x400000+interpOffset)
	binary.LittleEndian.PutUint64(ph[24:32], 0x400000+interpOffset)
	binary.LittleEndian.PutUint64(ph[32:40], uint64(len(interpBytes)))
	binary.LittleEndian.PutUint64(ph[40:48], uint64(len(interpBytes)))
	binary.LittleEndian.PutUint64(ph[48:56], 1)

	copy(buf[interpOffset:], interpBytes)
	return buf
}

// minimalMachO64 builds a minimal 64-bit Mach-O MH_EXECUTE header for cpuType.
func minimalMachO64(cpuType, cpuSubtype uint32) []byte {
	buf := make([]byte, 64)
	binary.LittleEndian.PutUint32(buf[0:4], 0xfeedfacf) // MH_MAGIC_64
	binary.LittleEndian.PutUint32(buf[4:8], cpuType)
	binary.LittleEndian.PutUint32(buf[8:12], cpuSubtype)
	binary.LittleEndian.PutUint32(buf[12:16], 2) // MH_EXECUTE
	return buf
}

const (
	elfMachineX86_64  uint16 = 62
	elfMachineAArch64 uint16 = 183

	machOCPUTypeX86_64 uint32 = 0x01000007
	machOCPUTypeARM64  uint32 = 0x0100000c
)

func requireBuildScriptTools(t *testing.T) string {
	t.Helper()
	bashPath, err := exec.LookPath("bash")
	if err != nil {
		t.Skipf("bash not available on PATH: %v", err)
	}
	if _, err := exec.LookPath("file"); err != nil {
		t.Skipf("file not available on PATH: %v", err)
	}
	return bashPath
}

func runIncludeScript(t *testing.T, bashPath string, extraEnv []string, script string) (string, error) {
	t.Helper()
	repoRoot, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	includePath := filepath.Join(repoRoot, "scripts", "_include.sh")

	cmd := exec.Command(bashPath, "-c", `set -eu; source "$1"; `+script, "bash", includePath)
	cmd.Env = append(os.Environ(), extraEnv...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestVerifyArtifactAcceptsValidStandaloneBinaries(t *testing.T) {
	bashPath := requireBuildScriptTools(t)

	cases := []struct {
		name     string
		platform string
		contents []byte
	}{
		{
			name:     "linux-x86_64",
			platform: "linux-x86_64",
			contents: minimalELF64(elfMachineX86_64, "/lib64/ld-linux-x86-64.so.2"),
		},
		{
			name:     "linux-aarch64",
			platform: "linux-aarch64",
			contents: minimalELF64(elfMachineAArch64, "/lib/ld-linux-aarch64.so.1"),
		},
		{
			name:     "macos-x86_64",
			platform: "macos-x86_64",
			contents: minimalMachO64(machOCPUTypeX86_64, 3),
		},
		{
			name:     "macos-aarch64",
			platform: "macos-aarch64",
			contents: minimalMachO64(machOCPUTypeARM64, 0),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			artifact := filepath.Join(t.TempDir(), "tsui-"+tc.platform)
			if err := os.WriteFile(artifact, tc.contents, 0o755); err != nil {
				t.Fatal(err)
			}

			out, err := runIncludeScript(t, bashPath, nil, `verify_artifact "`+artifact+`" "`+tc.platform+`"`)
			if err != nil {
				t.Fatalf("verify_artifact rejected valid %s binary: %v\noutput: %s", tc.platform, err, out)
			}
		})
	}
}

func TestVerifyArtifactRejectsInvalidOrWrappedArtifacts(t *testing.T) {
	bashPath := requireBuildScriptTools(t)

	nixWrapper := []byte("#! /nix/store/5jw69mbaj5dg4l2bj58acg3gxywfszpj-bash-5.2p26/bin/bash -e\n" +
		"PATH='/nix/store/v6rwdh3zlg1xw2lcyykz2rbzg77bzyd6-wl-clipboard-2.2.1/bin':$PATH\n" +
		"export PATH\n" +
		`exec -a "$0" "/nix/store/wa1v2linn5gvg40v038h90g3p2rw6pzc-tsui-0.2.1/bin/.tsui-wrapped" "$@"` + "\n")

	cases := []struct {
		name        string
		platform    string
		contents    []byte
		mode        os.FileMode
		skipWrite   bool
		wantMessage string
	}{
		{
			name:        "nix wrapProgram bash wrapper",
			platform:    "linux-x86_64",
			contents:    nixWrapper,
			mode:        0o755,
			wantMessage: "script wrapper",
		},
		{
			name:        "env bash script",
			platform:    "macos-aarch64",
			contents:    []byte("#!/usr/bin/env bash\necho hi\n"),
			mode:        0o755,
			wantMessage: "script wrapper",
		},
		{
			name:        "unpatched nix store ELF interpreter",
			platform:    "linux-x86_64",
			contents:    minimalELF64(elfMachineX86_64, "/nix/store/dbcw19dshdwnxdv5q2g6wldj6syyvq7l-glibc-2.39-52/lib/ld-linux-x86-64.so.2"),
			mode:        0o755,
			wantMessage: "/nix/store",
		},
		{
			name:        "wrong aarch64 dynamic linker path",
			platform:    "linux-aarch64",
			contents:    minimalELF64(elfMachineAArch64, "/lib64/ld-linux-aarch64.so.2"),
			mode:        0o755,
			wantMessage: "Unexpected ELF interpreter",
		},
		{
			name:        "linux architecture mismatch",
			platform:    "linux-x86_64",
			contents:    minimalELF64(elfMachineAArch64, "/lib/ld-linux-aarch64.so.1"),
			mode:        0o755,
			wantMessage: "Unexpected binary format",
		},
		{
			name:        "macos architecture mismatch",
			platform:    "macos-x86_64",
			contents:    minimalMachO64(machOCPUTypeARM64, 0),
			mode:        0o755,
			wantMessage: "Unexpected binary format",
		},
		{
			name:        "missing file",
			platform:    "linux-x86_64",
			skipWrite:   true,
			wantMessage: "missing or empty",
		},
		{
			name:        "empty file",
			platform:    "linux-x86_64",
			contents:    nil,
			mode:        0o755,
			wantMessage: "missing or empty",
		},
		{
			name:        "non-executable binary",
			platform:    "linux-x86_64",
			contents:    minimalELF64(elfMachineX86_64, "/lib64/ld-linux-x86-64.so.2"),
			mode:        0o644,
			wantMessage: "not executable",
		},
		{
			name:        "unknown platform",
			platform:    "windows-x86_64",
			contents:    minimalELF64(elfMachineX86_64, "/lib64/ld-linux-x86-64.so.2"),
			mode:        0o755,
			wantMessage: "Unknown target platform",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			artifact := filepath.Join(t.TempDir(), "artifact")
			if !tc.skipWrite {
				if err := os.WriteFile(artifact, tc.contents, tc.mode); err != nil {
					t.Fatal(err)
				}
			}

			out, err := runIncludeScript(t, bashPath, nil, `verify_artifact "`+artifact+`" "`+tc.platform+`"`)
			if err == nil {
				t.Fatalf("expected verify_artifact to fail for %s, but it succeeded\noutput: %s", tc.name, out)
			}
			if !strings.Contains(out, tc.wantMessage) {
				t.Fatalf("output %q did not contain %q", out, tc.wantMessage)
			}
		})
	}
}

func TestDockerBuildLinuxBuildsPortableTargetAndCleansUp(t *testing.T) {
	bashPath := requireBuildScriptTools(t)

	repoRoot, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}

	writeFakeDocker := func(t *testing.T, binDir string) {
		t.Helper()
		script := "#!" + bashPath + `
set -eu
echo "$*" >> "$FAKE_DOCKER_LOG"
case "$1" in
  build|rm)
    exit 0
    ;;
  run)
    if [[ "${FAKE_DOCKER_FAIL_RUN:-0}" == "1" ]]; then
      exit 1
    fi
    exit 0
    ;;
  cp)
    dest="${@: -1}"
    cp "$FAKE_DOCKER_PAYLOAD" "$dest"
    exit 0
    ;;
  *)
    echo "unexpected docker subcommand: $1" >&2
    exit 1
    ;;
esac
`
		dockerPath := filepath.Join(binDir, "docker")
		if err := os.WriteFile(dockerPath, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("builds tsui-portable and keeps verified ELF binary", func(t *testing.T) {
		tmp := t.TempDir()
		binDir := filepath.Join(tmp, "bin")
		artifactsDir := filepath.Join(tmp, "artifacts")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Fatal(err)
		}
		logFile := filepath.Join(tmp, "docker.log")
		payloadFile := filepath.Join(tmp, "payload")
		if err := os.WriteFile(payloadFile, minimalELF64(elfMachineX86_64, "/lib64/ld-linux-x86-64.so.2"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFakeDocker(t, binDir)

		env := []string{
			"PATH=" + binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
			"TSUI_REPO_ROOT=" + repoRoot,
			"TSUI_ARTIFACTS_DIR=" + artifactsDir,
			"FAKE_DOCKER_LOG=" + logFile,
			"FAKE_DOCKER_PAYLOAD=" + payloadFile,
		}
		out, err := runIncludeScript(t, bashPath, env, "docker_build_linux linux/amd64 x86_64-linux linux-x86_64")
		if err != nil {
			t.Fatalf("docker_build_linux failed: %v\noutput: %s", err, out)
		}

		loggedBytes, err := os.ReadFile(logFile)
		if err != nil {
			t.Fatal(err)
		}
		logged := string(loggedBytes)
		if !strings.Contains(logged, "#packages.x86_64-linux.tsui-portable") {
			t.Fatalf("expected docker run to build #packages.x86_64-linux.tsui-portable, got log:\n%s", logged)
		}
		if !strings.Contains(logged, "--out-link /tmp/result") {
			t.Fatalf("expected docker run to write result outside bind mount, got log:\n%s", logged)
		}
		if !strings.Contains(logged, ":/opt/tsui:ro") {
			t.Fatalf("expected read-only repo bind mount, got log:\n%s", logged)
		}

		builtArtifact := filepath.Join(artifactsDir, "tsui-linux-x86_64")
		info, err := os.Stat(builtArtifact)
		if err != nil {
			t.Fatalf("expected output artifact %s: %v", builtArtifact, err)
		}
		if info.Mode().Perm()&0o111 == 0 {
			t.Fatalf("expected executable artifact permissions, got %v", info.Mode())
		}
	})

	t.Run("fails and deletes artifact if container outputs nix wrapper script", func(t *testing.T) {
		tmp := t.TempDir()
		binDir := filepath.Join(tmp, "bin")
		artifactsDir := filepath.Join(tmp, "artifacts")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Fatal(err)
		}
		logFile := filepath.Join(tmp, "docker.log")
		payloadFile := filepath.Join(tmp, "payload")
		wrapper := []byte("#! /nix/store/5jw69mbaj5dg4l2bj58acg3gxywfszpj-bash-5.2p26/bin/bash -e\nexec /nix/store/foo/.tsui-wrapped \"$@\"\n")
		if err := os.WriteFile(payloadFile, wrapper, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFakeDocker(t, binDir)

		env := []string{
			"PATH=" + binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
			"TSUI_REPO_ROOT=" + repoRoot,
			"TSUI_ARTIFACTS_DIR=" + artifactsDir,
			"FAKE_DOCKER_LOG=" + logFile,
			"FAKE_DOCKER_PAYLOAD=" + payloadFile,
		}
		out, err := runIncludeScript(t, bashPath, env, "docker_build_linux linux/amd64 x86_64-linux linux-x86_64")
		if err == nil {
			t.Fatalf("expected docker_build_linux to reject wrapper script, got output:\n%s", out)
		}
		if !strings.Contains(out, "script wrapper") {
			t.Fatalf("expected script wrapper error message, got:\n%s", out)
		}
		if _, statErr := os.Stat(filepath.Join(artifactsDir, "tsui-linux-x86_64")); !os.IsNotExist(statErr) {
			t.Fatalf("expected rejected wrapper artifact to be deleted, stat err = %v", statErr)
		}
	})

	t.Run("cleans up container when nix build fails", func(t *testing.T) {
		tmp := t.TempDir()
		binDir := filepath.Join(tmp, "bin")
		artifactsDir := filepath.Join(tmp, "artifacts")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Fatal(err)
		}
		logFile := filepath.Join(tmp, "docker.log")
		payloadFile := filepath.Join(tmp, "payload")
		writeFakeDocker(t, binDir)

		env := []string{
			"PATH=" + binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
			"TSUI_REPO_ROOT=" + repoRoot,
			"TSUI_ARTIFACTS_DIR=" + artifactsDir,
			"FAKE_DOCKER_LOG=" + logFile,
			"FAKE_DOCKER_PAYLOAD=" + payloadFile,
			"FAKE_DOCKER_FAIL_RUN=1",
		}
		if _, err := runIncludeScript(t, bashPath, env, "docker_build_linux linux/amd64 x86_64-linux linux-x86_64"); err == nil {
			t.Fatal("expected docker_build_linux to fail when docker run fails")
		}

		loggedBytes, err := os.ReadFile(logFile)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSpace(string(loggedBytes)), "\n")
		lastLine := lines[len(lines)-1]
		if !strings.HasPrefix(lastLine, "rm -f tsui-linux-build-x86_64-linux") {
			t.Fatalf("expected final docker call to remove failed container, got:\n%s", string(loggedBytes))
		}
	})
}

func TestBuildMacOSBuildsPortableTargetAndRejectsWrapper(t *testing.T) {
	bashPath := requireBuildScriptTools(t)

	repoRoot, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}

	writeFakeNix := func(t *testing.T, binDir string) {
		t.Helper()
		script := "#!" + bashPath + `
set -eu
echo "$*" >> "$FAKE_NIX_LOG"
out_link="./result"
while [[ $# -gt 0 ]]; do
  if [[ "$1" == "--out-link" ]]; then
    out_link="$2"
    shift 2
  else
    shift
  fi
done
mkdir -p "$out_link/bin"
cp "$FAKE_NIX_PAYLOAD" "$out_link/bin/tsui"
`
		if err := os.WriteFile(filepath.Join(binDir, "nix"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("accepts valid Mach-O binary", func(t *testing.T) {
		tmp := t.TempDir()
		binDir := filepath.Join(tmp, "bin")
		artifactsDir := filepath.Join(tmp, "artifacts")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Fatal(err)
		}
		logFile := filepath.Join(tmp, "nix.log")
		payloadFile := filepath.Join(tmp, "payload")
		if err := os.WriteFile(payloadFile, minimalMachO64(machOCPUTypeARM64, 0), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFakeNix(t, binDir)

		env := []string{
			"PATH=" + binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
			"TSUI_REPO_ROOT=" + repoRoot,
			"TSUI_ARTIFACTS_DIR=" + artifactsDir,
			"FAKE_NIX_LOG=" + logFile,
			"FAKE_NIX_PAYLOAD=" + payloadFile,
		}
		out, err := runIncludeScript(t, bashPath, env, "build_macos aarch64-darwin macos-aarch64")
		if err != nil {
			t.Fatalf("build_macos failed: %v\noutput: %s", err, out)
		}

		loggedBytes, err := os.ReadFile(logFile)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(loggedBytes), "#packages.aarch64-darwin.tsui-portable") {
			t.Fatalf("expected nix build to target #packages.aarch64-darwin.tsui-portable, got:\n%s", string(loggedBytes))
		}
		if _, err := os.Stat(filepath.Join(artifactsDir, "tsui-macos-aarch64")); err != nil {
			t.Fatalf("expected macos-aarch64 artifact: %v", err)
		}
	})

	t.Run("rejects wrapper script", func(t *testing.T) {
		tmp := t.TempDir()
		binDir := filepath.Join(tmp, "bin")
		artifactsDir := filepath.Join(tmp, "artifacts")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Fatal(err)
		}
		logFile := filepath.Join(tmp, "nix.log")
		payloadFile := filepath.Join(tmp, "payload")
		if err := os.WriteFile(payloadFile, []byte("#!/bin/sh\nexec /nix/store/foo\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFakeNix(t, binDir)

		env := []string{
			"PATH=" + binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
			"TSUI_REPO_ROOT=" + repoRoot,
			"TSUI_ARTIFACTS_DIR=" + artifactsDir,
			"FAKE_NIX_LOG=" + logFile,
			"FAKE_NIX_PAYLOAD=" + payloadFile,
		}
		if out, err := runIncludeScript(t, bashPath, env, "build_macos aarch64-darwin macos-aarch64"); err == nil {
			t.Fatalf("expected build_macos to reject wrapper script, output:\n%s", out)
		}
		if _, statErr := os.Stat(filepath.Join(artifactsDir, "tsui-macos-aarch64")); !os.IsNotExist(statErr) {
			t.Fatalf("expected rejected macOS wrapper artifact to be deleted, stat err = %v", statErr)
		}
	})
}

func TestFlakeAndDockerfileConfiguration(t *testing.T) {
	flakeBytes, err := os.ReadFile("flake.nix")
	if err != nil {
		t.Fatal(err)
	}
	flake := string(flakeBytes)
	if !strings.Contains(flake, "tsui-portable") {
		t.Fatal("expected flake.nix to expose a tsui-portable package for standalone release builds")
	}

	dockerfileBytes, err := os.ReadFile("Dockerfile.build")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dockerfileBytes), "safe.directory /opt/tsui") {
		t.Fatal("expected Dockerfile.build to configure git safe.directory for /opt/tsui")
	}
}
