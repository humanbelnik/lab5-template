package client

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"lab5/auth"

	"gateway-service/internal/circuitbreaker"
)

const (
	requestTimeout = 5 * time.Second
	maxRetries     = 3
	retryDelay     = 300 * time.Millisecond

	breakerPeriod        = 10 * time.Second
	breakerMaxFailures   = 2
	breakerTimeout       = 5 * time.Second
	breakerHalfOpenCalls = 2
)

type HTTPClient struct {
	httpClient *http.Client
	breaker    *circuitbreaker.Breaker
}

func NewHTTPClient() *HTTPClient {
	return &HTTPClient{
		httpClient: &http.Client{
			Timeout: requestTimeout,
		},
		breaker: circuitbreaker.New(breakerPeriod, breakerMaxFailures, breakerTimeout, breakerHalfOpenCalls),
	}
}

func (c *HTTPClient) DoRead(req *http.Request) (*http.Response, error) {
	var resp *http.Response
	err := c.breaker.Execute(func() error {
		var err error
		resp, err = c.Do(req)
		return err
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

func (c *HTTPClient) Do(req *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithTimeout(req.Context(), requestTimeout)
	defer func() { cancel() }()
	req = req.WithContext(ctx)
	auth.Forward(req)

	var requestBody []byte
	if req.Body != nil {
		var err error
		requestBody, err = io.ReadAll(req.Body)
		req.Body.Close()
		if err != nil {
			return nil, err
		}
	}

	var lastErr error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		if requestBody != nil {
			req.Body = io.NopCloser(bytes.NewReader(requestBody))
			req.ContentLength = int64(len(requestBody))
		}

		resp, err := c.httpClient.Do(req)
		if err == nil && resp.StatusCode < http.StatusInternalServerError {
			resp.Body = &responseBody{ReadCloser: resp.Body, cancel: cancel}
			cancel = func() {}
			return resp, nil
		}

		if err != nil {
			lastErr = err
		} else {
			lastErr = fmt.Errorf("service responded with status %d", resp.StatusCode)
			resp.Body.Close()
		}

		if attempt < maxRetries {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(retryDelay):
			}
		}
	}

	return nil, fmt.Errorf("request to %s failed after %d attempts: %w", req.URL.String(), maxRetries, lastErr)
}

type responseBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (body *responseBody) Close() error {
	defer body.cancel()
	return body.ReadCloser.Close()
}
