package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestStreamChat(t *testing.T) {
	var got struct {
		Model    string           `json:"model"`
		Stream   bool             `json:"stream"`
		Messages []map[string]any `json:"messages"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer sk-test" || r.Header.Get("x-api-key") != "" {
			t.Errorf("request %s, auth %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, piece := range []string{"你好", "，", "世界"} {
			b, _ := json.Marshal(piece)
			fmt.Fprintf(w, ": keep-alive\n\ndata: {\"choices\":[{\"delta\":{\"content\":%s}}]}\n\n", b)
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()

	var out strings.Builder
	err := StreamChat(context.Background(), srv.Client(), ChatRequest{
		BaseURL: srv.URL + "/v1/", APIKey: "sk-test", Kind: KindOpenAI, Model: "m", System: "sys", User: "hello",
	}, func(d string) { out.WriteString(d) })
	if err != nil {
		t.Fatal(err)
	}
	if out.String() != "你好，世界" {
		t.Errorf("reply %q", out.String())
	}
	if got.Model != "m" || !got.Stream || len(got.Messages) != 2 || got.Messages[0]["content"] != "sys" || got.Messages[1]["role"] != "user" || got.Messages[1]["content"] != "hello" {
		t.Errorf("body %+v", got)
	}
}

// An image goes with the text as parts, and Anthropic gets its headers.
func TestStreamChatImage(t *testing.T) {
	var got struct {
		Messages []struct {
			Role    string            `json:"role"`
			Content []json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "sk-ant" || r.Header.Get("anthropic-version") == "" {
			t.Errorf("headers %v", r.Header)
		}
		json.NewDecoder(r.Body).Decode(&got)
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()
	err := StreamChat(context.Background(), srv.Client(), ChatRequest{BaseURL: srv.URL, APIKey: "sk-ant", Kind: KindAnthropic, User: "read", Image: []byte{1, 2, 3}}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Messages) != 1 || len(got.Messages[0].Content) != 2 || !strings.Contains(string(got.Messages[0].Content[1]), "data:image/png;base64,AQID") {
		t.Errorf("messages %+v", got)
	}
}

func TestStreamChatErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		handler func(http.ResponseWriter)
		want    string
	}{
		"api error": {func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"error":{"message":"Incorrect API key"}}`)
		}, "HTTP 401: Incorrect API key"},
		"plain error": {func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusBadGateway)
			fmt.Fprint(w, "bad gateway\n")
		}, "HTTP 502: bad gateway"},
		"error in stream": {func(w http.ResponseWriter) {
			fmt.Fprint(w, "data: {\"error\":{\"message\":\"overloaded\"}}\n\n")
		}, "overloaded"},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { tc.handler(w) }))
			defer srv.Close()
			err := StreamChat(context.Background(), srv.Client(), ChatRequest{BaseURL: srv.URL}, func(string) {})
			if err == nil || err.Error() != tc.want {
				t.Errorf("error %v, want %q", err, tc.want)
			}
		})
	}
}

func TestListModels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("request %s %v", r.URL.Path, r.Header)
		}
		fmt.Fprint(w, `{"data":[{"id":"models/gemini-x"},{"id":"b"},{"id":"a"},{"id":"b"}]}`)
	}))
	defer srv.Close()
	list, err := ListModels(context.Background(), srv.Client(), srv.URL+"/v1", KindGemini, "k")
	var ids []string
	for _, m := range list {
		ids = append(ids, m.ID)
	}
	if err != nil || !slices.Equal(ids, []string{"a", "b", "gemini-x"}) {
		t.Errorf("ids %q, %v", ids, err)
	}
}

func TestOpenRouterFreeFirst(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[
			{"id":"openai/gpt-x","name":"GPT-X","pricing":{"prompt":"0.00001","completion":"0.00002"}},
			{"id":"google/gemini-free:free","name":"Gemini Free","pricing":{"prompt":"0","completion":"0"}},
			{"id":"meta/llama-free:free","name":"Llama Free","pricing":{"prompt":"0","completion":"0"}}
		]}`)
	}))
	defer srv.Close()
	list, err := ListModels(context.Background(), srv.Client(), srv.URL, KindOpenRouter, "k")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 || !list[0].Free || !list[1].Free || list[2].Free {
		t.Errorf("free models not first: %+v", list)
	}
	if list[0].Label != "Gemini Free" && list[1].Label != "Gemini Free" {
		t.Errorf("openrouter labels %+v", list)
	}
}
