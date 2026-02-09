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
	"net/url"
	"time"

	"bot_kai/internal/config"
	"bot_kai/pkg/utils"
)

type Client struct {
	HttpClient *http.Client
}

func NewClient(pCfg config.ProxyConfig) *Client {
	jar, _ := cookiejar.New(nil)
	
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}

	if pCfg.Enabled && pCfg.Host != "" {
		proxyRaw := fmt.Sprintf("%s://%s:%s@%s:%s", pCfg.Protocol, pCfg.Username, pCfg.Password, pCfg.Host, pCfg.Port)
		if pCfg.Username == "" {
			proxyRaw = fmt.Sprintf("%s://%s:%s", pCfg.Protocol, pCfg.Host, pCfg.Port)
		}
		
		proxyUrl, err := url.Parse(proxyRaw)
		if err == nil {
			transport.Proxy = http.ProxyURL(proxyUrl)
		}
	}

	netClient := &http.Client{
		Timeout:   120 * time.Second,
		Jar:       jar,
		Transport: transport,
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
