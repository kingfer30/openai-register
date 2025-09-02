package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/daodao97/xgo/xjson"
	"github.com/daodao97/xgo/xlog"
	"github.com/daodao97/xgo/xrequest"
	"github.com/playwright-community/playwright-go"
)

type AppleLogin struct {
	Location  string
	Page      playwright.Page
	lastError error
}

type LoginModel struct {
	Username     string
	Password     string
	RefreshToken string
	ImapInput
}

func (a *AppleLogin) getAppleLoginInfo() (*xjson.Json, error) {
	resp, err := xrequest.New().Get("https://login.closeai.biz/gptlogin")
	if err != nil {
		return nil, err
	}

	if resp.Error() != nil {
		return nil, resp.Error()
	}

	return resp.JSON(), nil
}

func (a *AppleLogin) handleResponse(response playwright.Response) {
	if strings.HasPrefix(response.URL(), "https://auth0.openai.com/authorize/resume?state=") {
		if response.Status() == 302 {
			location := response.Headers()["location"]
			if location != "" && strings.HasPrefix(location, "com.openai.chat://auth0.openai.com/ios/com.openai.chat/callback") {
				a.Location = location
				// a.Page.Close()
				xlog.Info("获取到回调地址", xlog.Any("location", location))

				// 添加错误处理
				if strings.Contains(location, "error=access_denied") {
					errorDesc, _ := url.QueryUnescape(strings.Split(location, "error_description=")[1])
					a.lastError = fmt.Errorf("登录被拒绝: %s", errorDesc)
				}
			}
		} else {
			text, err := response.Text()
			if err != nil {
				a.lastError = fmt.Errorf("无法获取响应文本: %v", err)
				return
			}

			responseJSON := xjson.New(text)
			if responseJSON.Get("error").String() != "" {
				errorDescription := responseJSON.Get("error_description").String()
				a.lastError = fmt.Errorf("授权恢复过程中遇到错误: %s", errorDescription)
			}
		}
	}
}

func (a *AppleLogin) AppleLogin(loginModel LoginModel, timeout int64) (*xjson.Json, error) {
	if loginModel.RefreshToken != "" {
		xlog.Info("开始刷新 token", xlog.Any("email", loginModel.Username))
		return a.handleRefreshToken(loginModel)
	}

	loginInfo, err := a.getAppleLoginInfo()
	if err != nil {
		xlog.Error("获取苹果登录信息失败", xlog.Any("email", loginModel.Username), xlog.Any("error", err))
		return nil, err
	}

	context, page, err := a.setupBrowserContext()
	if err != nil {
		xlog.Error("设置浏览器上下文失败", xlog.Any("email", loginModel.Username), xlog.Any("error", err))
		return nil, err
	}
	defer context.Close()
	a.Page = page

	xlog.Info("开始导航到登录页面", xlog.Any("email", loginModel.Username))
	if err := a.navigateToLoginPage(loginInfo, timeout); err != nil {
		xlog.Error("导航到登录页面失败", xlog.Any("email", loginModel.Username), xlog.Any("error", err))
		return nil, err
	}

	xlog.Info("开始输入用户名和密码", xlog.Any("email", loginModel.Username))
	if err := a.enterCredentials(loginModel); err != nil {
		xlog.Error("输入用户名和密码失败", xlog.Any("email", loginModel.Username), xlog.Any("error", err))
		return nil, err
	}

	// 添加错误检查
	if a.lastError != nil {
		xlog.Error("登录过程中发生错误", xlog.Any("email", loginModel.Username), xlog.Any("error", a.lastError))
		return nil, a.lastError
	}

	xlog.Info("开始检查过盾", xlog.Any("email", loginModel.Username))
	if err := a.handleLoginChallenge(loginModel, timeout); err != nil {
		xlog.Error("处理过盾失败", xlog.Any("email", loginModel.Username), xlog.Any("error", err))
		return nil, err
	}

	xlog.Info("开始获取 token", xlog.Any("email", loginModel.Username))
	return a.waitForCallbackAndGetSession(loginInfo, timeout)
}

func (a *AppleLogin) handleRefreshToken(loginModel LoginModel) (*xjson.Json, error) {
	loginInfo, err := doRefreshToken(loginModel.RefreshToken)
	if err != nil {
		return nil, err
	}
	return loginInfo, nil
}

func (a *AppleLogin) setupBrowserContext() (playwright.BrowserContext, playwright.Page, error) {
	bypassCSP := true
	context, err := (*GlobalPlaywrightManager.Browser).NewContext(playwright.BrowserNewContextOptions{
		BypassCSP: &bypassCSP,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("could not create context: %v", err)
	}

	page, err := context.NewPage()
	if err != nil {
		return nil, nil, err
	}

	return context, page, nil
}

func (a *AppleLogin) navigateToLoginPage(loginInfo *xjson.Json, timeout int64) error {
	_, err := a.Page.Goto(loginInfo.Get("loginurl").String())
	if err != nil {
		return fmt.Errorf("导航到登录页面失败: %v", err)
	}
	solveCloudflare(a.Page, timeout)
	return nil
}

func (a *AppleLogin) enterCredentials(loginModel LoginModel) error {
	xlog.Info("输入用户名", xlog.Any("email", loginModel.Username))
	emailLocator := a.Page.Locator("input#email-or-phone-input")
	if err := emailLocator.Fill(loginModel.Username); err != nil {
		return fmt.Errorf("输入用户名失败: %v", err)
	}

	xlog.Info("点击继续按钮", xlog.Any("email", loginModel.Username))
	continueLocator := a.Page.Locator("button.continue-btn")
	if err := continueLocator.Click(); err != nil {
		return fmt.Errorf("点击继续按钮失败: %v", err)
	}

	xlog.Info("等待密码输入页面", xlog.Any("email", loginModel.Username))
	if err := a.Page.WaitForURL(regexp.MustCompile(`https://auth0\.openai\.com/u/login/password.*`)); err != nil {
		return fmt.Errorf("等待密码输入页面失败: %v", err)
	}

	xlog.Info("输入密码", xlog.Any("email", loginModel.Username))
	passpwdLocator := a.Page.Locator("input#password")
	if err := passpwdLocator.Fill(loginModel.Password); err != nil {
		return fmt.Errorf("输入密码失败: %v", err)
	}

	a.Page.On("response", a.handleResponse)

	xlog.Info("提交登录表单", xlog.Any("email", loginModel.Username))
	submitLocator := a.Page.Locator("button[type=\"submit\"]")
	if err := submitLocator.Click(); err != nil {
		return fmt.Errorf("提交登录表单失败: %v", err)
	}

	// 异步检查密码错误
	go a.checkPasswordError(loginModel.Username)

	return nil
}

func (a *AppleLogin) checkPasswordError(username string) {
	xlog.Info("异步检查密码错误", xlog.Any("email", username))
	locator := a.Page.Locator("span#error-element-password").First()

	// 等待元素出现，设置超时时间
	err := locator.WaitFor(playwright.LocatorWaitForOptions{
		State:   playwright.WaitForSelectorStateVisible,
		Timeout: playwright.Float(5000), // 5秒超时
	})

	if err == nil {
		// 元素出现，说明有错误
		errorElement, err := locator.TextContent()
		if err == nil && errorElement != "" {
			errorElement = strings.TrimSpace(errorElement)
			xlog.Error("检测到密码错误", xlog.Any("email", username), xlog.Any("error", errorElement))
			a.lastError = fmt.Errorf("密码错误: %s", errorElement)
		}
	}
	// 如果等待超时或没有找到元素，就不做任何处理，继续正常流程
}

func (a *AppleLogin) handleLoginChallenge(loginModel LoginModel, timeout int64) error {
	if a.Page.IsClosed() {
		return nil
	}

	solveCloudflare(a.Page, timeout)

	xlog.Info("检查是否需要邮件验证码", xlog.Any("email", loginModel.Username))
	loginChallengeSelector := "input[placeholder=\"Code\"]"
	locator := a.Page.Locator(loginChallengeSelector)
	loginChallengePresent, err := locator.IsVisible()
	if err != nil {
		return err
	}

	if loginChallengePresent {
		xlog.Info("检测到需要邮件验证码", xlog.Any("email", loginModel.Username))
		code, err := getLoginChallengeCode(loginModel.ImapInput)
		if err != nil {
			return fmt.Errorf("获取验证码失败: %v", err)
		}

		locator := a.Page.Locator(loginChallengeSelector)
		if err := locator.Fill(code, playwright.LocatorFillOptions{
			Timeout: playwright.Float(100),
		}); err != nil {
			return err
		}

		submitLocator := a.Page.Locator("button[type=\"submit\"]")
		if err := submitLocator.Click(); err != nil {
			return err
		}
	}

	return nil
}

func (a *AppleLogin) waitForCallbackAndGetSession(loginInfo *xjson.Json, timeout int64) (*xjson.Json, error) {
	start := time.Now()
	for {
		if a.lastError != nil {
			return nil, a.lastError
		}
		if time.Since(start) > time.Duration(timeout)*time.Second {
			return nil, errors.New("等待回调超时")
		}
		if a.Location != "" {
			parsedURL, err := url.Parse(a.Location)
			if err != nil {
				return nil, err
			}
			code := parsedURL.Query().Get("code")
			if code == "" {
				return nil, errors.New("回调地址中获取 code 失败")
			}
			sessionData, err := getSession(code, loginInfo.Get("codeVerifier").String())
			if err != nil {
				return nil, err
			}
			return sessionData, nil
		}
		time.Sleep(1 * time.Second)
	}
}

func getLoginChallengeCode(input ImapInput) (string, error) {
	link, err := FetchUnreadEmails(input)
	if err != nil {
		return "", fmt.Errorf("could fetch verification code: %v", err)
	}
	return link, nil
}

func getSession(code, codeVerifier string) (*xjson.Json, error) {
	headers := map[string]string{
		"User-Agent":   "ChatGPTApp/19790 CFNetwork/1408.0.4 Darwin/22.5.0",
		"Content-Type": "application/json",
	}

	payload := map[string]string{
		"grant_type":    "authorization_code",
		"client_id":     "pdlLIX2Y72MIl2rhLhTE9VV9bN905kBh",
		"redirect_uri":  "com.openai.chat://auth0.openai.com/ios/com.openai.chat/callback",
		"code_verifier": codeVerifier,
		"code":          code,
	}

	resp, err := xrequest.New().
		SetHeaders(headers).
		SetBody(payload).
		Post("https://auth0.openai.com/oauth/token")

	if err != nil {
		return nil, fmt.Errorf("get session failed: %v", err)
	}

	if resp.Error() != nil {
		return nil, fmt.Errorf("get session failed: %v", resp.Error())
	}

	return resp.JSON(), nil
}

func doRefreshToken(refreshToken string) (*xjson.Json, error) {
	headers := map[string]string{
		"Content-Type": "application/json",
	}

	payload := map[string]interface{}{
		"redirect_uri":  "com.openai.chat://auth0.openai.com/ios/com.openai.chat/callback",
		"grant_type":    "refresh_token",
		"client_id":     "pdlLIX2Y72MIl2rhLhTE9VV9bN905kBh",
		"refresh_token": refreshToken,
	}

	resp, err := xrequest.New().
		SetHeaders(headers).
		SetBody(payload).
		Post("https://auth0.openai.com/oauth/token")

	if err != nil {
		return nil, fmt.Errorf("刷新token失败: %v", err)
	}

	if resp.Error() != nil {
		return nil, fmt.Errorf("刷新token失败: %v", resp.Error())
	}

	return resp.JSON(), nil
}

func getSessionXY(location, codeVerifier string) (*xjson.Json, error) {
	payload := map[string]string{
		"location":     location,
		"codeVerifier": codeVerifier,
	}

	resp, err := xrequest.New().
		SetBody(payload).
		Post("https://login.closeai.biz/api/getsession")
	if err != nil {
		return nil, fmt.Errorf("get session failed: %v", err)
	}

	if resp.Error() != nil {
		return nil, resp.Error()
	}

	return resp.JSON(), nil
}

func doRefreshTokenXY(refreshToken, username, password string) (*xjson.Json, error) {
	payload := map[string]string{
		"refresh_token": refreshToken,
		"username":      username,
		"password":      password,
	}
	jsonPayload, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	resp, err := xrequest.New().
		SetBody(jsonPayload).
		Post("https://209.libivan.com/applelogin")
	if err != nil {
		return nil, err
	}
	if resp.Error() != nil {
		return nil, resp.Error()
	}

	return resp.JSON(), nil
}
