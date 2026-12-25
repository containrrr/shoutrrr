package wxpusher

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/containrrr/shoutrrr/pkg/format"
	"github.com/containrrr/shoutrrr/pkg/services/standard"
	"github.com/containrrr/shoutrrr/pkg/types"
)

const (
	endpoint = "https://wxpusher.zjiecode.com/api/send/message/simple-push"
	maxReply = 64 * 1024
)

// Service delivers plain-text notifications to one WxPusher recipient.
type Service struct {
	standard.Standard
	config *Config
	client *http.Client
}

// Initialize sets up a bounded HTTP client that never forwards the token.
func (s *Service) Initialize(u *url.URL, logger types.StdLogger) error {
	s.SetLogger(logger)
	s.config = &Config{}
	if err := s.config.SetURL(u); err != nil {
		return err
	}
	s.client = &http.Client{
		Timeout: 8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return nil
}

type status struct {
	Code    int   `json:"code"`
	Success *bool `json:"success"`
}

func (s status) accepted() bool {
	return s.Code == 1000 && (s.Success == nil || *s.Success)
}

// Send returns nil only when both the request and its single target are accepted.
func (s *Service) Send(message string, params *types.Params) error {
	if s.config == nil || s.config.SPT.raw == "" {
		return errors.New("wxpusher: service not initialized")
	}
	config := *s.config
	resolver := format.NewPropKeyResolver(&config)
	if err := resolver.UpdateConfigFromParams(&config, params); err != nil {
		return errors.New("wxpusher: unsupported parameter")
	}
	if strings.TrimSpace(message) == "" || strings.Contains(message, config.SPT.raw) || strings.Contains(config.Title, config.SPT.raw) {
		return errors.New("wxpusher: provide a non-empty message and keep the token out of notification text")
	}

	body, err := json.Marshal(struct {
		SPT         string `json:"spt"`
		Content     string `json:"content"`
		ContentType int    `json:"contentType"`
		Summary     string `json:"summary,omitempty"`
	}{config.SPT.raw, message, 1, config.Title})
	if err != nil {
		return err
	}
	resp, err := s.client.Post(endpoint, "application/json", bytes.NewReader(body))
	if err != nil {
		return errors.New("wxpusher: request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("wxpusher: unexpected HTTP status %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxReply+1))
	if err != nil || len(data) > maxReply {
		return errors.New("wxpusher: unable to read response")
	}
	var reply struct {
		status
		Data []status `json:"data"`
	}
	if json.Unmarshal(data, &reply) != nil || !reply.accepted() || len(reply.Data) != 1 || !reply.Data[0].accepted() {
		return errors.New("wxpusher: acceptance not confirmed for the recipient")
	}
	return nil
}
