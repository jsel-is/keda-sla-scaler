package prometheus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type Client struct {
	baseURL    string
	httpClient *http.Client
}

func NewClient(baseURL string, timeout time.Duration) (*Client, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse prometheus url: %w", err)
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("prometheus url must include scheme and host: %q", baseURL)
	}

	return &Client{
		baseURL: parsed.String(),
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}, nil
}

type Queryer interface {
	QueryScalar(ctx context.Context, query string) (float64, error)
}

// QueryScalar executes an instant PromQL query and returns the first scalar
// value from the response. Empty vectors are treated as zero so missing telemetry
// does not crash the KEDA polling loop.
func (c *Client) QueryScalar(ctx context.Context, query string) (float64, error) {
	endpoint, err := url.JoinPath(c.baseURL, "/api/v1/query")
	if err != nil {
		return 0, fmt.Errorf("build query endpoint: %w", err)
	}

	requestURL, err := url.Parse(endpoint)
	if err != nil {
		return 0, fmt.Errorf("parse query endpoint: %w", err)
	}

	params := requestURL.Query()
	params.Set("query", query)
	requestURL.RawQuery = params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL.String(), nil)
	if err != nil {
		return 0, fmt.Errorf("create prometheus request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("execute prometheus query: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return 0, fmt.Errorf("prometheus query returned status %d", resp.StatusCode)
	}

	var envelope queryResponse
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return 0, fmt.Errorf("decode prometheus response: %w", err)
	}
	if envelope.Status != "success" {
		return 0, fmt.Errorf("prometheus query failed: %s", envelope.Error)
	}

	return envelope.firstValue()
}

type queryResponse struct {
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
	Data   struct {
		ResultType string          `json:"resultType"`
		Result     json.RawMessage `json:"result"`
	} `json:"data"`
}

func (r queryResponse) firstValue() (float64, error) {
	switch r.Data.ResultType {
	case "vector":
		var vector []struct {
			Value prometheusValue `json:"value"`
		}
		if err := json.Unmarshal(r.Data.Result, &vector); err != nil {
			return 0, fmt.Errorf("decode vector result: %w", err)
		}
		if len(vector) == 0 {
			return 0, nil
		}
		return vector[0].Value.Float64()
	case "scalar":
		var scalar prometheusValue
		if err := json.Unmarshal(r.Data.Result, &scalar); err != nil {
			return 0, fmt.Errorf("decode scalar result: %w", err)
		}
		return scalar.Float64()
	default:
		return 0, fmt.Errorf("unsupported prometheus result type %q", r.Data.ResultType)
	}
}

type prometheusValue []any

func (v prometheusValue) Float64() (float64, error) {
	if len(v) != 2 {
		return 0, errors.New("prometheus value must contain timestamp and value")
	}

	raw, ok := v[1].(string)
	if !ok {
		return 0, errors.New("prometheus value must be encoded as a string")
	}

	parsed, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, fmt.Errorf("parse prometheus value %q: %w", raw, err)
	}
	return parsed, nil
}
