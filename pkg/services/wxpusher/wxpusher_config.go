package wxpusher

import (
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/containrrr/shoutrrr/pkg/format"
	"github.com/containrrr/shoutrrr/pkg/services/standard"
)

// Scheme identifies the WxPusher personal notification service.
const Scheme = "wxpusher"

var tokenPattern = regexp.MustCompile(`^SPT_[A-Za-z0-9_-]+$`)

// Token keeps the Simple Push Token out of the CLI's config display.
type Token struct {
	raw string
}

// SetFromProp accepts a single personal token, not an application token.
func (t *Token) SetFromProp(value string) error {
	if !tokenPattern.MatchString(value) {
		return errors.New("wxpusher: expected a Simple Push Token in the URL password")
	}
	t.raw = value
	return nil
}

// GetPropValue masks the password in formatted config trees.
func (t Token) GetPropValue() (string, error) {
	if t.raw == "" {
		return "", nil
	}
	return "xxxxx", nil
}

// String masks the token in diagnostic output.
func (t Token) String() string {
	value, _ := t.GetPropValue()
	return value
}

// GoString also masks the token when using the %#v format.
func (t Token) GoString() string { return t.String() }

// Config describes a personal notification URL.
type Config struct {
	standard.EnumlessConfig
	SPT   Token  `url:"password" json:"-" desc:"Simple Push Token for one recipient"`
	Title string `key:"title" default:"" desc:"Optional notification summary"`
}

// GetURL returns a usable URL. Use Redacted() for display.
func (c *Config) GetURL() *url.URL {
	resolver := format.NewPropKeyResolver(c)
	return &url.URL{
		Scheme:   Scheme,
		User:     url.UserPassword("", c.SPT.raw),
		Host:     Scheme,
		Path:     "/",
		RawQuery: format.BuildQuery(&resolver),
	}
}

// SetURL validates the fixed service host and the personal token.
func (c *Config) SetURL(u *url.URL) error {
	if u == nil || u.Scheme != Scheme || u.Host != Scheme || u.User.Username() != "" ||
		(u.Path != "" && u.Path != "/") || u.Fragment != "" {
		return errors.New("wxpusher: expected wxpusher://:spt@wxpusher/")
	}

	var next Config
	password, _ := u.User.Password()
	if err := next.SPT.SetFromProp(password); err != nil {
		return err
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query) > 1 {
		return errors.New("wxpusher: invalid query parameters")
	}
	for key, values := range query {
		if !strings.EqualFold(key, "title") || len(values) != 1 || strings.Contains(values[0], password) {
			return errors.New("wxpusher: expected a single non-sensitive title")
		}
		next.Title = values[0]
	}
	*c = next
	return nil
}
