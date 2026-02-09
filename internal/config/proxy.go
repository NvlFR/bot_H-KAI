package config

import (
	"encoding/json"
	"io/ioutil"
	"os"
)

type ProxyConfig struct {
	Enabled  bool   `json:"enabled"`
	Host     string `json:"host"`
	Port     string `json:"port"`
	Protocol string `json:"protocol"` // http or socks5
	Username string `json:"username"`
	Password string `json:"password"`
}

func LoadProxyConfig() ProxyConfig {
	// Default Values
	cfg := ProxyConfig{
		Enabled:  false,
		Host:     "gw.dataimpulse.com",
		Port:     "823",
		Protocol: "http",
		Username: "36e6ed2d2bfa7d6192ea",
		Password: "0aa880e177e2aa4e",
	}

	data, err := ioutil.ReadFile("proxy.json")
	if err != nil {
		return cfg
	}
	
	// Temporary struct to check for existing values
	var saved ProxyConfig
	if err := json.Unmarshal(data, &saved); err == nil {
		// Only override defaults if values are not empty in JSON
		if saved.Host != "" { cfg.Host = saved.Host }
		if saved.Port != "" { cfg.Port = saved.Port }
		if saved.Protocol != "" { cfg.Protocol = saved.Protocol }
		if saved.Username != "" { cfg.Username = saved.Username }
		if saved.Password != "" { cfg.Password = saved.Password }
		cfg.Enabled = saved.Enabled
	}
	
	return cfg
}

func SaveProxyConfig(cfg ProxyConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return ioutil.WriteFile("proxy.json", data, 0644)
}

func DeleteProxyConfig() {
	os.Remove("proxy.json")
}
