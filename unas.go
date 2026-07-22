package main

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"os"
	"time"
)

// httpClientTimeout bounds each request (including body read) so a hung device
// cannot stall the poll loop indefinitely.
const httpClientTimeout = 30 * time.Second

type UNAS struct {
	username  string
	password  string
	target    string
	baseURL   string
	client    *http.Client
	csrf      string
	m         *metrics
	probeFile *os.File
	c         *config
	apidefs   map[string]*UNASDriveAPIDef
}

func NewUNAS(ip string, c *config) *UNAS {
	ret := UNAS{}
	ret.target = ip
	ret.baseURL = fmt.Sprintf("https://%s", ip)
	ret.apidefs = make(map[string]*UNASDriveAPIDef)
	ret.c = c
	// A cookie jar lets the client manage the session cookie across requests
	// and relogins, replacing the manual (and buggy) cookie handling.
	jar, err := cookiejar.New(nil)
	if err != nil {
		// cookiejar.New(nil) never returns an error today, but guard anyway.
		c.log.Errorf("failed to create cookie jar: %s", err)
	}
	ret.client = &http.Client{
		Timeout: httpClientTimeout,
		Jar:     jar,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: !c.optVerifySSL},
		},
	}
	return &ret
}

func (u *UNAS) SetUsername(un string) {
	u.username = un
}

func (u *UNAS) SetPassword(pw string) {
	u.password = pw
}
