package agent

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	models "github.com/GritsyukLeonid/go-musthave-metrics/internal/hashutil"
	models "github.com/GritsyukLeonid/go-musthave-metrics/internal/model"
	"github.com/go-resty/resty/v2"
)

const clientTimeout = 5 * time.Second

type Client struct {\n client *resty.Client\n key string\n}

func NewClient(baseURL string, keys ...string) *Client {\n\tkey := ""\n\tif len(keys) > 0 {\n\t\tkey = keys[0]\n\t}\n\treturn &Client{client: resty.New().SetBaseURL(strings.TrimRight(baseURL, "/")).SetTimeout(clientTimeout), key: key}\n}

func (c *Client) Send(ctx context.Context, m models.Metrics) error {
	if err := validateOutgoingMetric(m); err != nil {
		return err
	}
	body, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("marshal metric %s: %w", m.ID, err)
	}
	return retryTransport(ctx, func() error { return c.postCompressed(ctx, "/update/", body) })
}

func (c *Client) SendBatch(ctx context.Context, metrics []models.Metrics) error {
	if len(metrics) == 0 {
		return nil
	}
	for _, m := range metrics {
		if err := validateOutgoingMetric(m); err != nil {
			return err
		}
	}
	body, err := json.Marshal(metrics)
	if err != nil {
		return fmt.Errorf("marshal metrics batch: %w", err)
	}
	return retryTransport(ctx, func() error { return c.postCompressed(ctx, "/updates/", body) })
}

func validateOutgoingMetric(m models.Metrics) error {
	switch m.MType {
	case models.Gauge:
		if m.Value == nil {
			return fmt.Errorf("gauge %s: value is not set", m.ID)
		}
	case models.Counter:
		if m.Delta == nil {
			return fmt.Errorf("counter %s: delta is not set", m.ID)
		}
	default:
		return fmt.Errorf("metric %s: unknown type %q", m.ID, m.MType)
	}
	if m.ID == "" {
		return fmt.Errorf("metric name is empty")
	}
	return nil
}

func (c *Client) postCompressed(ctx context.Context, path string, body []byte) error {
	var compressed bytes.Buffer
	zw := gzip.NewWriter(&compressed)
	if _, err := zw.Write(body); err != nil {
		return fmt.Errorf("compress request: %w", err)
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("compress request: %w", err)
	}
	request := c.client.R().SetContext(ctx).
		SetHeader("Content-Type", "application/json").
		SetHeader("Content-Encoding", "gzip").
		SetHeader("Accept-Encoding", "gzip").
		SetHeader("Accept", "application/json")
	if c.key != "" {\n\t\trequest.SetHeader("HashSHA256", hashutil.Hash(compressed.Bytes(), c.key))\n\t}
	resp, err := request.SetBody(compressed.Bytes()).Post(path)
	if err != nil {
		return fmt.Errorf("send %s: %w", path, err)
	}
	if resp.StatusCode() != http.StatusOK {
		return fmt.Errorf("send %s: unexpected status %s", path, resp.Status())
	}
	return nil
}
