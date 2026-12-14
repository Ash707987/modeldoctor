package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Response struct {
	Count int    `json:"eval_count"`
	Nanos int64  `json:"eval_duration"`
	Load  int64  `json:"load_duration"`
	Done  bool   `json:"done"`
	Error string `json:"error"`
}
type Trial struct {
	Context, Threads, Tokens int
	TPS, WallMS, LoadMS      float64
}
type Report struct {
	Backend         string
	Model, Platform string
	Cores           int
	Runs            []Trial
	Failures        []string
	Best            *Trial
}

func measure(client *http.Client, endpoint, model string, ctx, threads, n int) (Trial, error) {
	t := Trial{Context: ctx, Threads: threads}
	body, _ := json.Marshal(map[string]any{"model": model, "prompt": "List integers in ascending order starting at one, separated by commas. Continue until interrupted.", "stream": false, "options": map[string]int{"seed": 42, "temperature": 0, "num_ctx": ctx, "num_thread": threads, "num_predict": n}})
	start := time.Now()
	resp, err := client.Post(endpoint+"/api/generate", "application/json", bytes.NewReader(body))
	if err != nil {
		return t, err
	}
	defer resp.Body.Close()
	var data Response
	if err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&data); err != nil {
		return t, err
	}
	if data.Error != "" {
		return t, errors.New(data.Error)
	}
	if resp.StatusCode != 200 || !data.Done || data.Nanos <= 0 || data.Count < 1 {
		return t, errors.New("incomplete inference or missing timing counters")
	}
	t.WallMS = float64(time.Since(start)) / 1e6
	t.LoadMS = float64(data.Load) / 1e6
	t.Tokens = data.Count
	t.TPS = float64(data.Count) * 1e9 / float64(data.Nanos)
	return t, nil
}
func grid(s string, low, high int) []int {
	var out []int
	for _, part := range strings.Split(s, ",") {
		v, err := strconv.Atoi(part)
		if err != nil || v < low || v > high {
			return nil
		}
		out = append(out, v)
	}
	return out
}
func best(rows []Trial) *Trial {
	if len(rows) == 0 {
		return nil
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].TPS < rows[j].TPS })
	return &rows[len(rows)/2]
}
func main() {
	model := flag.String("model", "", "installed Ollama model name")
	threads := flag.String("threads", fmt.Sprint(max(1, runtime.NumCPU()/2)), "comma-separated thread counts")
	contexts := flag.String("contexts", "2048,4096", "comma-separated context sizes")
	repeats := flag.Int("runs", 3, "odd number of timed runs per configuration")
	tokens := flag.Int("tokens", 64, "generation cap")
	port := flag.Int("port", 11434, "local Ollama port")
	bench := flag.String("llama-bench", "", "path to llama-bench for local GGUF CPU tests")
	flag.Parse()
	cs, ts := grid(*contexts, 128, 131072), grid(*threads, 1, 1024)
	if *model == "" || len(cs)*len(ts) == 0 || *repeats < 1 || *repeats%2 == 0 || *tokens < 1 || *tokens > 4096 || *port < 1 || *port > 65535 {
		flag.Usage()
		os.Exit(2)
	}
	client := &http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	report := Report{Model: *model, Platform: runtime.GOOS + "/" + runtime.GOARCH, Cores: runtime.NumCPU()}
	report.Backend = "ollama"
	if *bench != "" {
		report.Backend = "llama-bench CPU"
	}
	for _, ctx := range cs {
		for _, th := range ts {
			var group []Trial
			for i := 0; i <= *repeats; i++ {
				var t Trial
				var err error
				if *bench != "" {
					t, err = cpu(*bench, *model, ctx, th, *tokens)
				} else {
					t, err = measure(client, fmt.Sprintf("http://127.0.0.1:%d", *port), *model, ctx, th, *tokens)
				}
				if err != nil {
					report.Failures = append(report.Failures, fmt.Sprintf("ctx=%d threads=%d: %v", ctx, th, err))
					break
				}
				if i > 0 {
					group = append(group, t)
					report.Runs = append(report.Runs, t)
				}
			}
			if len(group) == *repeats {
				med := best(group)
				fmt.Fprintf(os.Stderr, "%6d context | %3d threads | %7.2f tok/s | %7.0f ms wall\n", ctx, th, med.TPS, med.WallMS)
				if report.Best == nil || med.TPS > report.Best.TPS {
					report.Best = med
				}
			}
		}
	}
	if b := report.Best; b != nil {
		fmt.Fprintf(os.Stderr, "Fastest median decode: num_ctx=%d num_thread=%d (%.2f tok/s)\n", b.Context, b.Threads, b.TPS)
	}
	for _, s := range report.Failures {
		fmt.Fprintln(os.Stderr, s)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if enc.Encode(report) != nil || report.Best == nil {
		os.Exit(1)
	}
}

func cpu(bin, model string, ctx, th, n int) (Trial, error) {
	t := Trial{Context: ctx, Threads: th}
	if n > ctx {
		return t, errors.New("tokens exceed context")
	}
	c, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	start := time.Now()
	b, e := exec.CommandContext(c, bin, "-m", model, "-ngl", "0", "-p", "0", "-n", strconv.Itoa(n), "-d", strconv.Itoa(ctx-n), "-t", strconv.Itoa(th), "-r", "1", "-o", "json").Output()
	if e != nil {
		return t, e
	}
	var rows []struct {
		TPS   float64 `json:"avg_ts"`
		Count int     `json:"n_gen"`
	}
	if json.Unmarshal(b, &rows) != nil || len(rows) != 1 || rows[0].TPS <= 0 || rows[0].Count != n {
		return t, errors.New("invalid llama-bench response")
	}
	t.WallMS = float64(time.Since(start)) / 1e6
	t.TPS = rows[0].TPS
	t.Tokens = n
	return t, nil
}
