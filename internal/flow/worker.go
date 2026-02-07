package flow

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"bot_kai/internal/config"
	"bot_kai/internal/network"
	"bot_kai/pkg/utils"
)

const Host = "https://gds-id.sqiva.com"

type Worker struct {
	Client   *network.Client
	Account  config.Account
	TaskID   int
	Config   TaskConfig
	StopChan chan bool
	
	// State for Booking
	SelectedSchedule map[string]interface{}
	Passengers       PassengerData
}

type TaskConfig struct {
	Origin        string
	Destination   string
	Date          string // DD/MM/YYYY
	AdultQuantity int
	InfantQuantity int
	Delay         int    // Spam delay in seconds
	
	// Manual Targeting
	TrainCode     string
	TrainClass    string
	TrainSubClass string
	
	// Context
	Email      string
	WorkerName string
	
	// Scheduler
	ScheduleTime string // HH:mm:ss or HH:mm
	
	// Telegram
	ChatID string
}

type PassengerData struct {
	CallerName  string
	CallerPhone string
	CallerEmail string
	Adults      []Passenger
	Infants     []Passenger
}

type Passenger struct {
	Name     string
	Identity string // NIK etc
}

func NewWorker(taskID int, acc config.Account, cfg TaskConfig) *Worker {
	return &Worker{
		Client:   network.NewClient(),
		Account:  acc,
		TaskID:   taskID,
		Config:   cfg,
		StopChan: make(chan bool),
	}
}

func (w *Worker) SetCookie(value string) {
	u, _ := url.Parse(Host)
	cookies := []*http.Cookie{
		{Name: "GDS", Value: value, Path: "/", Domain: "gds-id.sqiva.com"},
	}
	w.Client.HttpClient.Jar.SetCookies(u, cookies)
}

func (w *Worker) Headers(xml bool, cookie string, csrf string) map[string]string {
	h := map[string]string{
		"Accept-Language": "en-US,en;q=0.9",
		"Connection":      "keep-alive",
		"Content-Type":    "application/x-www-form-urlencoded; charset=UTF-8",
	}
	h["User-Agent"] = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/129.0.6668.71 Safari/537.36"

	if cookie != "" {
		h["Cookie"] = "GDS=" + cookie + ";"
	}
	if xml {
		h["X-Requested-With"] = "XMLHttpRequest"
	}
	if csrf != "" {
		h["X-CSRF-Token"] = csrf
	}
	return h
}

// Search returns list of schedules or error
func (w *Worker) Search() ([]interface{}, error) {
	// ... (Same as before)
	endpoint1 := Host + "/transaction/booking-rail/get-rails"
	data := url.Values{}
	data.Set("origin", w.Config.Origin)
	data.Set("destination", w.Config.Destination)
	data.Set("departureDate", w.Config.Date)
	data.Set("returnDate", "")
	data.Set("returnStatus", "0")
	data.Set("adultQuantity", strconv.Itoa(w.Config.AdultQuantity))
	data.Set("infantQuantity", strconv.Itoa(w.Config.InfantQuantity))

	headers := w.Headers(true, "", "")
	
	res, err := w.Client.Request("POST", endpoint1, headers, []byte(data.Encode()))
	if err != nil {
		return nil, fmt.Errorf("search failed: %v", err)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(res), &parsed); err != nil {
		return nil, fmt.Errorf("search response invalid json: %s", string(res[:utils.Min(len(res), 100)]))
	}
	
	if val, ok := parsed["errNum"].(float64); ok && val != 0 {
		return nil, fmt.Errorf("search api error: %v", parsed["errStr"])
	}

	dataList, ok := parsed["data"].([]interface{})
	if !ok || len(dataList) == 0 {
	// fmt.Printf("[DEBUG] API get-rails returned 0 trains...\n")
		return nil, nil 
	}
	
	// --- PHASE 1: GET RAIL OPERATOR (Generic) ---
	// Legacy logic: Just take the first one (usually KAI V2 ID:12)
	// We do NOT filter by Train Code here because Train Code is not in get-rails.
	
	var transporterId string
	if len(dataList) > 0 {
		if item, ok := dataList[0].(map[string]interface{}); ok {
			transporterId, _ = item["ID"].(string)
		}
	}

	if transporterId == "" {
		// fmt.Printf("[DEBUG] No Valid Transporter ID found in get-rails.\n")
		return nil, nil // API Error or Empty
	}
	
	// fmt.Printf("[DEBUG] Phase 1 Success. Transporter ID: %s\n", transporterId)

	// Transporter Found

	endpoint2 := Host + "/transaction/booking-rail/get-schedule-from-rail"
	data2 := url.Values{}
	data2.Set("origin", w.Config.Origin)
	data2.Set("destination", w.Config.Destination)
	data2.Set("departureDate", w.Config.Date)
	data2.Set("adultQuantity", strconv.Itoa(w.Config.AdultQuantity))
	data2.Set("infantQuantity", strconv.Itoa(w.Config.InfantQuantity))
	data2.Set("transporterId", transporterId)

	res2, err := w.Client.Request("POST", endpoint2, headers, []byte(data2.Encode()))
	if err != nil {
		return nil, err
	}

	var parsed2 map[string]interface{}
	if err := json.Unmarshal([]byte(res2), &parsed2); err != nil {
		return nil, err
	}
	
	if errStr, ok := parsed2["errStr"].(string); ok && errStr != "" {
		// Log specific logic errors from API (e.g. Schedule Empty)
		// fmt.Printf("[DEBUG] Phase 2 API Error: %s\n", errStr)
		return nil, fmt.Errorf("%s", errStr)
	}

	scheduleList, ok := parsed2["schedule"].([]interface{})
	if !ok {
		return nil, nil
	}
	
	// fmt.Printf("[DEBUG] Phase 2 Success. Received %d Schedules.\n", len(scheduleList))

	return scheduleList, nil
}

// Book performs a single booking attempt
func (w *Worker) Book() (string, error) {
	if w.SelectedSchedule == nil {
		return "", fmt.Errorf("no schedule selected")
	}
	
	s := w.SelectedSchedule
	p := w.Passengers
	
	endpoint := Host + "/transaction/booking-rail/insert-booking"
	
	// Helper to safely get string from map
	get := func(key string) string {
		if val, ok := s[key].(string); ok { return val }
		if val, ok := s[key].(float64); ok { return fmt.Sprintf("%.0f", val) }
		return ""
	}
	
	// Helper to mimic PHP rawurlencode (RFC 3986)
	rawUrlEncode := func(str string) string {
		// Go's PathEscape is close to RFC 3986 (space as %20)
		return url.PathEscape(str)
	}

	// Helper to build param line: key=rawurlencode(val)
	// We also need to encode [ and ] in Keys as per customUrlEncode
	add := func(key, val string) string {
		// PHP customUrlEncode logic:
		// 1. Key: [ -> %5B, ] -> %5D
		keyEncoded := strings.ReplaceAll(key, "[", "%5B")
		keyEncoded = strings.ReplaceAll(keyEncoded, "]", "%5D")
		
		// 2. Value: rawurlencode
		valEncoded := rawUrlEncode(val)
		
		return fmt.Sprintf("%s=%s", keyEncoded, valEncoded)
	}

	var parts []string
	
	// 1. Schedule Data - STRICT ORDER
	prefix := "dataSchedule[0]"
	parts = append(parts, add(prefix+"[11]", "true"))
	parts = append(parts, add(prefix+"[ORG]", get("ORG")))
	parts = append(parts, add(prefix+"[DES]", get("DES")))
	parts = append(parts, add(prefix+"[VENDOR]", get("VENDOR")))
	parts = append(parts, add(prefix+"[TRANSPORTER_ID]", get("TRANSPORTER_ID")))
	parts = append(parts, add(prefix+"[DEP_DATETIME]", get("DEP_DATETIME")))
	parts = append(parts, add(prefix+"[ARV_DATETIME]", get("ARV_DATETIME")))
	parts = append(parts, add(prefix+"[DEP_DATE]", get("DEP_DATE")))
	parts = append(parts, add(prefix+"[ARV_DATE]", get("ARV_DATE")))
	parts = append(parts, add(prefix+"[CLASS]", get("CLASS")))
	parts = append(parts, add(prefix+"[TRANSPORTER_NO]", get("TRANSPORTER_NO")))
	parts = append(parts, add(prefix+"[TRANSPORTER_NAME]", get("TRANSPORTER_NAME")))
	parts = append(parts, add(prefix+"[SUBCLASS]", get("SUBCLASS")))
	parts = append(parts, add(prefix+"[ADULT_FARE]", get("ADULT_FARE")))
	parts = append(parts, add(prefix+"[ADULT_DISCOUNT]", get("ADULT_DISCOUNT")))
	parts = append(parts, add(prefix+"[CHILD_FARE]", "0"))
	parts = append(parts, add(prefix+"[CHILD_DISCOUNT]", "0"))
	parts = append(parts, add(prefix+"[INFANT_FARE]", "0"))
	parts = append(parts, add(prefix+"[INFANT_DISCOUNT]", "0"))
	parts = append(parts, add(prefix+"[AVB]", get("AVB")))
	parts = append(parts, add(prefix+"[EXCEED_BOOKING_TIME]", get("EXCEED_BOOKING_TIME")))
	parts = append(parts, add(prefix+"[PROP_SCHEDULE_ID]", get("PROP_SCHEDULE_ID")))
	parts = append(parts, add(prefix+"[CLASS_ID]", get("CLASS_ID")))
	parts = append(parts, add(prefix+"[ORG_ID]", get("ORG_ID")))
	parts = append(parts, add(prefix+"[DES_ID]", get("DES_ID")))
	parts = append(parts, add(prefix+"[TRIP_ID]", get("TRIP_ID")))
	parts = append(parts, add(prefix+"[TRIP_DATE]", get("TRIP_DATE")))
	parts = append(parts, add(prefix+"[DEP_DATE_2]", get("DEP_DATE_2")))
	
	// 2. Caller Data
	parts = append(parts, add("dataCaller[title]", "Mr."))
	parts = append(parts, add("dataCaller[name]", p.CallerName))
	parts = append(parts, add("dataCaller[phone]", p.CallerPhone))
	parts = append(parts, add("dataCaller[email]", p.CallerEmail))
	parts = append(parts, add("dataCaller[saveMember]", "0"))
	
	// 3. Passenger Data
	for i, pax := range p.Adults {
		base := fmt.Sprintf("dataPassenger[adult][%d]", i)
		parts = append(parts, add(base+"[name]", pax.Name))
		parts = append(parts, add(base+"[identity]", pax.Identity))
		parts = append(parts, add(base+"[saveMember]", "0"))
		parts = append(parts, add(base+"[idType]", "KTP"))
	}
	
	for i, pax := range p.Infants {
		base := fmt.Sprintf("dataPassenger[infant][%d]", i)
		parts = append(parts, add(base+"[name]", pax.Name))
		parts = append(parts, add(base+"[identity]", pax.Identity))
		parts = append(parts, add(base+"[saveMember]", "0"))
		parts = append(parts, add(base+"[idType]", "KTP"))
	}
	
	// 4. Captcha
	parts = append(parts, add("captchaResponse", "6LeZfY0UAAAAAJx9ydrLBlRh-NjlWNxFntsWjPus"))
	
	payload := strings.Join(parts, "&")
	
	headers := w.Headers(true, "", "")
	
	res, err := w.Client.Request("POST", endpoint, headers, []byte(payload))
	if err != nil {
		return "", err
	}
	
	return res, nil
}

// RunBookingLoop performs the Booking Spam (When ID is known)
func (w *Worker) RunBookingLoop() {
	utils.Eco(fmt.Sprintf("\nWorker %d started booking spam. Delay: %d seconds.\n", w.TaskID, w.Config.Delay), 10*time.Millisecond)
	
	for {
		resp, err := w.Book()
		w.HandleBookingResponse(resp, err)
		if w.StopChan != nil {
			select {
			case <-w.StopChan:
				return
			default:
			}
		}
		
		// Delay
		if w.Config.Delay > 0 {
			time.Sleep(time.Duration(w.Config.Delay) * time.Second)
		} else {
			time.Sleep(1 * time.Second)
		}
	}
}

// RunSearchAndBookLoop performs Search -> Match -> Book (SNIPER MODE)
func (w *Worker) RunSearchAndBookLoop() {
	// SCHEDULER LOGIC
	// SCHEDULER LOGIC
	if w.Config.ScheduleTime != "" {
		// Try parsing HH:mm:ss first
		targetTime, err := time.Parse("15:04:05", w.Config.ScheduleTime)
		if err != nil {
			// Fallback to HH:mm
			targetTime, err = time.Parse("15:04", w.Config.ScheduleTime)
		}
		
		if err == nil {
			now := time.Now()
			// Set target to today's date with parsed time
			target := time.Date(now.Year(), now.Month(), now.Day(), targetTime.Hour(), targetTime.Minute(), targetTime.Second(), 0, now.Location())
			
			// If target is in the past, assume tomorrow
			if target.Before(now) {
				target = target.Add(24 * time.Hour)
			}
			
			utils.Eco(fmt.Sprintf("\n[SCHEDULER] Worker %s queued for launch at %s\n", w.Config.WorkerName, target.Format("15:04:05")), 0)
			
			for {
				remaining := time.Until(target)
				if remaining <= 0 {
					break
				}
				fmt.Printf("\r[WAITING] T-Minus: %s   ", utils.FormatDuration(remaining))
				time.Sleep(1 * time.Second)
			}
			fmt.Println("\n[LAUNCH] GO GO GO!")
		}
	}

	utils.Eco(fmt.Sprintf("\nWorker %s STARTED SNIPER MODE (H-46)\nTarget: %s (%s %s)\n", w.Config.WorkerName, w.Config.TrainCode, w.Config.TrainClass, w.Config.TrainSubClass), 0)

	var target map[string]interface{}

	// --- PHASE 1: SEARCH & LOCK ---
	startTime := time.Now()
	relaxFilters := false

	for {
		// Check Stop Signal
		if w.StopChan != nil {
			select {
			case <-w.StopChan:
				return
			default:
			}
		}
		
		// Fallback Timer Check (5 Minutes)
		if !relaxFilters && time.Since(startTime) > 5*time.Minute {
			relaxFilters = true
			utils.Eco(fmt.Sprintf("\n[%s] %sTIMEOUT 5 MINS! Switching to ANY CLASS/SUBCLASS for Train %s%s\n", 
				time.Now().Format("15:04:05"), utils.ColorYellow, w.Config.TrainCode, utils.ColorReset), 0)
		}

		schedules, err := w.Search()
		if err != nil {
			errStr := err.Error()
			// Handle Server Crash (00:00 Scenario)
			if strings.Contains(errStr, "500 Internal") || strings.Contains(errStr, "502 Bad Gateway") || strings.Contains(errStr, "504 Gateway Time-out") || strings.Contains(errStr, "invalid json") {
				fmt.Printf("[%s] %sSERVER CRASH/DOWN! Sleeping 5s...%s\n", time.Now().Format("15:04:05"), utils.ColorRed, utils.ColorReset)
				time.Sleep(5 * time.Second)
				continue
			}
			
			// Print only if real error, not just empty
			fmt.Printf("[%s] Search Error: %v\n", time.Now().Format("15:04:05"), err)
		}

		for _, s := range schedules {
			sched := s.(map[string]interface{})
			tName := fmt.Sprintf("%v", sched["TRANSPORTER_NAME"])
			tNo := fmt.Sprintf("%v", sched["TRANSPORTER_NO"])
			tClass := fmt.Sprintf("%v", sched["CLASS"])
			tSub := fmt.Sprintf("%v", sched["SUBCLASS"])

			// STRICT MATCHING LOGIC (Sniper)
			match := true
			
			// 1. Train Code/No (ALWAYS REQUIRED)
			if w.Config.TrainCode != "" {
				// Must contain the code (e.g. "284" in "284" or "Serayu")
				// Use strict equality for code if numeric, or contains for name
				if tNo != w.Config.TrainCode && !strings.Contains(strings.ToUpper(tName), strings.ToUpper(w.Config.TrainCode)) {
					match = false
				}
			}
			
			// 2. Class (Skipped if Relaxed)
			if !relaxFilters && w.Config.TrainClass != "" && !strings.EqualFold(tClass, w.Config.TrainClass) {
				match = false
			}
			// 3. SubClass (Skipped if Relaxed)
			if !relaxFilters && w.Config.TrainSubClass != "" && !strings.EqualFold(tSub, w.Config.TrainSubClass) {
				match = false
			}

			if match {
				target = sched
				utils.Eco(fmt.Sprintf("\n[%s] TARGET LOCKED: %s %s (%s %s)", time.Now().Format("15:04:05"), tNo, tName, tClass, tSub), 0)
				break // Break inner loop
			}
		}

		if target != nil {
			break // Break Search Loop -> Go to Spam Phase
		}

		// Not found yet
		if !relaxFilters {
			fmt.Printf("[%s] Searching Target... (Scanned %d trains) (Timeout in %.0fs)\n", 
				time.Now().Format("15:04:05"), len(schedules), (5*time.Minute - time.Since(startTime)).Seconds())
		} else {
			fmt.Printf("[%s] Searching (ANY CLASS)... (Scanned %d trains) - Retrying...\n", time.Now().Format("15:04:05"), len(schedules))
		}
		
		time.Sleep(1 * time.Second)
		
	}

	// --- PHASE 2: SNIPER BOOKING (CHECKOUT HUNTER) ---
	w.SelectedSchedule = target
	utils.Eco(fmt.Sprintf("\n[%s] ENTERING BOOKING RAGE MODE...\n", time.Now().Format("15:04:05")), 0)

	bookingAttempts := 0

	for {
		// Check Stop Signal
		if w.StopChan != nil {
			select {
			case <-w.StopChan:
				return
			default:
			}
		}

		// Proactive Rotation Logic (Every 3 Attempts)
		bookingAttempts++
		if bookingAttempts > 0 && bookingAttempts%3 == 0 {
			timestamp := time.Now().Format("15:04:05")
			fmt.Printf("[%s] %sAuto-Rotation (3 Requests)...%s\n", timestamp, utils.ColorYellow, utils.ColorReset)
			w.rotateCaller()
		}

		// Execute Booking
		resp, err := w.Book()
		
		// Handle Response (Success / Rate Limit / Error)
		success := w.HandleBookingResponse(resp, err)
		
		if success {
			utils.Eco("\nMISSION ACCOMPLISHED. Worker Stopping.", 0)
			return
		}

		// If Failed (Full Seat or Rate Limit), we loops again immediately (or with delay)
		// Rate Limit sleep is handled inside HandleBookingResponse (120s)
		
		// User Configured Delay (Jeda Spam)
		if w.Config.Delay > 0 {
			time.Sleep(time.Duration(w.Config.Delay) * time.Second)
		} else {
			// Minimal delay for stability vs Speed
			time.Sleep(100 * time.Millisecond)
		}
	}
}

// HandleBookingResponse parses response and returns true if success
func (w *Worker) HandleBookingResponse(resp string, err error) bool {
	timestamp := time.Now().Format("15:04:05")
	if err != nil {
		fmt.Printf("[%s] Booking Request Error: %v\n", timestamp, err)
		return false
	}
	
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(resp), &parsed); err != nil {
		fmt.Printf("[%s] Invalid JSON Resp: %s\n", timestamp, resp[:utils.Min(len(resp), 50)])
		return false
	}
	
	if code, ok := parsed["code"].(string); ok && code != "" {
		// SUCCESS!
		fmt.Printf("\n[%s] %sBOOKING SUCCESS! Code: %s%s\n", timestamp, utils.ColorGreen, code, utils.ColorReset)
		
		// Telegram Notification
		utils.Eco("Sending Telegram Notification...", 0)
		pnr := w.GetBookingCode(code)
		
		sched := w.SelectedSchedule
		trainName := fmt.Sprintf("%v", sched["TRANSPORTER_NAME"])
		trainClass := fmt.Sprintf("%v %v", sched["CLASS"], sched["SUBCLASS"])
		dep := fmt.Sprintf("%v", sched["DEP_DATETIME"])
		arr := fmt.Sprintf("%v", sched["ARV_DATETIME"])
		fare := fmt.Sprintf("%v", sched["ADULT_FARE"])
		
		// Format Passengers List
		psgBlock := ""
		for _, p := range w.Passengers.Adults {
			psgBlock += fmt.Sprintf(" - %s | %s\n", p.Identity, p.Name)
		}
		
		expTime := time.Now().Add(30 * time.Minute).Format("02 January pukul 15:04")
		
		msg := fmt.Sprintf("NOTIFIKASI WORKER %s\nGDS CODE: %s\nkode booking: %s\nKereta: %s (%s)\nBerangkat: %s\nSampai: %s\nHarga per tiket: %s\nTrip: %s-%s\nPassengers: \n%s\nExpired: %s",
			w.Config.WorkerName, 
			code, // GDS CODE is actually the 'code' from booking result. PNR is GetBookingCode result.
			pnr,
			trainName, trainClass,
			dep, arr, fare,
			w.Config.Origin, w.Config.Destination,
			psgBlock,
			expTime,
		)
		
		w.SendTelegram(msg)
		return true
	}

	errStr, _ := parsed["errStr"].(string)
	if errStr == "No Seat Available" {
		fmt.Printf("[%s] %sFull Seat%s - Retrying...\n", timestamp, utils.ColorRed, utils.ColorReset)
	} else if strings.Contains(resp, "Maximum booking per minute reached") {
		fmt.Printf("[%s] %sRate Limit! Cooldown 10s...%s\n", timestamp, utils.ColorYellow, utils.ColorReset)
		time.Sleep(10 * time.Second)
	} else if strings.Contains(errStr, "Reach Rate Limit") {
		// AGGRESSIVE MODE: DO NOT SLEEP 120s!
		// Logic: If one account/IP is rate limited, try to look like a new person immediately.
		fmt.Printf("[%s] %sRATE LIMIT DETECTED! Aggressive Bypass -> Rotating Identity...%s\n", timestamp, utils.ColorYellow, utils.ColorReset)
		w.rotateCaller()
		time.Sleep(1 * time.Second)
	} else if strings.Contains(errStr, "booking dengan tidak normal") {
		// ABNORMAL BOOKING DETECTION -> ROTATE IDENTITY
		fmt.Printf("[%s] %sABNORMAL DETECTED! Rotating Caller Data...%s\n", timestamp, utils.ColorYellow, utils.ColorReset)
		w.rotateCaller()
	} else {
		if errStr == "" {
			fmt.Printf("[%s] Failed (Unknown): %s\n", timestamp, resp)
		} else {
			fmt.Printf("[%s] Failed: %s\n", timestamp, errStr)
		}
	}
	return false
}

// GetBookingCode retrieves the official PNR
func (w *Worker) GetBookingCode(gdsCode string) string {
	data := url.Values{}
	data.Set("sort", "id")
	data.Set("order", "asc")
	data.Set("offset", "0")
	data.Set("limit", "10")
	data.Set("gdsBookCode", gdsCode)
	
	headers := w.Headers(true, "", "")
	resp, err := w.Client.Request("POST", Host+"/transaction/booking-rail/search-route", headers, []byte(data.Encode()))
	if err != nil { return gdsCode }
	
	var res map[string]interface{}
	json.Unmarshal([]byte(resp), &res)
	
	if dataList, ok := res["data"].([]interface{}); ok && len(dataList) > 0 {
		if item, ok := dataList[0].(map[string]interface{}); ok {
			if code, ok := item["BOOK_CODE"].(string); ok {
				return code
			}
		}
	}
	return gdsCode
}

func (w *Worker) SendTelegram(msg string) {
	// fmt.Printf("DEBUG: SendTelegram Triggered. Token: 702... ChatID: %s\n", w.Account.ChatID)
	if w.Account.ChatID == "" { 
		fmt.Println("Warning: ChatID is EMPTY. Notification skipped.")
		return 
	}
	token := "7029497078:AAEitqHNlHl6N3k-PkwdVeoR1fKrcq0MzeY"
	
	data := url.Values{}
	data.Set("chat_id", w.Account.ChatID)
	data.Set("text", msg)
	
	resp, err := http.PostForm("https://api.telegram.org/bot"+token+"/sendMessage", data)
	if err != nil {
		fmt.Printf("Telegram Error: %v\n", err)
	} else {
		// body, _ := ioutil.ReadAll(resp.Body)
		// fmt.Printf("Telegram Resp: %s\n", string(body))
		resp.Body.Close()
	}
}

func (w *Worker) rotateCaller() {
	newName := utils.RandomName()
	newPhone := "08" + utils.RandomDigits(10)
	w.Passengers.CallerName = newName
	w.Passengers.CallerPhone = newPhone
	
	fmt.Printf("[ROTATION] New Caller Identity: %s | %s\n", newName, newPhone)
	// Add delay to ensure system sync
	time.Sleep(500 * time.Millisecond)
}

// WatchLogoutSignal runs in background to catch kill switch
func WatchLogoutSignal() {
	for {
		if _, err := os.Stat("logout.lock"); err == nil {
			fmt.Println("Logout signal received. Tabs closing...")
			ppid := os.Getppid()
			fmt.Printf("Logout signal received. Closing...\n")
			
			if runtime.GOOS == "windows" {
				exec.Command("taskkill", "/F", "/PID", fmt.Sprintf("%d", ppid)).Run()
			} else {
				exec.Command("kill", "-9", fmt.Sprintf("%d", ppid)).Run()
			}
			os.Exit(0)
		}
		time.Sleep(1 * time.Second)
	}
}
