package balance

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"ryoku/oni/internal/gate/ledger"
)

func readOpenRouter(get get, base string, now time.Time) (Reading, error) {
	body, err := get(base + "/key")
	if err != nil {
		return Reading{}, err
	}
	reading, err := parseOpenRouterKey(body, now)
	if err != nil {
		return Reading{}, err
	}
	// only a management key may read the balance; an ordinary key keeps what /key said
	if body, err := get(base + "/credits"); err == nil {
		if credits, err := parseOpenRouterCredits(body, now); err == nil {
			credits.FreeTier = reading.Credits != nil && reading.Credits.FreeTier
			reading.Credits = credits
		}
	}
	return reading, nil
}

// parseOpenRouterKey reads GET /api/v1/key: free_model_daily_requests is
// the free-model request window of the UTC day, and limit, limit_remaining
// and usage the key's credit cap and spend in dollars.
func parseOpenRouterKey(body []byte, now time.Time) (Reading, error) {
	var answer struct {
		Data *struct {
			Limit          *float64 `json:"limit"`
			LimitRemaining *float64 `json:"limit_remaining"`
			Usage          float64  `json:"usage"`
			IsFreeTier     bool     `json:"is_free_tier"`
			FreeDaily      *struct {
				Limit     *int64 `json:"limit"`
				Remaining *int64 `json:"remaining"`
			} `json:"free_model_daily_requests"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &answer); err != nil || answer.Data == nil {
		return Reading{}, errors.New("OpenRouter's key answer could not be read.")
	}
	data := answer.Data
	seen := now
	reading := Reading{Credits: &ledger.Credits{Limit: data.Limit, Remaining: data.LimitRemaining, Used: data.Usage, Currency: "USD", FreeTier: data.IsFreeTier, Seen: now}}
	if daily := data.FreeDaily; daily != nil && daily.Limit != nil {
		reset := nextUTCDay(now)
		reading.Windows = append(reading.Windows, ledger.Window{Span: ledger.SpanDay, Unit: ledger.UnitRequests, Limit: *daily.Limit, Remaining: daily.Remaining, Reset: &reset, Source: ledger.FromAccount, Seen: &seen})
	}
	return reading, nil
}

// parseOpenRouterCredits reads GET /api/v1/credits: total_credits bought
// and total_usage spent, in dollars.
func parseOpenRouterCredits(body []byte, now time.Time) (*ledger.Credits, error) {
	var answer struct {
		Data *struct {
			TotalCredits *float64 `json:"total_credits"`
			TotalUsage   float64  `json:"total_usage"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &answer); err != nil || answer.Data == nil || answer.Data.TotalCredits == nil {
		return nil, errors.New("OpenRouter's credits answer could not be read.")
	}
	total := *answer.Data.TotalCredits
	left := total - answer.Data.TotalUsage
	return &ledger.Credits{Limit: &total, Remaining: &left, Used: answer.Data.TotalUsage, Currency: "USD", Seen: now}, nil
}

func readDeepSeek(get get, base string, now time.Time) (Reading, error) {
	body, err := get(withoutVersion(base) + "/user/balance")
	if err != nil {
		return Reading{}, err
	}
	credits, err := parseDeepSeekBalance(body, now)
	return Reading{Credits: credits}, err
}

// parseDeepSeekBalance reads GET /user/balance: one balance per currency as
// decimal strings, the granted part included in total_balance. USD is
// preferred when both are there.
func parseDeepSeekBalance(body []byte, now time.Time) (*ledger.Credits, error) {
	var answer struct {
		BalanceInfos []struct {
			Currency     string `json:"currency"`
			TotalBalance string `json:"total_balance"`
		} `json:"balance_infos"`
	}
	unreadable := errors.New("DeepSeek's balance answer could not be read.")
	if err := json.Unmarshal(body, &answer); err != nil || len(answer.BalanceInfos) == 0 {
		return nil, unreadable
	}
	pick := answer.BalanceInfos[0]
	for _, info := range answer.BalanceInfos {
		if info.Currency == "USD" {
			pick = info
		}
	}
	left, err := strconv.ParseFloat(pick.TotalBalance, 64)
	if err != nil {
		return nil, unreadable
	}
	return &ledger.Credits{Remaining: &left, Currency: pick.Currency, Seen: now}, nil
}

func readSiliconFlow(get get, base string, now time.Time) (Reading, error) {
	body, err := get(base + "/user/info")
	if err != nil {
		return Reading{}, err
	}
	// the Chinese site bills in yuan, the international one in dollars
	currency := "USD"
	if strings.Contains(base, "siliconflow.cn") {
		currency = "CNY"
	}
	credits, err := parseSiliconFlowInfo(body, currency, now)
	return Reading{Credits: credits}, err
}

// parseSiliconFlowInfo reads GET /v1/user/info: totalBalance is the granted
// balance and the charged one together, as a decimal string.
func parseSiliconFlowInfo(body []byte, currency string, now time.Time) (*ledger.Credits, error) {
	var answer struct {
		Data *struct {
			TotalBalance string `json:"totalBalance"`
		} `json:"data"`
	}
	unreadable := errors.New("SiliconFlow's account answer could not be read.")
	if err := json.Unmarshal(body, &answer); err != nil || answer.Data == nil {
		return nil, unreadable
	}
	left, err := strconv.ParseFloat(answer.Data.TotalBalance, 64)
	if err != nil {
		return nil, unreadable
	}
	return &ledger.Credits{Remaining: &left, Currency: currency, Seen: now}, nil
}

func readPollinations(get get, base string, now time.Time) (Reading, error) {
	body, err := get(withoutVersion(base) + "/account/balance")
	if err != nil {
		return Reading{}, err
	}
	credits, err := parsePollinationsBalance(body, now)
	return Reading{Credits: credits}, err
}

// parsePollinationsBalance reads GET /account/balance: balance is what the
// key may still spend, in pollen.
func parsePollinationsBalance(body []byte, now time.Time) (*ledger.Credits, error) {
	var answer struct {
		Balance *float64 `json:"balance"`
	}
	if err := json.Unmarshal(body, &answer); err != nil || answer.Balance == nil {
		return nil, errors.New("Pollinations' balance answer could not be read.")
	}
	left := *answer.Balance
	return &ledger.Credits{Remaining: &left, Currency: "pollen", Seen: now}, nil
}
