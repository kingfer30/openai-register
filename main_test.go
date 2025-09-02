package main

import (
	"log"
	"os"
	"testing"
)

func init() {
	SetConfig(Config{
		Debug:     true,
		Timeout:   10,
		IdleTimer: 1000,
	})

	err := InitializePlaywright(config)
	if err != nil {
		log.Fatal(err)
		return
	}
}

// 主函数示例
func TestAppleLogin(t *testing.T) {
	loginModel := LoginModel{
		Username: "qbbkjly2@sendaidaigaku.info",
		Password: "hsxtypr@00011",
		ImapInput: ImapInput{
			ImapServer:   "imap.sendaidaigaku.com",
			ImapUsername: "yamazki.hibiki@sendaidaigaku.info",
			ImapPassword: os.Getenv("IMAP_PASSWORD"),
		},
	}
	appleLogin := &AppleLogin{}
	result, err := appleLogin.AppleLogin(loginModel, 30)
	if err != nil {
		t.Errorf("登录失败: %v\n", err)
	} else {
		t.Logf("登录成功: %v\n", result)
	}
}
