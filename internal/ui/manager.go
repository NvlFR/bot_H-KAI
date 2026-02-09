package ui

import (
	"bufio"
	"fmt"
	"io/ioutil"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"text/tabwriter"

	"bot_kai/internal/config"
	"bot_kai/internal/flow"
	"bot_kai/pkg/utils"
)

var (
	accountsFile = "accounts.json"
	scanner      = bufio.NewScanner(os.Stdin)
)

func RunManager() {
	accounts, _ := config.LoadAccounts(accountsFile)
	var activeAccount *config.Account

	// 1. Account Manager Loop
ACCOUNT_PICKER:
	for {
		pCfg := config.LoadProxyConfig()
		pStatus := "OFF"
		if pCfg.Enabled {
			pStatus = "ON"
		}

		fmt.Printf("Proxy Status: %s\n", pStatus)
		utils.Eco(fmt.Sprintf("%s=== ACCOUNT MANAGER ===%s\n", utils.ColorPurple, utils.ColorReset), 0)
		fmt.Println("Pilih Akun:")
		fmt.Println("")

		for i, acc := range accounts {
			fmt.Printf("%d. %s\n", i+1, acc.Username)
		}
		newIdx := len(accounts) + 1
		resetIdx := len(accounts) + 2

		fmt.Printf("%d. Tambah Akun Baru\n", newIdx)
		fmt.Printf("%d. Reset Semua Akun\n", resetIdx)
		fmt.Println("")
		fmt.Println("[T] Setting Proxy")
		fmt.Println("[N] Test Notif Telegram")

		fmt.Printf("   %sPilihan :: %s", utils.ColorYellow, utils.ColorReset)
		input := PromptString("")
		input = strings.ToUpper(input)

		if input == "T" {
			promptProxySettings()
			continue
		}

		if input == "N" {
			promptTelegramTest(nil, pCfg) // No active account, prompt for one
			continue
		}

		choice, _ := strconv.Atoi(input)

		if choice == resetIdx {
			// Confirmation
			if PromptYN("Yakin ingin mereset SEMUA akun?") {
				accounts = []config.Account{}
				config.SaveAccounts(accountsFile, accounts)
				os.Remove("active_cookie.txt")
				fmt.Println("Semua akun berhasil direset.")
			}
			continue
		} else if choice == newIdx {
			u := PromptString("   - username: ")
			p := PromptString("   - password: ")
			c := PromptString("   - chatid: ")

			// Auto email fallback
			e := "botolbarokah@gmail.com"

			accounts = append(accounts, config.Account{Username: u, Password: p, Email: e, ChatID: c})
			config.SaveAccounts(accountsFile, accounts)
			fmt.Println("Akun berhasil ditambahkan!")
			continue
		} else if choice > 0 && choice <= len(accounts) {
			activeAccount = &accounts[choice-1]

			// Check for existing session
			cookieBytes, err := ioutil.ReadFile("active_cookie.txt")
			userBytes, err2 := ioutil.ReadFile("active_user.txt")

			if err == nil && len(cookieBytes) > 0 {
				cookieStr := string(cookieBytes)
				cookieStr = strings.TrimSpace(cookieStr)

				// Validate User Identity
				if err2 == nil {
					activeUser := strings.TrimSpace(string(userBytes))
					if activeUser != activeAccount.Username {
						fmt.Printf("[%s] DIFFERENT ACCOUNT DETECTED! (Last: %s, Current: %s)\n", utils.ColorYellow, activeUser, activeAccount.Username)
						fmt.Println("Switching Account... (OTP Required)")
						os.Remove("active_cookie.txt")
						os.Remove("active_user.txt")
						goto FORCE_LOGIN
					}
				}

				wCheck := flow.NewWorker(0, *activeAccount, flow.TaskConfig{}, pCfg)
				wCheck.SetCookie(cookieStr)

				fmt.Printf("[%s] Checking existing session... ", utils.ColorYellow)
				if err := wCheck.CheckSession(); err == nil {
					fmt.Printf("%sValid! Resuming...%s\n", utils.ColorGreen, utils.ColorReset)
					break
				}
			}

		FORCE_LOGIN:

			// LOGIN LOGIC (Fallback)
			worker := flow.NewWorker(0, *activeAccount, flow.TaskConfig{}, pCfg)

			err = worker.Login()
			if err != nil {
				fmt.Printf("%sLogin Gagal: %v%s\n", utils.ColorRed, err, utils.ColorReset)
				continue
			}

			break // Go to Main Menu
		}
	}

	// 2. Main Menu Loop
	fmt.Printf("\n%sinformasi: Anda saat ini login sebagai: %s%s\n", utils.ColorYellow, activeAccount.Username, utils.ColorReset)
	fmt.Printf("%sinformasi: Anda saat ini berada di Tab Induk%s\n", utils.ColorYellow, utils.ColorReset)

	for {
		pCfg := config.LoadProxyConfig()
		utils.Eco(fmt.Sprintf("\n%s=== MENU UTAMA ===%s\n", utils.ColorPurple, utils.ColorReset), 0)
		fmt.Println("1. add new worker")
		fmt.Println("2. list worker")
		fmt.Println("3. Logout")

		menuChoice := PromptIntRange(fmt.Sprintf("   %sPilih Menu (1-3): %s", utils.ColorYellow, utils.ColorReset), 1, 3)

		switch menuChoice {
		case 1:
			// ADD NEW WORKER
			workerName := PromptUniqueWorkerName(fmt.Sprintf("\n%snama worker :: %s", utils.ColorWhite, utils.ColorYellow))

			// Load Stations
			stations, err := getStations()
			if err != nil {
				fmt.Printf("Error loading stations: %v\n", err)
				continue
			}

			// Display Stations (Table View)
			w := new(tabwriter.Writer)
			w.Init(os.Stdout, 0, 8, 2, ' ', 0)
			fmt.Fprintln(w, "Index\tID\tName\tCode")
			fmt.Fprintln(w, "-----\t--\t----\t----")
			for i, s := range stations {
				fmt.Fprintf(w, "[%d]\t%s\t%s\t%s\n", i, strconv.Itoa(i), s.Name, s.Code)
			}
			w.Flush()

			// Select Stations by Index OR Code
			fmt.Println("\n(Masukan Nomor Index ATAU Kode Stasiun ex: GMR)")
			origin := PromptStationSelection(fmt.Sprintf("%sStasiun Keberangkatan (Index/Code) :: %s", utils.ColorWhite, utils.ColorYellow), stations)
			destination := PromptStationSelection(fmt.Sprintf("%sStasiun Tujuan (Index/Code)        :: %s", utils.ColorWhite, utils.ColorYellow), stations)

			fmt.Printf("\n%stujuan dari (%s) ke (%s)%s\n", utils.ColorWhite, origin, destination, utils.ColorReset)

			adultQtyStr := PromptIntRange(fmt.Sprintf("%sjumlah penumpang dewasa::: %s", utils.ColorWhite, utils.ColorYellow), 1, 9)
			infantQtyStr := PromptIntRange(fmt.Sprintf("%sJumlah penumpang anak:: %s", utils.ColorWhite, utils.ColorYellow), 0, 9)

			// Moved Email Input Here
			inputEmail := PromptStringOptional(fmt.Sprintf("%sEmail Pemesan (Default: %s) :: %s", utils.ColorWhite, activeAccount.Email, utils.ColorYellow))
			if inputEmail == "" {
				inputEmail = activeAccount.Email
			}

			// Validasi Tanggal (Masa Depan)
			dateInput := PromptDateFuture(fmt.Sprintf("\n%stanggal (DD/MM/YYYY) :: %s", utils.ColorWhite, utils.ColorYellow))

			// H-45 Manual Train Input (Blind)
			trainCode := PromptString(fmt.Sprintf("\n%skode kereta (Transporter No, e.g. 81, 284) :: %s", utils.ColorWhite, utils.ColorYellow))
			trainClass := PromptString(fmt.Sprintf("%skelas (EKO/EKS/BIS)        :: %s", utils.ColorWhite, utils.ColorYellow))
			trainSubClass := PromptString(fmt.Sprintf("%ssubkelas (A/C/Q/H/...)     :: %s", utils.ColorWhite, utils.ColorYellow))

			fmt.Println("\nlaunching for worker")
			fmt.Println("\nsetelah worker launching, tab master ini akan kembali ke menu utama")

			spawnWorkerV2(workerName, origin, destination, dateInput, strconv.Itoa(adultQtyStr), strconv.Itoa(infantQtyStr), trainCode, trainClass, trainSubClass, inputEmail, activeAccount.ChatID)

		case 2:
			// LIST WORKER
			fmt.Println("\n=== LIST WORKER ===")
			files, _ := ioutil.ReadDir(".")
			var workers []string
			for _, f := range files {
				if strings.HasPrefix(f.Name(), "worker_") && strings.HasSuffix(f.Name(), ".json") {
					workers = append(workers, f.Name())
				}
			}

			if len(workers) == 0 {
				fmt.Println("No saved workers.")
			} else {
				for i, f := range workers {
					name := strings.TrimSuffix(strings.TrimPrefix(f, "worker_"), ".json")
					fmt.Printf("%d. %s\n", i+1, name)
				}
				fmt.Printf("%d. Run ALL Workers\n", len(workers)+1)
				fmt.Printf("99. Reset All (Delete All Workers)\n")

				// Validate List Choice
				// Range is complicated: 1..len(workers), len+1, and 99.
				// PromptInt is safest, check manually
				idx := PromptInt(fmt.Sprintf("   %sPilih :: %s", utils.ColorYellow, utils.ColorReset))

				if idx == len(workers)+1 {
					// RUN ALL
					for _, f := range workers {
						spawnLoader(f)
						time.Sleep(500 * time.Millisecond)
					}
				} else if idx == 99 {
					// RESET ALL
					if PromptYN("Are you sure? This will delete ALL saved workers!") {
						for _, f := range workers {
							os.Remove(f)
							fmt.Printf("Deleted %s\n", f)
						}
						fmt.Println("All workers reset.")
					}
				} else if idx > 0 && idx <= len(workers) {
					spawnLoader(workers[idx-1])
				} else {
					fmt.Printf("%sInvalid Selection!%s\n", utils.ColorRed, utils.ColorReset)
				}
			}

		case 3:
			// Logout - Broadcasting Shutdown Signal
			fmt.Println("Broadcasting exit signal to all workers...")
			ioutil.WriteFile("logout.lock", []byte("shutdown"), 0644)

			// Give time for workers to suicide
			time.Sleep(2 * time.Second)

			// Server-Side Logout (Crucial to prevent Error 333)
			cookieBytes, err := ioutil.ReadFile("active_cookie.txt")
			if err == nil && len(cookieBytes) > 0 {
				fmt.Println("Signing out from server...")
				wLogout := flow.NewWorker(0, *activeAccount, flow.TaskConfig{}, pCfg)
				wLogout.SetCookie(strings.TrimSpace(string(cookieBytes)))

				if csrf, err := wLogout.GetCsrfToken(); err == nil {
					wLogout.Signout(csrf)
					fmt.Println("Server session terminated.")
				} else {
					fmt.Printf("Failed to get CSRF for logout: %v (Proceeding to local clear)\n", err)
				}
			}

			// Cleanup
			os.Remove("logout.lock")
			os.Remove("active_cookie.txt") // Clear session
			os.Remove("active_user.txt")   // Clear user binding
			fmt.Println("Berhasil Logout. Tabs closed.")

			// Return to Account Picker
			// We can't easily break 2 loops from switch without label or flag.
			// Let's use goto/label or return to restart RunManager?
			// RunManager is a function. If we return, main exits?
			// Check main.go first. Assuming main calls RunManager once.
			// Better use label.
			goto ACCOUNT_PICKER
		}
	}
}

func spawnLoader(jsonFile string) {
	pCfg := config.LoadProxyConfig()

	// Get safe binary path
	bin, err := os.Executable()
	if err != nil {
		bin = "./bot_app"
		if runtime.GOOS == "windows" {
			bin = "bot_app.exe"
		}
	}

	args := []string{"-load", jsonFile}
	if pCfg.Enabled {
		args = append(args,
			"-proxy-host", pCfg.Host,
			"-proxy-port", pCfg.Port,
			"-proxy-user", pCfg.Username,
			"-proxy-pass", pCfg.Password,
			"-proxy-proto", pCfg.Protocol,
		)
	}

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		runArgs := []string{"/C", "start", "Worker " + jsonFile, "cmd", "/k", bin}
		runArgs = append(runArgs, args...)
		cmd = exec.Command("cmd", runArgs...)
	} else {
		cmdStr := fmt.Sprintf("'%s' %s; exec bash", bin, strings.Join(args, " "))
		if _, err := exec.LookPath("gnome-terminal"); err == nil {
			cmd = exec.Command("gnome-terminal", "--", "bash", "-c", cmdStr)
		} else {
			cmd = exec.Command("xterm", "-e", cmdStr)
		}
	}
	cmd.Start()
}

func spawnWorkerV2(name, org, des, date, adult, infant, code, class, subclass, email, chatid string) {
	pCfg := config.LoadProxyConfig()

	// Get safe binary path
	bin, err := os.Executable()
	if err != nil {
		bin = "./bot_app"
		if runtime.GOOS == "windows" {
			bin = "bot_app.exe"
		}
	}

	args := []string{
		"-worker",
		"-name", name,
		"-org", org,
		"-des", des,
		"-date", date,
		"-adult", adult,
		"-infant", infant,
		"-code", code,
		"-class", class,
		"-subclass", subclass,
		"-email", email,
		"-chatid", chatid,
	}

	if pCfg.Enabled {
		args = append(args,
			"-proxy-host", pCfg.Host,
			"-proxy-port", pCfg.Port,
			"-proxy-user", pCfg.Username,
			"-proxy-pass", pCfg.Password,
			"-proxy-proto", pCfg.Protocol,
		)
	}

	var cmd *exec.Cmd

	if runtime.GOOS == "windows" {
		// Use slice for args to let Go handle clean quoting
		runArgs := []string{"/C", "start", "Worker " + name, "cmd", "/k", bin}
		runArgs = append(runArgs, args...)
		cmd = exec.Command("cmd", runArgs...)
	} else {
		// Linux: gnome-terminal or xterm
		cmdStr := fmt.Sprintf("'%s' %s; exec bash", bin, strings.Join(args, " "))

		if _, err := exec.LookPath("gnome-terminal"); err == nil {
			cmd = exec.Command("gnome-terminal", "--", "bash", "-c", cmdStr)
		} else {
			cmd = exec.Command("xterm", "-e", cmdStr)
		}
	}

	err = cmd.Start()
	if err != nil {
		fmt.Printf("Failed to spawn worker: %v\n", err)
	}
}

// Deprecated: spawnWorker (Old)
func spawnWorker(tab, delay, email string) {
	// ... kept for reference or removed
}

func promptProxySettings() {
	for {
		cfg := config.LoadProxyConfig()
		status := "DISABLED"
		if cfg.Enabled {
			status = "ENABLED"
		}

		fmt.Printf("\n=== PROXY SETTINGS ===\n")
		fmt.Printf("Status: %s\n", status)
		fmt.Println("1. Toggle Proxy (ON/OFF)")
		fmt.Println("2. Update Proxy Details")
		fmt.Println("3. Kembali")

		choice := PromptInt("Pilihan: ")

		switch choice {
		case 1:
			cfg.Enabled = !cfg.Enabled
			config.SaveProxyConfig(cfg)
			fmt.Printf("Proxy %s.\n", func() string {
				if cfg.Enabled {
					return "Enabled"
				}
				return "Disabled"
			}())
		case 2:
			cfg.Host = PromptString("Host Proxy: ")
			cfg.Port = PromptString("Port Proxy: ")
			// Validate internal port if needed, but PromptInt isn't used for string field.
			// Let's use a temporary int to validate.
			for {
				if _, err := strconv.Atoi(cfg.Port); err == nil {
					break
				}
				fmt.Println("Input harus berupa angka!")
				cfg.Port = PromptString("Port Proxy: ")
			}

			cfg.Username = PromptString("Username Proxy: ")
			cfg.Password = PromptString("Password Proxy: ")

			rawType := PromptIntRange("Type (1: HTTP, 2: SOCKS5): ", 1, 2)
			cfg.Protocol = "http"
			if rawType == 2 {
				cfg.Protocol = "socks5"
			}

			config.SaveProxyConfig(cfg)
			fmt.Println("\nProxy Details Updated.")
		case 3:
			return
		default:
			fmt.Println("Pilihan tidak valid.")
		}
	}
}

func promptTelegramTest(acc *config.Account, pCfg config.ProxyConfig) {
	fmt.Println("\n=== TEST NOTIF TELEGRAM ===")

	targetChatID := ""
	targetEmail := ""
	if acc != nil {
		targetChatID = acc.ChatID
		targetEmail = acc.Email
	}

	if targetChatID == "" {
		targetChatID = PromptString("Masukan Chat ID: ")
	} else {
		fmt.Printf("Default Chat ID: %s (Pencet Enter untuk pake ini)\n", targetChatID)
		newID := PromptStringOptional("Bisa masukan ID lain: ")
		if newID != "" {
			targetChatID = newID
		}
	}

	if targetEmail == "" {
		targetEmail = "test@example.com"
	}

	// Create a dummy worker just for sending telegram
	dummyAcc := config.Account{ChatID: targetChatID, Email: targetEmail}
	w := flow.NewWorker(0, dummyAcc, flow.TaskConfig{WorkerName: "TEST_BOT"}, pCfg)

	msg := fmt.Sprintf("✅ TEST NOTIFICATION DARI BOT!\n\nStatus Proxy: %v\nChat ID: %s\nJika anda menerima pesan ini, sistem notifikasi sudah BERJALAN.",
		pCfg.Enabled, targetChatID)

	fmt.Printf("Sedang mengirim ke %s...\n", targetChatID)
	w.SendTelegram(msg)
	fmt.Println("Pesan tes telah dikirim. Cek Telegram anda!")
}
