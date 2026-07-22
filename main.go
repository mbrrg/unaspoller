package main

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const (
	version = "v0.0.8"
)

// pollOnce polls a single API endpoint, recovering from any panic so that one
// bad response cannot take down the whole poller.
func (u *UNAS) pollOnce(url string) {
	defer func() {
		if r := recover(); r != nil {
			u.c.log.Errorf("recovered from panic while polling %s: %v", url, r)
		}
	}()
	u.c.log.Debugf("Polling %s", url)
	if err := u.doDriveAPIDef(url); err != nil {
		u.c.log.Errorf("poll of %s failed: %s", url, err)
	}
}

func (u *UNAS) mainPollLoop() error {
	pollURLs := []string{
		"/proxy/drive/api/v2/storage",
		"/proxy/drive/api/v2/systems/device-info",
		"/proxy/users/drive/api/v2/drives",
		"/proxy/drive/api/v2/systems/network-io",
	}
	for {
		u.c.log.Debugf("Starting poll")
		for _, url := range pollURLs {
			u.pollOnce(url)
		}
		u.c.log.Debugf("Sleeping for %s between polls", u.c.durBetweenPolls)
		time.Sleep(u.c.durBetweenPolls)
	}
}

func main() {
	conf := &config{}
	processFlags(conf)

	setupLogging(conf)
	conf.log.Infof("unaspoller version %s", version)

	// Setup object with login details from flags/env
	u := NewUNAS(conf.flagTarget, conf)
	u.SetUsername(u.c.flagUsername)
	// Set password, command line overrules env var
	pw := os.Getenv("UNAS_PW")
	if u.c.flagPassword != "" {
		// FIXME - this means you can't set a blank password
		// But it is unlikely that will be the case
		pw = u.c.flagPassword
	}
	u.SetPassword(pw)
	u.c.flagPassword = "" // Scrub this

	if err := u.registerAPIDefs(); err != nil {
		u.c.log.Errorf("Failed to register all API definitions: %v", err)
		return
	}

	// Register metrics and start HTTP server
	reg := prometheus.NewRegistry()
	u.m = u.newMetrics(reg)
	http.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	go func() {
		addr := fmt.Sprintf(":%d", u.c.flagMetricPort)
		if err := http.ListenAndServe(addr, nil); err != nil {
			// A failure here (e.g. port already in use) means we can never
			// serve metrics, so fail loudly rather than polling silently.
			u.c.log.Fatalf("metrics HTTP server on %s failed: %s", addr, err)
		}
	}()

	// Now we can login
	err := u.LoginUNAS()
	if err != nil {
		u.c.log.Errorf("Failed to login: %v", err)
		return
	}
	u.c.log.Debugf("Logged in as '%s'", u.username)

	if u.c.optProbe {
		// Do a single shot of a probe of the device and then exit
		u.Probe(u.c.flagProbeFile)
		u.c.log.Info("Exiting after probe mode")
		return
	}

	// Main loop
	if err := u.mainPollLoop(); err != nil {
		u.c.log.Errorf("main poll loop error: %s\n", err)
	}
	u.c.log.Info("Exiting")
}
