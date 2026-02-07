package main

import (
	"bufio"
	"fmt"
	"io/ioutil"
	"net/http"
	"net/url"
	"os"
	"strings"
)

func main() {
	fmt.Println("=== TELEGRAM NOTIFICATION TESTER ===")
	
	// Hardcoded Token from worker.go
	token := "7029497078:AAEitqHNlHl6N3k-PkwdVeoR1fKrcq0MzeY"
	
	reader := bufio.NewReader(os.Stdin)
	fmt.Print("Enter Chat ID (e.g. 123456789): ")
	chatID, _ := reader.ReadString('\n')
	chatID = strings.TrimSpace(chatID)
	
	if chatID == "" {
		fmt.Println("Error: Chat ID cannot be empty.")
		return
	}
	
	fmt.Printf("\nSending message to ID: [%s]...\n", chatID)
	
	data := url.Values{}
	data.Set("chat_id", chatID)
	data.Set("text", "🔔 HELLO! Ini Test Notifikasi dari Bot H-KAI.\nJika pesan ini masuk, berarti config Telegram AMAN! ✅")
	
	resp, err := http.PostForm("https://api.telegram.org/bot"+token+"/sendMessage", data)
	if err != nil {
		fmt.Printf("[FAIL] HTTP Request Error: %v\n", err)
		return
	}
	defer resp.Body.Close()
	
	body, _ := ioutil.ReadAll(resp.Body)
	fmt.Printf("\n[RESPONSE FROM TELEGRAM API]:\n%s\n", string(body))
	
	if resp.StatusCode == 200 {
		fmt.Println("\n✅ STATUS: SUCCESS (Message Sent)")
	} else {
		fmt.Println("\n❌ STATUS: FAILED (Check Chat ID or Token)")
	}
	
	fmt.Println("\nPress Enter to exit...")
	reader.ReadString('\n')
}
