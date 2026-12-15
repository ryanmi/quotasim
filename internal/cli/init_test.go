package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"quotasim/internal/catalog"
	"quotasim/internal/config"
)

func setupInitEnv(t *testing.T) {
	t.Helper()
	configDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configDir)
	t.Setenv("HOME", configDir)
	t.Setenv("APPDATA", configDir)
}

func executeCli(t *testing.T, stdin *string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := NewRootCmd()
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	if stdin != nil {
		cmd.SetIn(strings.NewReader(*stdin))
	}
	cmd.SetArgs(args)
	err = cmd.Execute()
	return out.String(), errBuf.String(), err
}

func runCli(t *testing.T, stdin string, args ...string) (string, string, error) {
	t.Helper()
	return executeCli(t, &stdin, args...)
}

func readInitWorkload(t *testing.T, path string) (*catalog.Workload, string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read workload %s: %v", path, err)
	}
	loaded, err := catalog.LoadWorkload(data)
	if err != nil {
		t.Fatalf("LoadWorkload(%s): %v\n%s", path, err, data)
	}
	return loaded, string(data)
}

func TestInitPresets(t *testing.T) {
	tests := []struct {
		preset    string
		wantDaily int
		wantHard  int
	}{
		{"light", 100, 8},
		{"typical", 300, 25},
		{"heavy", 800, 60},
	}
	for _, tc := range tests {
		t.Run(tc.preset, func(t *testing.T) {
			setupInitEnv(t)
			t.Setenv("TZ", "America/Vancouver")
			dir := t.TempDir()

			stdout, stderr, err := runCli(t, "", "init", "--preset", tc.preset, "--dir", dir)
			if err != nil {
				t.Fatalf("init --preset %s error: %v\nstderr: %s", tc.preset, err, stderr)
			}
			if stderr != "" {
				t.Errorf("stderr = %q, want empty", stderr)
			}
			target := filepath.Join(dir, "workload.yaml")
			workload, content := readInitWorkload(t, target)
			if workload.Tasks[0].PerMonth != tc.wantDaily || workload.Tasks[1].PerMonth != tc.wantHard {
				t.Errorf("counts = %d/%d, want %d/%d",
					workload.Tasks[0].PerMonth, workload.Tasks[1].PerMonth, tc.wantDaily, tc.wantHard)
			}
			if workload.TimeProfile.Timezone != "America/Vancouver" {
				t.Errorf("timezone = %q, want America/Vancouver", workload.TimeProfile.Timezone)
			}
			if workload.Peaks != nil {
				t.Errorf("peaks = %+v, want nil", workload.Peaks)
			}
			if !strings.Contains(content, "# quotasim workload") {
				t.Errorf("workload YAML missing comments:\n%s", content)
			}
			if !strings.Contains(stdout, "quotasim compare") {
				t.Errorf("stdout missing next step:\n%s", stdout)
			}
			qualityPath, err := config.DefaultQualityPath()
			if err != nil {
				t.Fatalf("DefaultQualityPath error: %v", err)
			}
			if !strings.Contains(stdout, qualityPath) {
				t.Errorf("stdout missing quality path %q:\n%s", qualityPath, stdout)
			}
			if _, err := os.Stat(qualityPath); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("quality file should not be created, stat err = %v", err)
			}
		})
	}
}

func TestInitPresetInvalidTimezoneWarnsAndFallsBackUTC(t *testing.T) {
	setupInitEnv(t)
	t.Setenv("TZ", "Not/AZone")
	dir := t.TempDir()

	_, stderr, err := runCli(t, "", "init", "--preset", "light", "--dir", dir)
	if err != nil {
		t.Fatalf("init error: %v", err)
	}
	if !strings.Contains(stderr, "warning:") || !strings.Contains(stderr, "UTC") {
		t.Errorf("stderr = %q, want timezone fallback warning", stderr)
	}
	workload, _ := readInitWorkload(t, filepath.Join(dir, "workload.yaml"))
	if workload.TimeProfile.Timezone != "UTC" {
		t.Errorf("timezone = %q, want UTC", workload.TimeProfile.Timezone)
	}
}

func TestInitUnknownPreset(t *testing.T) {
	setupInitEnv(t)
	dir := t.TempDir()

	stdout, stderr, err := runCli(t, "", "init", "--preset", "turbo", "--dir", dir)
	if err == nil {
		t.Fatal("init --preset turbo error = nil, want error")
	}
	if !strings.Contains(stderr, "light|typical|heavy") {
		t.Errorf("stderr = %q, want preset list light|typical|heavy", stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "workload.yaml")); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("workload file should not exist, stat err = %v", statErr)
	}
}

func TestInitUnknownFlag(t *testing.T) {
	setupInitEnv(t)
	dir := t.TempDir()

	_, stderr, err := runCli(t, "", "init", "--bogus", "--dir", dir)
	if err == nil {
		t.Fatal("init --bogus error = nil, want error")
	}
	if !strings.Contains(stderr, "bogus") {
		t.Errorf("stderr = %q, want unknown flag mention", stderr)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "workload.yaml")); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("workload file should not exist, stat err = %v", statErr)
	}
}

func TestInitYesDefaults(t *testing.T) {
	t.Run("valid system timezone", func(t *testing.T) {
		setupInitEnv(t)
		t.Setenv("TZ", "Europe/Berlin")
		dir := t.TempDir()

		stdout, stderr, err := runCli(t, "", "init", "--yes", "--dir", dir)
		if err != nil {
			t.Fatalf("init --yes error: %v\nstderr: %s", err, stderr)
		}
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		if strings.Contains(stdout, "Timezone [") {
			t.Errorf("--yes must skip wizard, stdout:\n%s", stdout)
		}
		workload, content := readInitWorkload(t, filepath.Join(dir, "workload.yaml"))
		if workload.Tasks[0].PerMonth != 300 || workload.Tasks[1].PerMonth != 25 {
			t.Errorf("typical counts = %d/%d, want 300/25", workload.Tasks[0].PerMonth, workload.Tasks[1].PerMonth)
		}
		if workload.TimeProfile.Timezone != "Europe/Berlin" {
			t.Errorf("timezone = %q, want Europe/Berlin", workload.TimeProfile.Timezone)
		}
		wantActive := []catalog.ActiveHours{{
			Days:  []string{"mon", "tue", "wed", "thu", "fri"},
			Start: "09:00",
			End:   "18:00",
		}}
		if !reflect.DeepEqual(workload.TimeProfile.ActiveHours, wantActive) {
			t.Errorf("active_hours = %+v, want %+v", workload.TimeProfile.ActiveHours, wantActive)
		}
		if workload.Peaks != nil || strings.Contains(content, "peaks:") {
			t.Errorf("--yes must omit peaks, peaks=%+v content:\n%s", workload.Peaks, content)
		}
	})

	t.Run("invalid system timezone warning", func(t *testing.T) {
		setupInitEnv(t)
		t.Setenv("TZ", "Bad/Zone")
		dir := t.TempDir()

		_, stderr, err := runCli(t, "", "init", "--yes", "--dir", dir)
		if err != nil {
			t.Fatalf("init --yes error: %v", err)
		}
		if !strings.Contains(stderr, "warning:") || !strings.Contains(stderr, "UTC") {
			t.Errorf("stderr = %q, want timezone fallback warning", stderr)
		}
		workload, _ := readInitWorkload(t, filepath.Join(dir, "workload.yaml"))
		if workload.TimeProfile.Timezone != "UTC" {
			t.Errorf("timezone = %q, want UTC", workload.TimeProfile.Timezone)
		}
	})
}

func TestInitDefaultPath(t *testing.T) {
	setupInitEnv(t)
	t.Setenv("TZ", "UTC")

	stdout, stderr, err := runCli(t, "", "init", "--yes")
	if err != nil {
		t.Fatalf("init --yes error: %v\nstderr: %s", err, stderr)
	}
	expectedPath, err := config.DefaultWorkloadPath()
	if err != nil {
		t.Fatalf("DefaultWorkloadPath error: %v", err)
	}
	readInitWorkload(t, expectedPath)
	qualityPath, err := config.DefaultQualityPath()
	if err != nil {
		t.Fatalf("DefaultQualityPath error: %v", err)
	}
	if !strings.Contains(stdout, qualityPath) {
		t.Errorf("stdout missing quality path %q:\n%s", qualityPath, stdout)
	}
	if _, err := os.Stat(qualityPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("quality file should not be created, stat err = %v", err)
	}
	if !strings.Contains(stdout, "does not ship or distribute") {
		t.Errorf("stdout missing quality data notice:\n%s", stdout)
	}
}

func TestInitRelativeDirCreatesDirectories(t *testing.T) {
	setupInitEnv(t)
	t.Setenv("TZ", "UTC")
	workDir := t.TempDir()
	t.Chdir(workDir)

	_, stderr, err := runCli(t, "", "init", "--preset", "light", "--dir", filepath.Join("nested", "relative"))
	if err != nil {
		t.Fatalf("init relative --dir error: %v\nstderr: %s", err, stderr)
	}
	target := filepath.Join(workDir, "nested", "relative", "workload.yaml")
	readInitWorkload(t, target)
}

func TestInitRefusesOverwriteWithoutForce(t *testing.T) {
	setupInitEnv(t)
	t.Setenv("TZ", "UTC")
	dir := t.TempDir()
	target := filepath.Join(dir, "workload.yaml")
	const sentinel = "keep: existing\n"
	if err := os.WriteFile(target, []byte(sentinel), 0o644); err != nil {
		t.Fatalf("write sentinel: %v", err)
	}

	stdout, stderr, err := runCli(t, "", "init", "--preset", "light", "--yes", "--dir", dir)
	if err == nil {
		t.Fatal("init over existing workload error = nil, want error")
	}
	if !strings.Contains(stderr, "exists") || !strings.Contains(stderr, "--force") {
		t.Errorf("stderr = %q, want overwrite refusal with --force hint", stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	got, readErr := os.ReadFile(target)
	if readErr != nil {
		t.Fatalf("read sentinel: %v", readErr)
	}
	if string(got) != sentinel {
		t.Errorf("existing file modified to %q", got)
	}

	_, stderr, err = runCli(t, "", "init", "--preset", "heavy", "--force", "--dir", dir)
	if err != nil {
		t.Fatalf("init --force error: %v\nstderr: %s", err, stderr)
	}
	workload, _ := readInitWorkload(t, target)
	if workload.Tasks[0].PerMonth != 800 || workload.Tasks[1].PerMonth != 60 {
		t.Errorf("heavy counts = %d/%d, want 800/60", workload.Tasks[0].PerMonth, workload.Tasks[1].PerMonth)
	}
}

func TestInitWizardAnswersAndDefaults(t *testing.T) {
	t.Run("explicit answers with peaks", func(t *testing.T) {
		setupInitEnv(t)
		t.Setenv("TZ", "UTC")
		dir := t.TempDir()
		input := "America/New_York\n10\n30\n12,2,90,8\n"

		stdout, stderr, err := runCli(t, input, "init", "--dir", dir)
		if err != nil {
			t.Fatalf("wizard init error: %v\nstderr: %s", err, stderr)
		}
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		for _, prompt := range []string{"Timezone [UTC]:", "Daily tasks per workday", "Hard tasks per month", "Peak counts"} {
			if !strings.Contains(stdout, prompt) {
				t.Errorf("stdout missing prompt %q:\n%s", prompt, stdout)
			}
		}
		workload, _ := readInitWorkload(t, filepath.Join(dir, "workload.yaml"))
		if workload.TimeProfile.Timezone != "America/New_York" {
			t.Errorf("timezone = %q, want America/New_York", workload.TimeProfile.Timezone)
		}
		if workload.Tasks[0].PerMonth != 220 || workload.Tasks[1].PerMonth != 30 {
			t.Errorf("counts = %d/%d, want 220/30", workload.Tasks[0].PerMonth, workload.Tasks[1].PerMonth)
		}
		if workload.Peaks == nil {
			t.Fatal("peaks = nil, want values")
		}
		if workload.Peaks.FiveHours["daily"] != 12 || workload.Peaks.FiveHours["hard"] != 2 ||
			workload.Peaks.Week["daily"] != 90 || workload.Peaks.Week["hard"] != 8 {
			t.Errorf("peaks = %+v, want 12/2/90/8", workload.Peaks)
		}
	})

	t.Run("default answers omit peaks", func(t *testing.T) {
		setupInitEnv(t)
		t.Setenv("TZ", "America/Vancouver")
		dir := t.TempDir()
		input := "\n\n\n\n"

		stdout, stderr, err := runCli(t, input, "init", "--dir", dir)
		if err != nil {
			t.Fatalf("wizard default init error: %v\nstderr: %s", err, stderr)
		}
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		if !strings.Contains(stdout, "Timezone [America/Vancouver]:") {
			t.Errorf("stdout missing system tz default:\n%s", stdout)
		}
		workload, content := readInitWorkload(t, filepath.Join(dir, "workload.yaml"))
		if workload.TimeProfile.Timezone != "America/Vancouver" {
			t.Errorf("timezone = %q, want America/Vancouver", workload.TimeProfile.Timezone)
		}
		if workload.Tasks[0].PerMonth != 14*22 || workload.Tasks[1].PerMonth != 25 {
			t.Errorf("counts = %d/%d, want %d/25", workload.Tasks[0].PerMonth, workload.Tasks[1].PerMonth, 14*22)
		}
		if workload.Peaks != nil || strings.Contains(content, "peaks:") {
			t.Errorf("defaults must omit peaks, peaks=%+v content:\n%s", workload.Peaks, content)
		}
	})

	t.Run("none skips peaks and zero is valid", func(t *testing.T) {
		setupInitEnv(t)
		t.Setenv("TZ", "UTC")
		dir := t.TempDir()

		_, stderr, err := runCli(t, "UTC\n0\n0\nnone\n", "init", "--dir", dir)
		if err != nil {
			t.Fatalf("wizard zero init error: %v\nstderr: %s", err, stderr)
		}
		workload, content := readInitWorkload(t, filepath.Join(dir, "workload.yaml"))
		if workload.Tasks[0].PerMonth != 0 || workload.Tasks[1].PerMonth != 0 {
			t.Errorf("counts = %d/%d, want 0/0", workload.Tasks[0].PerMonth, workload.Tasks[1].PerMonth)
		}
		if workload.Peaks != nil || strings.Contains(content, "peaks:") {
			t.Errorf("none must omit peaks, peaks=%+v", workload.Peaks)
		}
	})

	t.Run("invalid system timezone default warns", func(t *testing.T) {
		setupInitEnv(t)
		t.Setenv("TZ", "Bad/Zone")
		dir := t.TempDir()

		stdout, stderr, err := runCli(t, "\n\n\n\n", "init", "--dir", dir)
		if err != nil {
			t.Fatalf("wizard fallback init error: %v", err)
		}
		if !strings.Contains(stderr, "warning:") || !strings.Contains(stderr, "UTC") {
			t.Errorf("stderr = %q, want timezone fallback warning", stderr)
		}
		if !strings.Contains(stdout, "Timezone [UTC]:") {
			t.Errorf("stdout missing UTC default:\n%s", stdout)
		}
		workload, _ := readInitWorkload(t, filepath.Join(dir, "workload.yaml"))
		if workload.TimeProfile.Timezone != "UTC" {
			t.Errorf("timezone = %q, want UTC", workload.TimeProfile.Timezone)
		}
	})
}

func TestInitWizardRepromptsOnInvalidInput(t *testing.T) {
	setupInitEnv(t)
	t.Setenv("TZ", "UTC")
	dir := t.TempDir()
	input := strings.Join([]string{
		"Bad/Zone",
		"America/New_York",
		"-1",
		"abc",
		"99999999999999999999999999",
		"2",
		"-3",
		"25",
		"45,1,10,5",
		"12,2,46,8",
		"12,2,44,8",
	}, "\n") + "\n"

	stdout, stderr, err := runCli(t, input, "init", "--dir", dir)
	if err != nil {
		t.Fatalf("wizard reprompt init error: %v\nstderr: %s", err, stderr)
	}
	if !strings.Contains(stdout, "Daily tasks per workday") {
		t.Errorf("stdout missing daily prompt:\n%s", stdout)
	}
	for _, want := range []string{"invalid IANA timezone", "non-negative integer", "out of range", "must not exceed per_month"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing %q:\n%s", want, stderr)
		}
	}
	workload, _ := readInitWorkload(t, filepath.Join(dir, "workload.yaml"))
	if workload.TimeProfile.Timezone != "America/New_York" {
		t.Errorf("timezone = %q, want America/New_York", workload.TimeProfile.Timezone)
	}
	if workload.Tasks[0].PerMonth != 44 || workload.Tasks[1].PerMonth != 25 {
		t.Errorf("counts = %d/%d, want 44/25", workload.Tasks[0].PerMonth, workload.Tasks[1].PerMonth)
	}
	if workload.Peaks == nil || workload.Peaks.Week["daily"] != 44 || workload.Peaks.FiveHours["daily"] != 12 {
		t.Errorf("peaks = %+v, want five_hours.daily=12 week.daily=44", workload.Peaks)
	}
}

func TestInitWizardEOFAndCancelWriteNothing(t *testing.T) {
	t.Run("eof", func(t *testing.T) {
		setupInitEnv(t)
		t.Setenv("TZ", "UTC")
		dir := t.TempDir()

		_, stderr, err := runCli(t, "UTC\n10\n", "init", "--dir", dir)
		if err == nil {
			t.Fatal("wizard EOF error = nil, want error")
		}
		if !strings.Contains(stderr, "canceled") {
			t.Errorf("stderr = %q, want cancellation error", stderr)
		}
		if _, statErr := os.Stat(filepath.Join(dir, "workload.yaml")); !errors.Is(statErr, os.ErrNotExist) {
			t.Errorf("workload file should not exist, stat err = %v", statErr)
		}
	})

	t.Run("ctrl-c byte", func(t *testing.T) {
		setupInitEnv(t)
		t.Setenv("TZ", "UTC")
		dir := t.TempDir()

		_, stderr, err := runCli(t, "\x03\n", "init", "--dir", dir)
		if err == nil {
			t.Fatal("wizard cancel error = nil, want error")
		}
		if !strings.Contains(stderr, "canceled") {
			t.Errorf("stderr = %q, want cancellation error", stderr)
		}
		if _, statErr := os.Stat(filepath.Join(dir, "workload.yaml")); !errors.Is(statErr, os.ErrNotExist) {
			t.Errorf("workload file should not exist, stat err = %v", statErr)
		}
	})

	t.Run("canceled context", func(t *testing.T) {
		setupInitEnv(t)
		t.Setenv("TZ", "UTC")
		dir := t.TempDir()
		cmd := NewRootCmd()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		cmd.SetContext(ctx)
		var out, errBuf bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errBuf)
		cmd.SetIn(strings.NewReader("UTC\n"))
		cmd.SetArgs([]string{"init", "--dir", dir})
		if err := cmd.Execute(); err == nil {
			t.Fatal("wizard canceled context error = nil, want error")
		}
		if !strings.Contains(errBuf.String(), "canceled") {
			t.Errorf("stderr = %q, want cancellation error", errBuf.String())
		}
		if _, statErr := os.Stat(filepath.Join(dir, "workload.yaml")); !errors.Is(statErr, os.ErrNotExist) {
			t.Errorf("workload file should not exist, stat err = %v", statErr)
		}
	})

	t.Run("force does not overwrite on cancel", func(t *testing.T) {
		setupInitEnv(t)
		t.Setenv("TZ", "UTC")
		dir := t.TempDir()
		target := filepath.Join(dir, "workload.yaml")
		const sentinel = "preserve: true\n"
		if err := os.WriteFile(target, []byte(sentinel), 0o644); err != nil {
			t.Fatalf("write sentinel: %v", err)
		}

		_, _, err := runCli(t, "UTC\n", "init", "--force", "--dir", dir)
		if err == nil {
			t.Fatal("wizard EOF with --force error = nil, want error")
		}
		got, readErr := os.ReadFile(target)
		if readErr != nil {
			t.Fatalf("read sentinel: %v", readErr)
		}
		if string(got) != sentinel {
			t.Errorf("existing file changed to %q", got)
		}
	})
}

func TestInitNonTTYStdinRequiresYesOrPreset(t *testing.T) {
	setupInitEnv(t)
	t.Setenv("TZ", "UTC")
	dir := t.TempDir()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	if err := w.Close(); err != nil {
		_ = r.Close()
		t.Fatalf("close pipe writer: %v", err)
	}
	origStdin := os.Stdin
	os.Stdin = r
	defer func() {
		os.Stdin = origStdin
		_ = r.Close()
	}()

	stdout, stderr, err := executeCli(t, nil, "init", "--dir", dir)
	if err == nil {
		t.Fatal("non-TTY init without --yes/--preset error = nil, want error")
	}
	if !strings.Contains(stderr, "--yes") || !strings.Contains(stderr, "--preset") {
		t.Errorf("stderr = %q, want hints for --yes and --preset", stderr)
	}
	if strings.Contains(stdout, "Timezone [") {
		t.Errorf("non-TTY init must not enter wizard; stdout:\n%s", stdout)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "workload.yaml")); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("workload file should not exist, stat err = %v", statErr)
	}

	// --yes and --preset skip the wizard and work even with non-TTY stdin.
	yesDir := t.TempDir()
	if _, stderr, err := executeCli(t, nil, "init", "--yes", "--dir", yesDir); err != nil {
		t.Fatalf("non-TTY init --yes error: %v\nstderr: %s", err, stderr)
	}
	readInitWorkload(t, filepath.Join(yesDir, "workload.yaml"))

	presetDir := t.TempDir()
	if _, stderr, err := executeCli(t, nil, "init", "--preset", "light", "--dir", presetDir); err != nil {
		t.Fatalf("non-TTY init --preset error: %v\nstderr: %s", err, stderr)
	}
	readInitWorkload(t, filepath.Join(presetDir, "workload.yaml"))
}

func TestStdinIsInteractiveTreatsInjectedReaderAsInteractive(t *testing.T) {
	cmd := NewRootCmd()
	cmd.SetIn(strings.NewReader(""))
	if !stdinIsInteractive(cmd) {
		t.Error("injected reader should be treated as interactive")
	}
}
