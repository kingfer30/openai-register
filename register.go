package main

import (
	"fmt"
	"log"
	"math/rand"
	"strings"
	"time"

	"github.com/playwright-community/playwright-go"
)

const (
	GptUrl                        = "https://chatgpt.com"
	getUserConnectionInfo         = "https://chatgpt.com/public-api/get_user_connection_info"
	SignupSelector                = `button[data-testid="signup-button"]`
	InputEmailSelector            = `input[id="email-input"]`
	InputPasswordSelector         = `input[id="password"]`
	InputEmailContinueSelector    = `button[class="continue-btn"]`
	InputPasswordContinueSelector = `button[type="submit"]`
	DivResendEmail                = `div[class="onb-resend-email"]`
)

type RegisterForm struct {
	Username string `json:"username" binding:"required"` // openai 邮箱
	Password string `json:"password" binding:"required"` // openai 密码
	ImapInput
}

func OpenAIRegister(form RegisterForm, timeout int64) (any, error) {
	if form.ImapServer == "" {
		return nil, fmt.Errorf("imap server is required")
	}

	bypassCSP := true
	context, err := (*GlobalPlaywrightManager.Browser).NewContext(playwright.BrowserNewContextOptions{
		BypassCSP: &bypassCSP,
	})
	if err != nil {
		return nil, fmt.Errorf("could not create context: %v", err)
	}

	defer context.Close()

	if err := context.Route(GptUrl, func(route playwright.Route) {
		reqType := route.Request().ResourceType()
		if reqType == "stylesheet" || reqType == "image" || reqType == "font" {
			println(route.Request().URL())
			_ = route.Abort()
		} else {
			_ = route.Continue()
		}
	}); err != nil {
		log.Fatalf("could not setup route: %v", err)
	}

	page, err := context.NewPage()
	if err != nil {
		return nil, fmt.Errorf("could not create page: %v", err)
	}

	_, err = page.Goto(GptUrl)
	if err != nil {
		return nil, fmt.Errorf("could not goto: %v", err)
	}

	solveCloudflare(page, timeout)
	err = page.Route("*/**", func(route playwright.Route) {
		if strings.Contains(route.Request().URL(), getUserConnectionInfo) {
			ok := 200
			_ = route.Fulfill(playwright.RouteFulfillOptions{
				Status: &ok,
				Body:   `{"connections":[],"must_use_enterprise_sso":false}`,
			})
		} else {
			err := route.Continue()
			if err != nil {
				return
			}
		}
	})
	if err != nil {
		return nil, fmt.Errorf("could not route: %v", err)
	}

	err = clickRegister(page)
	if err != nil {
		return nil, fmt.Errorf("could not click register: %v", err)
	}
	err = inputEmail(page, form.Username)
	if err != nil {
		return nil, fmt.Errorf("could input email: %v", err)
	}
	err = inputPassword(page, form.Password)
	if err != nil {
		return nil, fmt.Errorf("could input password: %v", err)
	}

	err = checkSendEmail(page)
	if err != nil {
		return nil, fmt.Errorf("could check send email: %v", err)
	}

	if form.ImapUsername == "" {
		form.ImapUsername = form.Username
	}
	if form.ImapPassword == "" {
		form.ImapPassword = form.Password
	}

	verifyLink, err := getVerifyLink(form.ImapInput)
	if err != nil {
		return nil, fmt.Errorf("could not get verify link: %v", err)
	}

	err = navigateToURLWithRetry(page, verifyLink)
	if err != nil {
		return nil, fmt.Errorf("could not navigate to verify link: %v", err)
	}

	solveCloudflare(page, timeout)

	err = inputFullName(page, "Enzo")
	if err != nil {
		return nil, fmt.Errorf("could not input full name: %v", err)
	}

	err = inputBirthday(page, "09/02/2000")
	if err != nil {
		return nil, fmt.Errorf("could not input birthday: %v", err)
	}

	err = clickContinueButton(page)
	if err != nil {
		return nil, fmt.Errorf("could not click continue button: %v", err)
	}

	err = waitForChatGPTHomepage(page, form.Username)
	if err != nil {
		return nil, fmt.Errorf("login failed: %v", err)
	}

	response, err := page.Request().Get("https://chatgpt.com/api/auth/session")
	if err != nil {
		return nil, fmt.Errorf("could not get session: %v", err)
	}

	fmt.Println(response.Status())

	body, _ := response.Body()

	return string(body), nil
}

func solveCloudflare(page playwright.Page, timeout int64) {
	err := page.WaitForLoadState(playwright.PageWaitForLoadStateOptions{State: playwright.LoadStateNetworkidle})
	if err != nil {
		log.Fatalf("could find page: %v", err)
		return
	}

	html, err := page.Content()
	if err != nil {
		log.Fatalf("could find page content: %v", err)
		return
	}

	if strings.Contains(html, "cType: 'managed'") || strings.Contains(html, "cType: 'interactive'") {
		log.Printf("Solve Challenge")
		selector, err := page.QuerySelector("#challenge-form")
		if err != nil {
			return
		}

		err = selector.Click(playwright.ElementHandleClickOptions{
			Position: &playwright.Position{
				X: float64(rand.Intn(180-50+1) + 50),
				Y: 35,
			},
		})
		if err != nil {
			return
		}
	}

	if strings.Contains(html, "cType: 'non-interactive'") {
		time.Sleep(3 * time.Second)
	}
}

func clickRegister(page playwright.Page) error {
	button, err := page.WaitForSelector(SignupSelector, playwright.PageWaitForSelectorOptions{
		State: playwright.WaitForSelectorStateVisible,
	})
	if err != nil {
		return fmt.Errorf("could not find button: %v", err)
	}

	err = button.Click()
	if err != nil {
		return fmt.Errorf("could not click button: %v", err)
	}

	return nil
}

func inputEmail(page playwright.Page, username string) error {
	_, err := page.WaitForSelector(InputEmailSelector, playwright.PageWaitForSelectorOptions{
		State: playwright.WaitForSelectorStateVisible,
	})
	if err != nil {
		return fmt.Errorf("could not find email input: %v", err)
	}

	err = page.Fill(InputEmailSelector, username)
	if err != nil {
		return fmt.Errorf("could input email: %v", err)
	}

	continueButton, err := page.WaitForSelector(InputEmailContinueSelector, playwright.PageWaitForSelectorOptions{
		State: playwright.WaitForSelectorStateVisible,
	})
	if err != nil {
		return fmt.Errorf("could not find email input: %v", err)
	}

	err = continueButton.Click()
	if err != nil {
		return fmt.Errorf("could not click continue: %v", err)
	}

	return nil
}

func inputPassword(page playwright.Page, password string) error {
	_, err := page.WaitForSelector(InputPasswordSelector, playwright.PageWaitForSelectorOptions{
		State: playwright.WaitForSelectorStateVisible,
	})
	if err != nil {
		return fmt.Errorf("could not find password input: %v", err)
	}

	err = page.Fill(InputPasswordSelector, password)
	if err != nil {
		return fmt.Errorf("could input password: %v", err)
	}

	continueButton, err := page.WaitForSelector(InputPasswordContinueSelector, playwright.PageWaitForSelectorOptions{
		State: playwright.WaitForSelectorStateVisible,
	})
	if err != nil {
		return fmt.Errorf("could not find password input: %v", err)
	}

	err = continueButton.Click()
	if err != nil {
		return fmt.Errorf("could not click continue: %v", err)
	}

	return nil
}

func checkSendEmail(page playwright.Page) error {
	_, err := page.WaitForSelector(DivResendEmail, playwright.PageWaitForSelectorOptions{
		State: playwright.WaitForSelectorStateVisible,
	})
	if err != nil {
		return fmt.Errorf("could not find send email state: %v", err)
	}

	return nil
}

func inputFullName(page playwright.Page, name string) error {
	_, err := page.WaitForSelector(`input[placeholder="Full name"]`, playwright.PageWaitForSelectorOptions{
		State: playwright.WaitForSelectorStateVisible,
	})
	if err != nil {
		return fmt.Errorf("could not find full name input: %v", err)
	}

	err = page.Fill(`input[placeholder="Full name"]`, name)
	if err != nil {
		return fmt.Errorf("could not input full name: %v", err)
	}

	time.Sleep(time.Duration(rand.Float64()*1000+1000) * time.Millisecond)
	return nil
}

func inputBirthday(page playwright.Page, birthday string) error {
	_, err := page.WaitForSelector(`input[aria-label="Birthday (MM/DD/YYYY)"]`, playwright.PageWaitForSelectorOptions{
		State: playwright.WaitForSelectorStateVisible,
	})
	if err != nil {
		return fmt.Errorf("could not find birthday input: %v", err)
	}

	err = page.Fill(`input[aria-label="Birthday (MM/DD/YYYY)"]`, birthday)
	if err != nil {
		return fmt.Errorf("could not input birthday: %v", err)
	}

	time.Sleep(time.Duration(rand.Float64()*1000+1000) * time.Millisecond)
	return nil
}

func clickContinueButton(page playwright.Page) error {
	button, err := page.WaitForSelector(`button[type="submit"]`, playwright.PageWaitForSelectorOptions{
		State: playwright.WaitForSelectorStateVisible,
	})
	if err != nil {
		return fmt.Errorf("could not find continue button: %v", err)
	}

	err = button.Click()
	if err != nil {
		return fmt.Errorf("could not click continue button: %v", err)
	}

	time.Sleep(time.Duration(rand.Float64()*1000+2000) * time.Millisecond)
	return nil
}

func waitForChatGPTHomepage(page playwright.Page, email string) error {
	err := page.WaitForURL("https://chatgpt.com/", playwright.PageWaitForURLOptions{
		Timeout: playwright.Float(30000),
	})
	if err != nil {
		// 如果等待超时，检查当前URL
		currentURL := page.URL()
		if strings.HasPrefix(currentURL, "https://chatgpt.com/") {
			fmt.Printf("登录成功 - %s\n", email)
			return nil
		}
		return fmt.Errorf("未能跳转到ChatGPT主页 - %s: 当前URL: %s, 错误: %v", email, currentURL, err)
	}

	return nil
}

func getVerifyLink(input ImapInput) (string, error) {
	link, err := FetchUnreadEmails(input)
	if err != nil {
		return "", fmt.Errorf("could fetch unread emails: %v", err)
	}
	return link, nil
}

func navigateToURLWithRetry(page playwright.Page, url string) error {
	maxRetries := 3
	for i := 0; i < maxRetries; i++ {
		_, err := page.Goto(url)
		if err == nil {
			return nil
		}
		time.Sleep(time.Second * 2)
	}
	return fmt.Errorf("failed to navigate to URL after %d attempts", maxRetries)
}
