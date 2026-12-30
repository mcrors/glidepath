package prices

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/mcrors/glidepath/internal/domain"
	"github.com/mcrors/glidepath/internal/value"
)

const eodhdBaseURL = "https://eodhd.com"

// EODHD gets end-of-day prices from the EODHD API.
type EODHD struct {
	baseURL string // a field, so tests can use httptest.Server
	apiKey  string
	client  *http.Client
}

// NewEODHD returns a client that uses apiKey.
func NewEODHD(apiKey string) *EODHD {
	return &EODHD{
		baseURL: eodhdBaseURL,
		apiKey:  apiKey,
		client:  &http.Client{Timeout: 30 * time.Second},
	}
}

// ClosingPrices gets the closing prices of s from from to to with one API call.
func (c *EODHD) ClosingPrices(ctx context.Context, s Symbol, from, to value.Date) ([]domain.Price, error) {
	body, err := c.fetch(ctx, s, from, to)
	if err != nil {
		return nil, err
	}
	prices, err := parseEOD(body)
	if err != nil {
		return nil, fmt.Errorf("eodhd %s: %w", s, err)
	}
	return prices, nil
}

// fetch makes the API call and returns the raw response body.
func (c *EODHD) fetch(ctx context.Context, s Symbol, from, to value.Date) ([]byte, error) {
	q := url.Values{}
	q.Set("from", from.String())
	q.Set("to", to.String())
	q.Set("fmt", "json")
	q.Set("api_token", c.apiKey)
	u := c.baseURL + "/api/eod/" + url.PathEscape(s.String()) + "?" + q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, c.redact(fmt.Errorf("eodhd %s: %w", s, err))
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, c.redact(fmt.Errorf("eodhd %s: %w", s, err))
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		// EODHD answers 404 "Ticker Not Found." for a symbol it does not
		// know. See testdata/eodhd_not_found.txt.
		return nil, fmt.Errorf("eodhd %s: %w", s, domain.ErrUnknownSymbol)
	}
	if resp.StatusCode != http.StatusOK {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		return nil, c.redact(fmt.Errorf("eodhd %s: status %d: %s",
			s, resp.StatusCode, strings.TrimSpace(string(snippet))))
	}

	// 10 MB is far more than one year of daily rows.
	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, c.redact(fmt.Errorf("eodhd %s: read body: %w", s, err))
	}
	return body, nil
}

// redact removes the API key from the text of err. A failed Go HTTP call
// puts the full URL, with api_token, in its error. The result still
// unwraps to the original causes, such as context.Canceled.
func (c *EODHD) redact(err error) error {
	if c.apiKey == "" || !strings.Contains(err.Error(), c.apiKey) {
		return err
	}
	return &redactedError{
		msg: strings.ReplaceAll(err.Error(), c.apiKey, "REDACTED"),
		err: err,
	}
}

type redactedError struct {
	msg string
	err error
}

func (e *redactedError) Error() string { return e.msg }
func (e *redactedError) Unwrap() error { return e.err }

// eodRow is one row of the /api/eod response. The response has more
// fields, such as open and adjusted_close, which Glidepath does not use.
type eodRow struct {
	Date  string      `json:"date"`
	Close json.Number `json:"close"`
}

// parseEOD reads the JSON body of /api/eod. It skips rows with a close of
// zero or less, because the prices table does not accept them and one
// such row must not fail the whole fetch.
func parseEOD(body []byte) ([]domain.Price, error) {
	var rows []eodRow
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	prices := make([]domain.Price, 0, len(rows))
	for _, r := range rows {
		d, err := value.ParseDate(r.Date)
		if err != nil {
			return nil, err
		}
		closePrice, err := parseClose(r.Close)
		if err != nil {
			return nil, fmt.Errorf("close on %s: %w", r.Date, err)
		}
		if closePrice <= 0 {
			continue
		}
		prices = append(prices, domain.Price{Date: d, Close: closePrice})
	}

	sort.Slice(prices, func(i, j int) bool { return prices[i].Date.Before(prices[j].Date) })
	return prices, nil
}

var errExponent = errors.New("number with an exponent")

// parseClose converts a JSON number to Money. A number with more than 4
// decimals is rounded half away from zero to 4 decimals.
func parseClose(n json.Number) (value.Money, error) {
	s := n.String()
	if strings.ContainsAny(s, "eE") {
		return 0, fmt.Errorf("%q: %w", s, errExponent)
	}

	whole, frac, _ := strings.Cut(s, ".")
	if len(frac) <= 4 {
		return value.ParseMoney(s)
	}

	m, err := value.ParseMoney(whole + "." + frac[:4])
	if err != nil {
		return 0, err
	}
	if frac[4] >= '5' {
		if strings.HasPrefix(whole, "-") {
			m--
		} else {
			m++
		}
	}
	return m, nil
}
