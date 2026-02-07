package flow

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/url"
	"strings"
	"time"

	"bot_kai/pkg/utils"
)

// Helper to save cookie
func (w *Worker) saveCookieToDisk() {
	// We check the cookie jar for the GDS cookie
	u, _ := url.Parse(Host)
	cookies := w.Client.HttpClient.Jar.Cookies(u)
	for _, c := range cookies {
		if c.Name == "GDS" {
			ioutil.WriteFile("active_cookie.txt", []byte(c.Value), 0644)
			ioutil.WriteFile("active_user.txt", []byte(w.Account.Username), 0644)
			break
		}
	}
}

// Login performs the full login flow including CSRF, OTP, and Force Logout
func (w *Worker) Login() error {
	utils.Eco(fmt.Sprintf("[%d] Logging in as %s...\n", w.TaskID, w.Account.Username), 5*time.Millisecond)

	// 1. Get CSRF Token
	csrf, err := w.GetCsrfToken()
	if err != nil {
		return fmt.Errorf("failed to get CSRF: %v", err)
	}

	// 2. Perform Login
	return w.performLogin(csrf, 0)
}

func (w *Worker) GetCsrfToken() (string, error) {
	// Simple GET to /login - typical basic header
	headers := map[string]string{
		"User-Agent": utils.RandomUserAgent(),
	}
	
	body, err := w.Client.Request("GET", Host+"/login", headers, nil)
	if err != nil {
		return "", err
	}

	// Parse CSRF from meta tag
	if start := strings.Index(body, "name=\"csrf-token\" content=\""); start != -1 {
		rest := body[start+27:]
		if end := strings.Index(rest, "\""); end != -1 {
			token := rest[:end]
			return token, nil
		}
	}
	
	return "", fmt.Errorf("CSRF token not found in response")
}

func (w *Worker) performLogin(csrf string, retry int) error {
	if retry > 3 {
		return fmt.Errorf("max login retries exceeded")
	}

	endpoint := Host + "/login/login"
	data := url.Values{}
	data.Set("username", w.Account.Username)
	data.Set("password", w.Account.Password)
	if retry > 0 {
		// Attempt to force login or kill previous session
		data.Set("force", "1")
		data.Set("confirm", "1") // Just in case
	}

	headers := w.Headers(true, "", csrf)

	res, err := w.Client.Request("POST", endpoint, headers, []byte(data.Encode()))
	if err != nil {
		return err
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(res), &parsed); err != nil {
		return fmt.Errorf("invalid json response: %v", err)
	}

	errNum := 0
	if val, ok := parsed["errNum"].(float64); ok {
		errNum = int(val)
	}

	// Handle OTP (999)
	if errNum == 999 {
		fmt.Printf("[%d] OTP Required! Please check SMS/Email.\n", w.TaskID)
		fmt.Printf("[%d] Enter OTP: ", w.TaskID)
		var otp string
		fmt.Scanln(&otp)

		return w.checkOtp(csrf, otp)
	}

	// Handle Session Stuck (333)
	if errNum == 333 {
		fmt.Printf("[%d] Account Stuck (Error 333). Force Logout...\n", w.TaskID)
		w.Signout(csrf)
		time.Sleep(2 * time.Second)
		return w.performLogin(csrf, retry+1)
	}

	// Success check
	if errNum == 0 {
		userId := ""
		if result, ok := parsed["result"].(map[string]interface{}); ok {
			if uid, ok := result["USER_ID"].(string); ok {
				userId = uid
			}
		}
		utils.Eco(fmt.Sprintf("[%d] Login Success! UserID: %s\n", w.TaskID, userId), 5*time.Millisecond)
		
		// Save cookie to active_cookie.txt
		w.saveCookieToDisk()
		
		return nil
	}

	return fmt.Errorf("login failed: %v", parsed)
}

func (w *Worker) checkOtp(csrf string, otp string) error {
	endpoint := Host + "/login/check-otp"
	data := url.Values{}
	data.Set("username", w.Account.Username)
	data.Set("password", w.Account.Password)
	data.Set("otp", otp)

	headers := w.Headers(true, "", csrf)
	res, err := w.Client.Request("POST", endpoint, headers, []byte(data.Encode()))
	if err != nil {
		return err
	}
	
	if strings.Contains(res, "\"errNum\":0") {
		fmt.Printf("[%d] OTP Verified. Login Success.\n", w.TaskID)
		w.saveCookieToDisk() // Save here too
		return nil
	}
	return fmt.Errorf("OTP validation failed: %s", res)
}

func (w *Worker) Signout(csrf string) {
	endpoint := Host + "/login/logout"
	headers := w.Headers(true, "", csrf)
	w.Client.Request("POST", endpoint, headers, []byte("_method=POST"))
}

// CheckSession verifies if the current cookie is still valid
func (w *Worker) CheckSession() error {
	// Try accessing the dashboard or main page
	endpoint := Host + "/"
	// Header without specific CSRF initially
	headers := w.Headers(false, "", "") 
	
	// Ensure cookie usage is forced from Jar? Helper Headers() does it if we pass cookie, 
	// but w.Client.Request also uses Jar. 
	// We'll rely on Jar being set.
	
	res, err := w.Client.Request("GET", endpoint, headers, nil)
	if err != nil {
		return err
	}
	
	// If redirected to login or contains login form
	if strings.Contains(res, "login-form") || strings.Contains(res, "/login/login") {
		return fmt.Errorf("session invalid")
	}
	
	// Simple check: if we see "Logout" button or User Profile, it's valid.
	if strings.Contains(res, "Logout") || strings.Contains(res, "Sign Out") || strings.Contains(res, "Dashboard") {
		return nil
	}
	
	// If ambiguous, assume invalid to be safe, or valid if not login page?
	// Let's assume if it doesn't have "login-form", it *might* be okay, but "Logout" is safer.
	// But let's check for the specific Error 333 text just in case? No that's for login.
	
	// Fallback: Check if we are NOT at login page.
	if !strings.Contains(res, "name=\"username\"") {
		return nil // Assume valid if no login inputs
	}
	
	return fmt.Errorf("session expired")
}
