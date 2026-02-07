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
	fmt.Println("=== GDS BOT TELEGRAM TESTER ===")
	
	reader := bufio.NewReader(os.Stdin)
	fmt.Print("Masukan Chat ID Telegram: ")
	chatID, _ := reader.ReadString('\n')
	chatID = strings.TrimSpace(chatID)

	if chatID == "" {
		fmt.Println("Chat ID tidak boleh kosong!")
		return
	}

	token := "7029497078:AAEitqHNlHl6N3k-PkwdVeoR1fKrcq0MzeY"
	msg := "✅ TEST NOTIFICATION SUKSES!\n\nIni adalah pesan tes dari GDS Bot.\nJika anda menerima pesan ini, berarti Chat ID anda benar."

	fmt.Printf("\nMengirim pesan ke ID: %s...\n", chatID)

	data := url.Values{}
	data.Set("chat_id", chatID)
	data.Set("text", msg)

	resp, err := http.PostForm("https://api.telegram.org/bot"+token+"/sendMessage", data)
	if err != nil {
		fmt.Printf("❌ ERROR: %v\n", err)
		return
	}
	defer resp.Body.Close()

	body, _ := ioutil.ReadAll(resp.Body)
	fmt.Println("\nResponse dari Telegram:")
	fmt.Println(string(body))

	if strings.Contains(string(body), "\"ok\":true") {
		fmt.Println("\n✅ PENGIRIMAN BERHASIL!")
	} else {
		fmt.Println("\n❌ PENGIRIMAN GAGAL! Cek Chat ID anda atau pastikan sudah start bot di telegram.")
	}

	fmt.Println("\nTekan Enter untuk keluar...")
	reader.ReadString('\n')
}
