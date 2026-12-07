// Package balance asks providers' account endpoints what is left of an
// account: its credits and, where the provider counts them, its free
// requests. The caller sends each request with the provider's key attached
// through Kura; this package never sees a key.
package balance

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"ryoku/oni/internal/gate/ledger"
)

const (
	// timeout bounds one provider's whole read, every endpoint of it.
	timeout = 15 * time.Second
	// maxBody bounds one answer.
	maxBody = 1 << 20
)

// Reading is what a provider's account endpoints said.
type Reading struct {
	Windows []ledger.Window
	Credits *ledger.Credits
}

// get sends one GET and returns a 2xx body.
type get func(url string) ([]byte, error)

// reader asks one provider's account endpoints under base, its API address
// without a trailing slash.
type reader func(get get, base string, now time.Time) (Reading, error)

// readers are the providers with an account endpoint, each checked against
// the provider's documentation:
//   - OpenRouter GET /api/v1/key (openrouter.ai/docs/api_reference/limits)
//     and GET /api/v1/credits, which only a management key may read;
//   - DeepSeek GET /user/balance (api-docs.deepseek.com/api/get-user-balance);
//   - SiliconFlow GET /v1/user/info (docs.siliconflow.com, Retrieve user info);
//   - Pollinations GET /account/balance (gen.pollinations.ai/docs, Account).
var readers = map[string]reader{
	"openrouter":   readOpenRouter,
	"deepseek":     readDeepSeek,
	"siliconflow":  readSiliconFlow,
	"pollinations": readPollinations,
}

// Readers are the provider ids that have an account endpoint, sorted.
func Readers() []string {
	return slices.Sorted(maps.Keys(readers))
}

// Read asks a provider's account endpoints under baseURL. do sends each
// request with the provider's key attached; a redirect it returns is a
// refusal here, never followed.
func Read(ctx context.Context, providerID, baseURL string, do func(*http.Request) (*http.Response, error), now time.Time) (Reading, error) {
	read := readers[providerID]
	if read == nil {
		return Reading{}, fmt.Errorf("Oni cannot read the account of %s.", providerID)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	fetch := func(url string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, fmt.Errorf("The account address %s is not a valid address.", url)
		}
		req.Header.Set("Accept", "application/json")
		resp, err := do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, errors.New("The account endpoint did not answer within 15 seconds.")
			}
			return nil, errors.New("The account endpoint could not be reached.")
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
			return nil, fmt.Errorf("The account endpoint answered with status %d.", resp.StatusCode)
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
		if err != nil {
			return nil, errors.New("The account endpoint's answer broke off.")
		}
		if len(body) > maxBody {
			return nil, errors.New("The account endpoint's answer is too large.")
		}
		return body, nil
	}
	return read(fetch, strings.TrimRight(baseURL, "/"), now)
}

// withoutVersion drops a trailing /v1 from a provider's API base, where its
// account endpoints live beside the versioned API.
func withoutVersion(base string) string {
	return strings.TrimSuffix(base, "/v1")
}

func nextUTCDay(now time.Time) time.Time {
	utc := now.UTC()
	return time.Date(utc.Year(), utc.Month(), utc.Day()+1, 0, 0, 0, 0, time.UTC)
}
