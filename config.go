package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/op/go-logging"
)

type config struct {
	// Global config
	optDebug          bool // Global debug flag
	optLogRawJSON     bool // Log the raw JSON in debug even if it is fine
	optVerifySSL      bool
	optStrictValidate bool // Validate API responses against expected values (noisy)
	optProbe          bool // Probe mode
	durBetweenPolls   time.Duration
	durBetweenProbes  time.Duration
	nos429retries     int
	durAfter429       time.Duration
	flagTarget        string
	flagUsername      string
	flagPassword      string
	flagMetricPort    int
	flagProbeFile     string
	flagMetricPrefix  string
	// global objs
	log *logging.Logger
}

func printVersion() {
	fmt.Printf("unaspoller %s\n", version)
}

// Process command line flags
func processFlags(c *config) {
	var flagDurBetweenPolls, flagDurBetweenProbes, flagDurAfter429 string
	var optVersion bool

	flag.BoolVar(&optVersion, "version", false, "print version information")
	flag.StringVar(&c.flagUsername, "username", "unifipoller", "username to connect to UNAS device")
	flag.StringVar(&c.flagPassword, "password", "", "password to connect to UNAS device")
	flag.StringVar(&c.flagTarget, "target", "192.168.1.1", "Hostname or IP address of UNAS device")
	flag.BoolVar(&c.optProbe, "probe", false, "probe known URLs once dumping info and stopping")
	flag.StringVar(&c.flagProbeFile, "probefile", "unaspoller-probe.txt", "Filename for -probe mode output")
	flag.BoolVar(&c.optDebug, "debug", false, "enable debug mode")
	flag.BoolVar(&c.optVerifySSL, "verifyssl", true, "verify SSL certificates")
	flag.BoolVar(&c.optStrictValidate, "strictvalidate", false, "log validation errors for unexpected/unseen API values (noisy; off by default)")
	flag.BoolVar(&c.optLogRawJSON, "lograwjson", false, "log the raw JSON received even if it is good")
	flag.StringVar(&flagDurBetweenPolls, "pollinterval", "15s", "Sleep duration between polls")
	flag.StringVar(&flagDurBetweenProbes, "probeinterval", "2s", "Sleep duration between polls in probe mode")
	flag.IntVar(&c.flagMetricPort, "metricport", 8090, "Port to listen on for /metrics endpoint")
	flag.IntVar(&c.nos429retries, "max429retries", 5, "Maximum number of attempts (>=1) if 429 received")
	flag.StringVar(&flagDurAfter429, "retrydelay", "2s", "Time to wait until retry if 429 received")
	flag.StringVar(&c.flagMetricPrefix, "metricprefix", "unas", "Prefix for metrics")
	// Deprecated alias for the misspelled original flag; kept for compatibility.
	flag.StringVar(&c.flagMetricPrefix, "metrixprefix", "unas", "Deprecated alias for -metricprefix")
	// TODO - metrics host

	flag.Parse()

	// Resolve configuration from environment variables (see applyEnvOverrides
	// for precedence) before validating the parsed values.
	applyEnvOverrides(c)

	// The poll interval can also come from UNAS_POLLINTERVAL. It is a duration
	// string parsed below, so resolve it here (flag > env > default).
	flagDurBetweenPolls = envString(isFlagSet("pollinterval"), flagDurBetweenPolls, os.Getenv("UNAS_POLLINTERVAL"))

	if tDur, err := time.ParseDuration(flagDurBetweenPolls); err == nil {
		c.durBetweenPolls = tDur
	} else {
		fmt.Printf("ERROR: failed to parse -pollinterval value of [%s]: %s\n", flagDurBetweenPolls, err)
		os.Exit(1)
	}

	if tDur, err := time.ParseDuration(flagDurBetweenProbes); err == nil {
		c.durBetweenProbes = tDur
	} else {
		fmt.Printf("ERROR: failed to parse -probeinterval value of [%s]: %s\n", flagDurBetweenProbes, err)
		os.Exit(1)
	}

	if tDur, err := time.ParseDuration(flagDurAfter429); err == nil {
		c.durAfter429 = tDur
	} else {
		fmt.Printf("ERROR: failed to parse -retrydelay value of [%s]: %s\n", flagDurAfter429, err)
		os.Exit(2)
	}

	// nos429retries is used as an attempt count; a value below 1 would mean no
	// request is ever made, so clamp it.
	if c.nos429retries < 1 {
		fmt.Printf("WARNING: -max429retries must be at least 1, using 1\n")
		c.nos429retries = 1
	}

	if optVersion {
		printVersion()
		os.Exit(0)
	}
}

// isFlagSet reports whether the named flag was explicitly set on the command
// line (as opposed to left at its default).
func isFlagSet(name string) bool {
	set := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == name {
			set = true
		}
	})
	return set
}

// envString returns envVal when the flag was not set on the command line and
// envVal is non-empty; otherwise it returns the existing flag value. This gives
// the precedence: command-line flag > environment variable > default.
func envString(flagSet bool, flagVal, envVal string) string {
	if flagSet || envVal == "" {
		return flagVal
	}
	return envVal
}

// envBool is the boolean equivalent of envString. An unparseable env value is
// reported via the returned error and leaves the flag value unchanged.
func envBool(flagSet bool, flagVal bool, envVal string) (bool, error) {
	if flagSet || envVal == "" {
		return flagVal, nil
	}
	b, err := strconv.ParseBool(envVal)
	if err != nil {
		return flagVal, err
	}
	return b, nil
}

// applyEnvOverrides fills configuration from environment variables for any flag
// that was not explicitly set on the command line:
//
//	UNAS_HOSTNAME       -> -target
//	UNAS_USERNAME       -> -username
//	UNAS_PASSWORD       -> -password
//	UNAS_VERIFYSSL      -> -verifyssl
//	UNAS_STRICTVALIDATE -> -strictvalidate
func applyEnvOverrides(c *config) {
	setOnCmdLine := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { setOnCmdLine[f.Name] = true })

	c.flagTarget = envString(setOnCmdLine["target"], c.flagTarget, os.Getenv("UNAS_HOSTNAME"))
	c.flagUsername = envString(setOnCmdLine["username"], c.flagUsername, os.Getenv("UNAS_USERNAME"))
	c.flagPassword = envString(setOnCmdLine["password"], c.flagPassword, os.Getenv("UNAS_PASSWORD"))

	if v, err := envBool(setOnCmdLine["verifyssl"], c.optVerifySSL, os.Getenv("UNAS_VERIFYSSL")); err != nil {
		fmt.Printf("WARNING: ignoring invalid UNAS_VERIFYSSL value [%s] (want true/false)\n", os.Getenv("UNAS_VERIFYSSL"))
	} else {
		c.optVerifySSL = v
	}

	if v, err := envBool(setOnCmdLine["strictvalidate"], c.optStrictValidate, os.Getenv("UNAS_STRICTVALIDATE")); err != nil {
		fmt.Printf("WARNING: ignoring invalid UNAS_STRICTVALIDATE value [%s] (want true/false)\n", os.Getenv("UNAS_STRICTVALIDATE"))
	} else {
		c.optStrictValidate = v
	}
}
