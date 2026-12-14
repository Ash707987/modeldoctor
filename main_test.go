package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMeasure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Options map[string]int }
		if json.NewDecoder(r.Body).Decode(&req) != nil || req.Options["num_ctx"] != 2048 || r.URL.Path != "/api/generate" {
			t.Error("bad request")
		}
		fmt.Fprint(w, "{\"done\":true,\"eval_count\":50,\"eval_duration\":2000000000}")
	}))
	defer srv.Close()
	m, e := measure(srv.Client(), srv.URL, "mock", 2048, 4, 64)
	if e != nil || m.TPS != 25 {
		t.Fatal(m, e)
	}
}
func TestFailure(t *testing.T) {
	s := httptest.NewServer(http.NotFoundHandler())
	defer s.Close()
	if _, e := measure(s.Client(), s.URL, "x", 2048, 2, 10); e == nil {
		t.Fatal("error missed")
	}
}
func TestMedian(t *testing.T) {
	if best([]Trial{{TPS: 50}, {TPS: 4}, {TPS: 7}}).TPS != 7 || grid("1,0", 1, 8) != nil {
		t.Fatal("median or validation")
	}
}
