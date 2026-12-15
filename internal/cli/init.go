package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"quotasim/internal/catalog"
	"quotasim/internal/config"
)

const initLong = `Create a local workload.yaml for quotasim.

Choose a preset for direct monthly counts, use --yes to accept all defaults
(typical preset, valid system IANA timezone or UTC, weekday 09:00-18:00 active
hours, no peaks), or answer a short wizard (timezone, daily tasks per workday,
hard tasks per month, optional peak counts).

An existing workload.yaml is never overwritten unless --force is set. init only
writes workload.yaml; it does not create a quality.yaml file.`

type initOptions struct {
	preset string
	yes    bool
	force  bool
	dir    string
}

func newInitCmd() *cobra.Command {
	opts := initOptions{}
	cmd := &cobra.Command{
		Use:           "init",
		Short:         "Create a local workload.yaml",
		Long:          initLong,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				err := fmt.Errorf("init takes no positional arguments, got %q", args[0])
				fmt.Fprintln(cmd.ErrOrStderr(), "Error:", err)
				return err
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := runInit(cmd, opts); err != nil {
				fmt.Fprintln(cmd.ErrOrStderr(), "Error:", err)
				return err
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&opts.preset, "preset", "", "workload preset: light, typical, heavy")
	cmd.Flags().BoolVar(&opts.yes, "yes", false, "accept defaults without the wizard")
	cmd.Flags().BoolVar(&opts.force, "force", false, "overwrite an existing workload.yaml")
	cmd.Flags().StringVar(&opts.dir, "dir", "", "directory to write workload.yaml (default: user config directory)")
	cmd.SetFlagErrorFunc(func(c *cobra.Command, err error) error {
		fmt.Fprintln(c.ErrOrStderr(), "Error:", err)
		return err
	})
	return cmd
}

func runInit(cmd *cobra.Command, opts initOptions) error {
	out := cmd.OutOrStdout()
	errOut := cmd.ErrOrStderr()

	path, err := initTargetPath(opts.dir)
	if err != nil {
		return err
	}

	var preset config.Preset
	if opts.preset != "" {
		preset, err = config.ParsePreset(opts.preset)
		if err != nil {
			return err
		}
	}

	if !opts.force {
		if _, statErr := os.Stat(path); statErr == nil {
			return fmt.Errorf("workload file already exists: %s (use --force to overwrite)", path)
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return fmt.Errorf("check workload target %s: %w", path, statErr)
		}
	}

	var workload *catalog.Workload
	switch {
	case opts.preset != "":
		timezone := resolveSystemTimezone(errOut)
		workload, err = config.PresetWorkload(preset, timezone)
	case opts.yes:
		timezone := resolveSystemTimezone(errOut)
		workload, err = config.PresetWorkload(config.PresetTypical, timezone)
	default:
		if !stdinIsInteractive(cmd) {
			return errors.New("stdin is not a terminal; run `quotasim init --yes` or use --preset light|typical|heavy")
		}
		workload, err = runWizard(cmd, out, errOut)
	}
	if err != nil {
		return err
	}

	if err := config.SaveWorkload(path, workload, opts.force); err != nil {
		return err
	}
	printInitNextSteps(out, path)
	return nil
}

func initTargetPath(dir string) (string, error) {
	if dir == "" {
		path, err := config.DefaultWorkloadPath()
		if err != nil {
			return "", fmt.Errorf("resolve default workload path: %w", err)
		}
		return path, nil
	}
	return filepath.Join(dir, "workload.yaml"), nil
}

func resolveSystemTimezone(errOut io.Writer) string {
	timezone, ok := config.SystemTimezone()
	if !ok {
		fmt.Fprintln(errOut, "warning: system timezone is not a valid IANA zone; using UTC")
	}
	return timezone
}

func printInitNextSteps(out io.Writer, path string) {
	qualityPath, err := config.DefaultQualityPath()
	if err != nil {
		qualityPath = "<user config dir>/quotasim/quality.yaml"
	}
	fmt.Fprintf(out, "Created workload: %s\n\n", path)
	fmt.Fprintln(out, "Next step: run `quotasim compare`.")
	fmt.Fprintln(out, "Local quality evidence: quotasim does not ship or distribute benchmark quality data.")
	fmt.Fprintf(out, "Provide your own quality file at %s (init does not create it).\n", qualityPath)
}

// stdinIsInteractive reports whether the command input can be prompted. Only
// the real os.Stdin is checked for a terminal; test-injected readers are
// treated as interactive.
func stdinIsInteractive(cmd *cobra.Command) bool {
	in := cmd.InOrStdin()
	f, ok := in.(*os.File)
	if !ok || f != os.Stdin {
		return true
	}
	return fileIsTerminal(f)
}

func fileIsTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	if info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	if devNull, err := os.Stat(os.DevNull); err == nil && os.SameFile(info, devNull) {
		return false
	}
	return true
}

func runWizard(cmd *cobra.Command, out, errOut io.Writer) (*catalog.Workload, error) {
	defaultTimezone, ok := config.SystemTimezone()
	if !ok {
		fmt.Fprintln(errOut, "warning: system timezone is not a valid IANA zone; using UTC")
	}

	parent := cmd.Context()
	if parent == nil {
		parent = context.Background()
	}
	ctx, stop := signal.NotifyContext(parent, os.Interrupt)
	defer stop()

	w := &wizard{
		in:     bufio.NewReader(cmd.InOrStdin()),
		out:    out,
		errOut: errOut,
		ctx:    ctx,
	}

	timezone, err := w.promptTimezone(defaultTimezone)
	if err != nil {
		return nil, wrapWizardAbort(err)
	}
	dailyPerWorkday, err := w.promptDailyPerWorkday()
	if err != nil {
		return nil, wrapWizardAbort(err)
	}
	hardPerMonth, err := w.promptHardPerMonth()
	if err != nil {
		return nil, wrapWizardAbort(err)
	}
	peaks, err := w.promptPeaks(dailyPerWorkday, hardPerMonth)
	if err != nil {
		return nil, wrapWizardAbort(err)
	}

	workload, err := config.WorkloadFromWizard(config.WizardAnswers{
		Timezone:        timezone,
		DailyPerWorkday: dailyPerWorkday,
		HardPerMonth:    hardPerMonth,
		Peaks:           peaks,
	})
	if err != nil {
		return nil, fmt.Errorf("build workload: %w", err)
	}
	return workload, nil
}

func wrapWizardAbort(err error) error {
	switch {
	case errors.Is(err, io.EOF):
		return errors.New("init canceled: input ended before the wizard completed; no workload file was written")
	case errors.Is(err, context.Canceled):
		return errors.New("init canceled; no workload file was written")
	default:
		return fmt.Errorf("read wizard input: %w", err)
	}
}

type wizard struct {
	in     *bufio.Reader
	out    io.Writer
	errOut io.Writer
	ctx    context.Context
}

func (w *wizard) readLine(prompt string) (string, error) {
	if err := w.ctx.Err(); err != nil {
		return "", err
	}
	fmt.Fprint(w.out, prompt)

	type result struct {
		line string
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		line, err := w.in.ReadString('\n')
		ch <- result{line: line, err: err}
	}()

	var res result
	select {
	case <-w.ctx.Done():
		return "", w.ctx.Err()
	case res = <-ch:
	}

	if res.err != nil && !errors.Is(res.err, io.EOF) {
		return "", res.err
	}
	line := strings.TrimRight(res.line, "\r\n")
	if strings.ContainsRune(line, '\x03') {
		return "", context.Canceled
	}
	if errors.Is(res.err, io.EOF) && line == "" {
		return "", io.EOF
	}
	return line, nil
}

func (w *wizard) promptTimezone(defaultTimezone string) (string, error) {
	for {
		line, err := w.readLine(fmt.Sprintf("Timezone [%s]: ", defaultTimezone))
		if err != nil {
			return "", err
		}
		value := strings.TrimSpace(line)
		if value == "" {
			return defaultTimezone, nil
		}
		if config.IsValidTimezone(value) {
			return value, nil
		}
		fmt.Fprintf(w.errOut, "invalid IANA timezone %q; try again (for example UTC or America/Vancouver)\n", value)
	}
}

func (w *wizard) promptDailyPerWorkday() (int, error) {
	for {
		line, err := w.readLine(fmt.Sprintf(
			"Daily tasks per workday (22 workdays/month) [%d]: ",
			config.WizardDefaultDailyPerWorkday,
		))
		if err != nil {
			return 0, err
		}
		value := config.WizardDefaultDailyPerWorkday
		if strings.TrimSpace(line) != "" {
			value, err = config.ParseNonNegativeInt(line)
			if err != nil {
				fmt.Fprintln(w.errOut, err)
				continue
			}
		}
		if _, err := config.MonthlyFromWorkdays(value); err != nil {
			fmt.Fprintln(w.errOut, err)
			continue
		}
		return value, nil
	}
}

func (w *wizard) promptHardPerMonth() (int, error) {
	for {
		line, err := w.readLine(fmt.Sprintf(
			"Hard tasks per month [%d]: ",
			config.WizardDefaultHardPerMonth,
		))
		if err != nil {
			return 0, err
		}
		value := config.WizardDefaultHardPerMonth
		if strings.TrimSpace(line) != "" {
			value, err = config.ParseNonNegativeInt(line)
			if err != nil {
				fmt.Fprintln(w.errOut, err)
				continue
			}
		}
		return value, nil
	}
}

func (w *wizard) promptPeaks(dailyPerWorkday, hardPerMonth int) (*config.PeakCounts, error) {
	dailyPerMonth, err := config.MonthlyFromWorkdays(dailyPerWorkday)
	if err != nil {
		return nil, err
	}
	const prompt = `Peak counts "five_hours_daily,five_hours_hard,week_daily,week_hard" [blank or none to skip]: `
	for {
		line, err := w.readLine(prompt)
		if err != nil {
			return nil, err
		}
		value := strings.TrimSpace(line)
		if value == "" || strings.EqualFold(value, "none") {
			return nil, nil
		}
		parts := strings.FieldsFunc(value, func(r rune) bool {
			return r == ',' || r == ' ' || r == '\t' || r == ';'
		})
		if len(parts) != 4 {
			fmt.Fprintln(w.errOut, "expected 4 comma-separated non-negative integers (or blank/none to skip)")
			continue
		}
		counts := make([]int, 4)
		valid := true
		for i, part := range parts {
			parsed, parseErr := config.ParseNonNegativeInt(part)
			if parseErr != nil {
				fmt.Fprintln(w.errOut, parseErr)
				valid = false
				break
			}
			counts[i] = parsed
		}
		if !valid {
			continue
		}
		if counts[0] > dailyPerMonth || counts[2] > dailyPerMonth ||
			counts[1] > hardPerMonth || counts[3] > hardPerMonth {
			fmt.Fprintf(
				w.errOut,
				"peak counts must not exceed per_month (daily=%d, hard=%d); try again\n",
				dailyPerMonth, hardPerMonth,
			)
			continue
		}
		return &config.PeakCounts{
			FiveHoursDaily: counts[0],
			FiveHoursHard:  counts[1],
			WeekDaily:      counts[2],
			WeekHard:       counts[3],
		}, nil
	}
}
