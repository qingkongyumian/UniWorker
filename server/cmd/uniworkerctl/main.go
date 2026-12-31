// uniworkerctl uses a scoped task token. No credentials are written to disk.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

const usage = "UNIWORKER_URL and UNIWORKER_TOKEN required. Commands: employees | tasks | show ID | messages ID | cancel ID | start EMPLOYEE | reply ID CHECKPOINT | retry ID CHECKPOINT. Provide prompt on stdin for start, reply and retry."

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run(args []string) error {
	if len(args) == 0 || args[0] == "--help" {
		fmt.Println(usage)
		return nil
	}
	base, err := url.Parse(os.Getenv("UNIWORKER_URL"))
	token := os.Getenv("UNIWORKER_TOKEN")
	if err != nil || base.Host == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" || token == "" {
		return errors.New(usage)
	}
	if base.Scheme != "https" && !(base.Scheme == "http" && (base.Hostname() == "localhost" || base.Hostname() == "127.0.0.1" || base.Hostname() == "::1")) {
		return errors.New("use HTTPS or loopback")
	}
	method, path := "GET", "tasks"
	var body []byte
	for _, a := range args[1:] {
		if !regexp.MustCompile(`^[A-Za-z0-9_-]+$`).MatchString(a) {
			return errors.New("invalid identifier")
		}
	}
	switch {
	case len(args) == 1 && (args[0] == "employees" || args[0] == "tasks"):
		path = args[0]
	case len(args) == 2 && (args[0] == "show" || args[0] == "messages" || args[0] == "cancel"):
		path += "/" + args[1]
		if args[0] != "show" {
			path += "/" + args[0]
		}
		if args[0] == "cancel" {
			method = "POST"
		}
	case len(args) == 2 && args[0] == "start", len(args) == 3 && (args[0] == "reply" || args[0] == "retry"):
		method = "POST"
		b, err := io.ReadAll(io.LimitReader(os.Stdin, 32001))
		if err != nil || len(b) > 32000 {
			return errors.New("invalid prompt")
		}
		text := strings.TrimSpace(string(b))
		if args[0] == "start" {
			body, _ = json.Marshal(map[string]any{"employeeId": args[1], "prompt": text, "selection": map[string]any{"agent": "eino", "skills": []string{}, "tools": []string{}}})
		} else {
			path += "/" + args[1] + "/messages"
			body, _ = json.Marshal(map[string]any{"text": text, "checkpoint": args[2], "retry": args[0] == "retry"})
		}
	default:
		return errors.New(usage)
	}
	req, err := http.NewRequest(method, strings.TrimRight(base.String(), "/")+"/api/v1/"+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 45 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return errors.New(resp.Status)
	}
	_, err = io.Copy(os.Stdout, resp.Body)
	return err
}
