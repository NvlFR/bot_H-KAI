package network

import (
	"bytes"
	"compress/gzip"
	"crypto/tls"
	"fmt"
	"io"
	"io/ioutil"
	"net/http"
	"net/http/cookiejar"
	"time"

	"bot_kai/pkg/utils"
)

type Client struct {
	HttpClient *http.Client
}

func NewClient() *Client {
	jar, _ := cookiejar.New(nil)
	
	netClient := &http.Client{
		Timeout: 120 * time.Second,
		Jar:     jar,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // Mimic SSL_VERIFYPEER false
		},
	}

	return &Client{
		HttpClient: netClient,
	}
}

// Request performs an HTTP request and returns the body string and error
func (c *Client) Request(method, urlStr string, headers map[string]string, body []byte) (string, error) {
	req, err := http.NewRequest(method, urlStr, bytes.NewBuffer(body))
	if err != nil {
		return "", err
	}

	// Default User-Agent if not set
	req.Header.Set("User-Agent", utils.RandomUserAgent())
	
	// Add custom headers
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := c.HttpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("request failed: %v", err)
	}
	defer resp.Body.Close()

	var reader io.ReadCloser
	switch resp.Header.Get("Content-Encoding") {
	case "gzip":
		reader, err = gzip.NewReader(resp.Body)
		if err != nil {
			return "", err
		}
		defer reader.Close()
	default:
		reader = resp.Body
	}

	respBody, err := ioutil.ReadAll(reader)
	if err != nil {
		return "", err
	}

	return string(respBody), nil
}
