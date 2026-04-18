package cli

import (
	"bytes"
	"errors"
	"runtime"
	"testing"
)

func TestParse_Defaults(t *testing.T) {
	var stderr bytes.Buffer
	cfg, err := Parse("photree", []string{"/a", "/b"}, &stderr)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if cfg.Source != "/a" || cfg.Target != "/b" {
		t.Errorf("positional args: %q %q", cfg.Source, cfg.Target)
	}
	if cfg.DryRun || cfg.Verbose || cfg.Recursive || cfg.Help {
		t.Errorf("bool flags should be false by default: %+v", cfg)
	}
	if cfg.Jobs != runtime.NumCPU() {
		t.Errorf("jobs default: got %d want %d", cfg.Jobs, runtime.NumCPU())
	}
}

func TestParse_BooleanFlags(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want Config
	}{
		{
			name: "-n -v -r",
			args: []string{"-n", "-v", "-r", "/a", "/b"},
			want: Config{DryRun: true, Verbose: true, Recursive: true},
		},
		{
			name: "long forms",
			args: []string{"--dry-run", "--verbose", "--recursive", "/a", "/b"},
			want: Config{DryRun: true, Verbose: true, Recursive: true},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			cfg, err := Parse("photree", tc.args, &stderr)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.DryRun != tc.want.DryRun || cfg.Verbose != tc.want.Verbose || cfg.Recursive != tc.want.Recursive {
				t.Errorf("got %+v want subset %+v", cfg, tc.want)
			}
		})
	}
}

func TestParse_JobsFlag(t *testing.T) {
	var stderr bytes.Buffer
	cfg, err := Parse("photree", []string{"-j", "3", "/a", "/b"}, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Jobs != 3 {
		t.Errorf("jobs: got %d want 3", cfg.Jobs)
	}
}

func TestParse_JobsZeroRejected(t *testing.T) {
	var stderr bytes.Buffer
	_, err := Parse("photree", []string{"-j", "0", "/a", "/b"}, &stderr)
	if err == nil {
		t.Fatal("expected error for --jobs 0")
	}
}

func TestParse_JobsNegativeRejected(t *testing.T) {
	var stderr bytes.Buffer
	_, err := Parse("photree", []string{"--jobs", "-1", "/a", "/b"}, &stderr)
	if err == nil {
		t.Fatal("expected error for --jobs -1")
	}
}

func TestParse_HelpReturnsSentinel(t *testing.T) {
	var stderr bytes.Buffer
	_, err := Parse("photree", []string{"-h"}, &stderr)
	if !errors.Is(err, ErrHelpRequested) {
		t.Errorf("got %v want ErrHelpRequested", err)
	}
}

func TestParse_WrongPositionalCount(t *testing.T) {
	var stderr bytes.Buffer
	if _, err := Parse("photree", []string{"only-one"}, &stderr); err == nil {
		t.Error("expected error for 1 positional arg")
	}
	if _, err := Parse("photree", []string{"a", "b", "c"}, &stderr); err == nil {
		t.Error("expected error for 3 positional args")
	}
	if _, err := Parse("photree", []string{}, &stderr); err == nil {
		t.Error("expected error for 0 positional args")
	}
}
