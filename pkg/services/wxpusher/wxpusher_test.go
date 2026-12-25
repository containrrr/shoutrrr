package wxpusher

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/containrrr/shoutrrr/pkg/format"
	"github.com/containrrr/shoutrrr/pkg/types"
)

const (
	sampleToken = "SPT_mock_123-abc"
	sampleURL   = "wxpusher://:" + sampleToken + "@wxpusher/"
	success     = `{"code":1000,"success":true,"data":[{"code":1000}]}`
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	defer request.Body.Close()
	return f(request)
}

func mockReply(code int, body string) *http.Response {
	return &http.Response{
		StatusCode: code,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func testService(t *testing.T, raw string, transport transportFunc) (*Service, *bytes.Buffer) {
	t.Helper()
	var service Service
	var logs bytes.Buffer
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Initialize(u, log.New(&logs, "", 0)); err != nil {
		t.Fatal(err)
	}
	service.client.Transport = transport
	return &service, &logs
}

func TestURL(t *testing.T) {
	raw := sampleURL + "?title=Batch+%26+backup"
	s, _ := testService(t, raw, nil)
	if s.config.GetURL().String() != raw {
		t.Fatal("URL did not round-trip")
	}

	fields := format.GetServiceConfigFormat(s)
	for _, display := range []string{
		s.config.GetURL().Redacted(),
		format.ColorFormatTree(fields, true),
		fmt.Sprintf("%+v %#v", *s.config, *s.config),
	} {
		if strings.Contains(display, sampleToken) {
			t.Fatal("token disclosed in display")
		}
	}
	docs := (format.MarkdownTreeRenderer{}).RenderTree(fields, Scheme)
	if !strings.Contains(docs, "wxpusher://:<strong>spt</strong>@wxpusher/") || !strings.Contains(docs, "__Title__") {
		t.Fatal("generated docs do not describe password and title")
	}
}

func TestInvalidURL(t *testing.T) {
	for _, raw := range []string{
		"wxpusher://wxpusher/", "wxpusher://:AT_example@wxpusher/",
		"wxpusher://:SPT_@wxpusher/", "wxpusher://:SPT_a,b@wxpusher/",
		"wxpusher://someone:SPT_example@wxpusher/",
		"wxpusher://:" + sampleToken + "@example.org/",
		sampleURL + "path", sampleURL + "#fragment", sampleURL + "?title=%zz",
		sampleURL + "?title=a&title=b", sampleURL + "?spt=" + sampleToken,
		sampleURL + "?title=" + sampleToken, sampleURL + "?" + sampleToken + "=test",
	} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		var service Service
		if err := service.Initialize(u, nil); err == nil || strings.Contains(err.Error(), sampleToken) {
			t.Fatal("expected a sanitized validation error")
		}
	}
}

func TestSend(t *testing.T) {
	const content = "服务离线\n<offline> 🔔"
	var calls int
	for _, tc := range []struct {
		query   string
		params  *types.Params
		summary string
	}{
		{"", nil, ""},
		{"?title=Server+down", nil, "Server down"},
		{"?title=Server+down", &types.Params{"title": "OK"}, "OK"},
	} {
		s, _ := testService(t, sampleURL+tc.query, func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Method != http.MethodPost || r.URL.String() != endpoint || r.Header.Get("Content-Type") != "application/json" {
				t.Fatal("expected a JSON POST to the fixed endpoint")
			}
			want := map[string]any{"spt": sampleToken, "content": content, "contentType": float64(1)}
			if tc.summary != "" {
				want["summary"] = tc.summary
			}
			var got map[string]any
			if err := json.NewDecoder(r.Body).Decode(&got); err != nil || !reflect.DeepEqual(got, want) {
				t.Fatal("wrong payload")
			}
			return mockReply(200, success), nil
		})
		before := s.config.Title
		if err := s.Send(content, tc.params); err != nil {
			t.Fatal(err)
		}
		if s.config.Title != before {
			t.Fatal("per-message title changed shared config")
		}
	}
	if calls != 3 {
		t.Fatal("expected one request per message")
	}
}

func TestConcurrentTitles(t *testing.T) {
	s, _ := testService(t, sampleURL+"?title=default", func(r *http.Request) (*http.Response, error) {
		var payload struct{ Content, Summary string }
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Content != payload.Summary {
			t.Error("title from a different request")
		}
		return mockReply(http.StatusOK, success), nil
	})
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(title string) {
			defer wg.Done()
			if err := s.Send(title, &types.Params{"title": title}); err != nil {
				t.Error(err)
			}
		}(fmt.Sprintf("event-%d", i))
	}
	wg.Wait()
	if err := s.Send("default", nil); err != nil {
		t.Fatal(err)
	}
}

func TestSendRejectsInvalidInput(t *testing.T) {
	var uninitialized Service
	if err := uninitialized.Send("message", nil); err == nil {
		t.Fatal("expected an initialization error")
	}
	s, _ := testService(t, sampleURL, func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid input reached transport")
		return nil, nil
	})
	for _, tc := range []struct {
		msg    string
		params *types.Params
	}{
		{" ", nil}, {sampleToken, nil}, {"message", &types.Params{"title": sampleToken}},
		{"message", &types.Params{"spt": sampleToken}}, {"message", &types.Params{sampleToken: "other"}},
	} {
		if err := s.Send(tc.msg, tc.params); err == nil || strings.Contains(err.Error(), sampleToken) {
			t.Fatal("expected a sanitized error")
		}
	}
}

func TestUnconfirmed(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		body string
	}{
		{"transport", 0, ""},
		{"redirect", 307, ""},
		{"status", 503, success},
		{"invalid JSON", 200, sampleToken},
		{"trailing data", 200, success + "{}"},
		{"oversize", 200, success + strings.Repeat(" ", maxReply)},
		{"request", 200, `{"code":1001,"data":[{"code":1000}]}`},
		{"request flag", 200, `{"code":1000,"success":false,"data":[{"code":1000}]}`},
		{"target", 200, `{"code":1000,"data":[{"code":1001}]}`},
		{"target flag", 200, `{"code":1000,"data":[{"code":1000,"success":false}]}`},
		{"missing", 200, `{"code":1000}`},
		{"empty", 200, `{"code":1000,"data":[]}`},
		{"extra", 200, `{"code":1000,"data":[{"code":1000},{"code":1000}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls int
			s, logs := testService(t, sampleURL, func(r *http.Request) (*http.Response, error) {
				calls++
				if tc.code == 0 {
					return nil, errors.New(sampleToken)
				}
				resp := mockReply(tc.code, tc.body)
				resp.Header.Set("Location", "https://example.invalid/")
				return resp, nil
			})
			err := s.Send("message", nil)
			if err == nil || calls != 1 || strings.Contains(logs.String()+err.Error(), sampleToken) {
				t.Fatal("expected one attempt and a sanitized error")
			}
		})
	}
}
