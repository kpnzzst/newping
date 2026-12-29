package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"
)

// EngineMode selects which ping backend to use.
type EngineMode string

const (
	EngineAuto   EngineMode = "auto"
	EngineICMP   EngineMode = "icmp"
	EngineSystem EngineMode = "system"
)

// Config holds parsed CLI arguments.
type Config struct {
	Target       string
	Count        int
	Continuous   bool
	Interval     time.Duration
	Timeout      time.Duration
	IPv4         bool
	IPv6         bool
	Engine       EngineMode
	ShowPublicIP bool
	NoColor      bool
	ShowVersion  bool
	ShowHelp     bool
}

// Parse parses command-line arguments allowing flags both before and after the target.
func Parse(args []string, errOut io.Writer) (Config, error) {
	cfg := Config{
		Count:        4,
		Interval:     time.Second,
		Timeout:      2 * time.Second,
		IPv4:         true,
		IPv6:         true,
		Engine:       EngineAuto,
		ShowPublicIP: true,
	}

	fs := flag.NewFlagSet("newping", flag.ContinueOnError)
	fs.SetOutput(errOut)

	var (
		countFlag      int
		continuousFlag bool
		intervalFlag   time.Duration
		timeoutFlag    time.Duration
		ipv4Only       bool
		ipv6Only       bool
		engineStr      string
		noPublicIP     bool
		noColor        bool
		showVersion    bool
		showHelp       bool
	)

	fs.IntVar(&countFlag, "c", 4, "number of pings per IP family")
	fs.IntVar(&countFlag, "count", 4, "number of pings per IP family")
	fs.BoolVar(&continuousFlag, "t", false, "ping continuously until Ctrl+C")
	fs.BoolVar(&continuousFlag, "continuous", false, "ping continuously until Ctrl+C")
	fs.DurationVar(&intervalFlag, "i", time.Second, "interval between pings (e.g. 500ms, 1s)")
	fs.DurationVar(&intervalFlag, "interval", time.Second, "interval between pings (e.g. 500ms, 1s)")
	fs.DurationVar(&timeoutFlag, "W", 2*time.Second, "timeout waiting for each reply (e.g. 2s)")
	fs.DurationVar(&timeoutFlag, "timeout", 2*time.Second, "timeout waiting for each reply (e.g. 2s)")
	fs.BoolVar(&ipv4Only, "4", false, "only resolve and ping IPv4")
	fs.BoolVar(&ipv4Only, "ipv4-only", false, "only resolve and ping IPv4")
	fs.BoolVar(&ipv6Only, "6", false, "only resolve and ping IPv6")
	fs.BoolVar(&ipv6Only, "ipv6-only", false, "only resolve and ping IPv6")
	fs.StringVar(&engineStr, "engine", string(EngineAuto), "ping engine: auto, icmp, or system")
	fs.BoolVar(&noPublicIP, "no-public-ip", false, "skip fetching public IPv4/IPv6 addresses")
	fs.BoolVar(&noColor, "no-color", false, "disable colored output")
	fs.BoolVar(&showVersion, "v", false, "print version and exit")
	fs.BoolVar(&showVersion, "version", false, "print version and exit")
	fs.BoolVar(&showHelp, "h", false, "print help and exit")
	fs.BoolVar(&showHelp, "help", false, "print help and exit")

	fs.Usage = func() {
		PrintUsage(errOut)
	}

	reordered := reorderArgs(args)
	if err := fs.Parse(reordered); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			cfg.ShowHelp = true
			return cfg, nil
		}
		return Config{}, err
	}

	cfg.Count = countFlag
	cfg.Continuous = continuousFlag
	cfg.Interval = intervalFlag
	cfg.Timeout = timeoutFlag
	cfg.NoColor = noColor
	cfg.ShowPublicIP = !noPublicIP
	cfg.ShowVersion = showVersion
	cfg.ShowHelp = showHelp

	if cfg.ShowHelp || cfg.ShowVersion {
		return cfg, nil
	}

	if ipv4Only && ipv6Only {
		return Config{}, errors.New("cannot specify both -4 and -6")
	}
	if ipv4Only {
		cfg.IPv4 = true
		cfg.IPv6 = false
	} else if ipv6Only {
		cfg.IPv4 = false
		cfg.IPv6 = true
	}

	switch EngineMode(strings.ToLower(strings.TrimSpace(engineStr))) {
	case EngineAuto:
		cfg.Engine = EngineAuto
	case EngineICMP:
		cfg.Engine = EngineICMP
	case EngineSystem:
		cfg.Engine = EngineSystem
	default:
		return Config{}, fmt.Errorf("invalid --engine value %q (must be auto, icmp, or system)", engineStr)
	}

	if !cfg.Continuous && cfg.Count < 1 {
		return Config{}, fmt.Errorf("invalid count %d (must be >= 1)", cfg.Count)
	}
	if cfg.Interval <= 0 {
		return Config{}, fmt.Errorf("invalid interval %s (must be > 0)", cfg.Interval)
	}
	if cfg.Timeout <= 0 {
		return Config{}, fmt.Errorf("invalid timeout %s (must be > 0)", cfg.Timeout)
	}

	positional := fs.Args()
	if len(positional) == 0 {
		return Config{}, errors.New("missing target host or IP address")
	}
	if len(positional) > 1 {
		return Config{}, fmt.Errorf("expected a single target host, got %d arguments", len(positional))
	}
	cfg.Target = positional[0]

	return cfg, nil
}

// PrintUsage writes CLI help text to w.
func PrintUsage(w io.Writer) {
	fmt.Fprintln(w, "newping - cross-platform IPv4/IPv6 terminal ping tool")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  newping [flags] <host|ip>")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Examples:")
	fmt.Fprintln(w, "  newping www.google.com")
	fmt.Fprintln(w, "  newping www.google.com -c 6")
	fmt.Fprintln(w, "  newping -t 1.1.1.1")
	fmt.Fprintln(w, "  newping -6 www.google.com --engine system")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintln(w, "  -c, --count <n>          Number of pings per IP family (default 4)")
	fmt.Fprintln(w, "  -t, --continuous         Ping continuously until Ctrl+C")
	fmt.Fprintln(w, "  -i, --interval <dur>     Delay between pings (default 1s)")
	fmt.Fprintln(w, "  -W, --timeout <dur>      Timeout waiting for each reply (default 2s)")
	fmt.Fprintln(w, "  -4, --ipv4-only          Only resolve and ping IPv4")
	fmt.Fprintln(w, "  -6, --ipv6-only          Only resolve and ping IPv6")
	fmt.Fprintln(w, "      --engine <mode>      Ping engine: auto, icmp, or system (default auto)")
	fmt.Fprintln(w, "      --no-public-ip       Skip fetching public IPv4/IPv6 addresses")
	fmt.Fprintln(w, "      --no-color           Disable colored terminal output")
	fmt.Fprintln(w, "  -v, --version            Print version and exit")
	fmt.Fprintln(w, "  -h, --help               Print help and exit")
}

// valueFlags lists flags that consume the following argument when passed without '='.
var valueFlags = map[string]bool{
	"-c":         true,
	"--count":    true,
	"-i":         true,
	"--interval": true,
	"-W":         true,
	"--timeout":  true,
	"--engine":   true,
}

// reorderArgs moves flags before positional arguments so Go's flag package
// accepts invocations like `newping www.google.com -c 2`.
func reorderArgs(args []string) []string {
	var flags []string
	var positional []string

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			flags = append(flags, arg)
			if !strings.Contains(arg, "=") && valueFlags[arg] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
		} else {
			positional = append(positional, arg)
		}
	}

	return append(flags, positional...)
}
