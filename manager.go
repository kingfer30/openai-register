package main

import (
	"github.com/playwright-community/playwright-go"
	"log"
	"sync"
	"time"
)

// PlaywrightManager 结构体用于管理 Playwright 的生命周期
type PlaywrightManager struct {
	Playwright *playwright.Playwright
	Browser    *playwright.Browser
	mu         sync.RWMutex
	idleTimer  *time.Timer
}

// GlobalPlaywrightManager 是全局的 Playwright 管理器
var GlobalPlaywrightManager *PlaywrightManager

// InitializePlaywright 初始化 Playwright
func InitializePlaywright(config Config) error {
	pw, err := playwright.Run()
	if err != nil {
		return err
	}

	browser, err := pw.Firefox.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(!config.Debug),
	})
	if err != nil {
		return err
	}

	GlobalPlaywrightManager = &PlaywrightManager{
		Playwright: pw,
		Browser:    &browser,
		// 设置空闲时间为两分钟
		idleTimer: time.NewTimer(time.Duration(config.IdleTimer) * time.Minute),
	}

	go GlobalPlaywrightManager.monitorIdle() // 启动监控空闲的 goroutine

	return nil
}

// CleanupPlaywright 清理 Playwright 资源
func CleanupPlaywright() {
	if GlobalPlaywrightManager != nil {
		GlobalPlaywrightManager.mu.Lock()
		defer GlobalPlaywrightManager.mu.Unlock()

		if GlobalPlaywrightManager.Browser != nil {
			if err := (*GlobalPlaywrightManager.Browser).Close(); err != nil {
				log.Println("Failed to close browser:", err)
			}
			GlobalPlaywrightManager.Browser = nil
		}
		if err := GlobalPlaywrightManager.Playwright.Stop(); err != nil {
			log.Println("Failed to stop Playwright:", err)
		}
	}
}

// monitorIdle 监控空闲状态并在空闲时关闭浏览器
func (pm *PlaywrightManager) monitorIdle() {
	for {
		<-pm.idleTimer.C // 等待定时器到期
		pm.mu.Lock()
		if pm.Browser != nil {
			log.Println("Closing browser due to inactivity.")
			if err := (*pm.Browser).Close(); err != nil {
				log.Println("Failed to close browser:", err)
			}
			pm.Browser = nil
		}
		pm.mu.Unlock()
	}
}

// GetBrowser 获取浏览器实例
func GetBrowser() (*playwright.Browser, error) {
	GlobalPlaywrightManager.mu.Lock()
	defer GlobalPlaywrightManager.mu.Unlock()

	// 如果浏览器为空，则启动新的浏览器
	if GlobalPlaywrightManager.Browser == nil {
		log.Println("Starting a new browser instance.")
		pw, err := playwright.Run()
		if err != nil {
			return nil, err
		}

		browser, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
			Headless: playwright.Bool(true),
		})
		if err != nil {
			return nil, err
		}

		GlobalPlaywrightManager.Playwright = pw
		GlobalPlaywrightManager.Browser = &browser
	}

	// 重置定时器
	if !GlobalPlaywrightManager.idleTimer.Stop() {
		<-GlobalPlaywrightManager.idleTimer.C
	}
	GlobalPlaywrightManager.idleTimer.Reset(2 * time.Minute)

	return GlobalPlaywrightManager.Browser, nil
}
