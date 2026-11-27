// Experiment E1, point 8: how long does reading a transcript take?
//
// usage: go run readbench.go <megabytes> <scratch file>
//
// It writes a made-up transcript of about that size (no real conversation: every line is generated here), then
// reads it the way Tally's reader will: line by line, decoding only the members a count needs.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type record struct {
	Type    string `json:"type"`
	Message *struct {
		ID    string `json:"id"`
		Model string `json:"model"`
		Usage *struct {
			Input      int64 `json:"input_tokens"`
			Output     int64 `json:"output_tokens"`
			CacheRead  int64 `json:"cache_read_input_tokens"`
			CacheWrite int64 `json:"cache_creation_input_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: go run readbench.go <megabytes> <scratch file>")
		os.Exit(2)
	}
	mb, err := strconv.Atoi(os.Args[1])
	if err != nil || mb < 1 {
		fmt.Fprintln(os.Stderr, "megabytes must be a positive number")
		os.Exit(2)
	}
	path := os.Args[2]
	lines, err := write(path, int64(mb)<<20)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for round := 1; round <= 3; round++ {
		started := time.Now()
		calls, tokens, err := read(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		took := time.Since(started)
		fmt.Printf("round %d: %d MB, %d lines, %d model calls, %d tokens, %.2f s, %.0f MB/s\n",
			round, mb, lines, calls, tokens, took.Seconds(), float64(mb)/took.Seconds())
	}
	_ = os.Remove(path)
}

// write makes a transcript in the shape Claude Code 2.1.332 writes: for each model call three assistant
// records of about 2 KB with one id and one usage, then a tool result of about 20 KB.
func write(path string, size int64) (int, error) {
	f, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	w := bufio.NewWriterSize(f, 1<<20)
	text := strings.Repeat("lorem ipsum dolor sit amet ", 70)
	result := strings.Repeat("line of a tool result with some words in it\\n", 450)
	var written int64
	lines := 0
	for call := 0; written < size; call++ {
		for block := 0; block < 3; block++ {
			n, _ := fmt.Fprintf(w, `{"type":"assistant","isSidechain":false,"timestamp":"2026-11-27T12:00:00.000Z","message":{"id":"msg_%08d","model":"claude-fable-5-2","content":[{"type":"text","text":"%s"}],"usage":{"input_tokens":3,"output_tokens":250,"cache_read_input_tokens":400000,"cache_creation_input_tokens":3500,"cache_creation":{"ephemeral_5m_input_tokens":0,"ephemeral_1h_input_tokens":3500},"speed":"standard"}}}`+"\n", call, text)
			written += int64(n)
			lines++
		}
		n, _ := fmt.Fprintf(w, `{"type":"user","isSidechain":false,"timestamp":"2026-11-27T12:00:01.000Z","message":{"role":"user","content":[{"type":"tool_result","content":"%s"}]}}`+"\n", result)
		written += int64(n)
		lines++
	}
	return lines, w.Flush()
}

func read(path string) (calls int, tokens int64, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = f.Close() }()
	seen := map[string]struct{}{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for sc.Scan() {
		var rec record
		if json.Unmarshal(sc.Bytes(), &rec) != nil || rec.Type != "assistant" || rec.Message == nil || rec.Message.Usage == nil {
			continue
		}
		if _, ok := seen[rec.Message.ID]; ok {
			continue
		}
		seen[rec.Message.ID] = struct{}{}
		u := rec.Message.Usage
		calls++
		tokens += u.Input + u.Output + u.CacheRead + u.CacheWrite
	}
	return calls, tokens, sc.Err()
}
