package main

import (
	"flag"

	"bot_kai/internal/config"
	"bot_kai/internal/flow"
	"bot_kai/internal/ui"
)

func main() {
	// Parse Flags
	isWorker := flag.Bool("worker", false, "Run in worker mode")
	workerName := flag.String("name", "worker", "Worker Name")
	
	// Trip Params
	org := flag.String("org", "", "Origin Station")
	des := flag.String("des", "", "Destination Station")
	date := flag.String("date", "", "Date DD/MM/YYYY")
	adult := flag.Int("adult", 1, "Adult Count")
	infant := flag.Int("infant", 0, "Infant Count")
	
	// Manual Train Target
	trainCode := flag.String("code", "", "Train Code ")
	trainClass := flag.String("class", "", "Train Class (EKO)")
	trainSubClass := flag.String("subclass", "", "Train SubClass (CA)")
	
	email := flag.String("email", "", "Email")
	
	// Legacy context
	flag.Int("tab", 0, "Legacy Tab ID") 
	delay := flag.Int("delay", 0, "Legacy Delay")
	
	loadPath := flag.String("load", "", "Load worker config from JSON")
	scheduleTime := flag.String("time", "", "Schedule Time HH:mm:ss")
	chatID := flag.String("chatid", "", "Telegram Chat ID")

	// Proxy Flags
	proxyHost := flag.String("proxy-host", "", "Proxy Host")
	proxyPort := flag.String("proxy-port", "", "Proxy Port")
	proxyUser := flag.String("proxy-user", "", "Proxy Username")
	proxyPass := flag.String("proxy-pass", "", "Proxy Password")
	proxyProto := flag.String("proxy-proto", "http", "Proxy Protocol (http/socks5)")

	flag.Parse()

	if *isWorker || *loadPath != "" {
		pCfg := config.ProxyConfig{
			Enabled:  *proxyHost != "",
			Host:     *proxyHost,
			Port:     *proxyPort,
			Username: *proxyUser,
			Password: *proxyPass,
			Protocol: *proxyProto,
		}

		// Run Worker Mode
		if *loadPath != "" {
			ui.RunWorkerFromLoad(*loadPath, pCfg)
		} else {
			cfg := flow.TaskConfig{
				Origin:         *org,
				Destination:    *des,
				Date:           *date,
				AdultQuantity:  *adult,
				InfantQuantity: *infant,
				TrainCode:      *trainCode,
				TrainClass:     *trainClass,
				TrainSubClass:  *trainSubClass,
				Email:          *email,
				WorkerName:     *workerName,
				Delay:          *delay,
				ScheduleTime:   *scheduleTime,
				ChatID:         *chatID,
			}
			ui.RunWorker(cfg, pCfg)
		}
	} else {
		// Run Manager Mode
		ui.RunManager()
	}
}
