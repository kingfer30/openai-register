package main

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"io/ioutil"
	"log"
	"net/http"
	"regexp"
	"strings"

	"github.com/emersion/go-message/mail"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/client"
)

type ImapInput struct {
	ImapServer       string `json:"imap_server" binding:"required"` // imap 服务器
	ImapUsername     string `json:"imap_username"`                  // imap 邮箱, 为空时表示使用 openai 注册的邮箱
	ImapPassword     string `json:"imap_password"`                  // imap 密码, 为空时表示使用 openai 注册的密码
	ImapDeliveredTo  string `json:"imap_delivered_to"`              // 别名邮箱, 为空时表示非别名邮箱
	ImapRefreshToken string `json:"imap_refresh_token"`             // 邮箱的Refresh Token
	ImapClientId     string `json:"imap_client_id"`                 // 邮箱的ClientId
}
type xoauth2Client struct {
	username string
	token    string
}

func (a *xoauth2Client) Start() (string, []byte, error) {
	authString := fmt.Sprintf("user=%s\x01auth=Bearer %s\x01\x01", a.username, a.token)
	return "XOAUTH2", []byte(authString), nil
}

func (a *xoauth2Client) Next(challenge []byte) ([]byte, error) {
	return nil, nil
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

func GetAccessToken(clientID string, refreshToken string) (string, error) {
	data := fmt.Sprintf("client_id=%s&grant_type=refresh_token&refresh_token=%s", clientID, refreshToken)
	resp, err := http.Post("https://login.microsoftonline.com/consumers/oauth2/v2.0/token", "application/x-www-form-urlencoded", strings.NewReader(data))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	
	var tokenResponse TokenResponse
	if err := json.Unmarshal(body, &tokenResponse); err != nil {
		return "", err
	}

	fmt.Println("AccessToken:", tokenResponse.AccessToken)
	return tokenResponse.AccessToken, nil
}

// FetchUnreadEmails 封装了连接IMAP服务器和获取未读邮件的逻辑
func FetchUnreadEmails(form ImapInput) (string, error) {
	accessToken, err := GetAccessToken(form.ImapClientId, form.ImapRefreshToken)
	if err != nil {
		return "", err
	}
	if accessToken == "" {
		return "", fmt.Errorf("access_token is empty")
	}
	c, err := client.DialTLS(form.ImapServer, &tls.Config{
		InsecureSkipVerify: true,
	})
	if err != nil {
		return "", err
	}
	defer func(c *client.Client) {
		err := c.Logout()
		if err != nil {
			log.Fatalf("could not logout imap server")
		}
	}(c)

	// 登录
	auth := &xoauth2Client{
		username: form.ImapUsername,
		token:    accessToken,
	}

	if err := c.Authenticate(auth); err != nil {
		return "", err
	}
	// 选择收件箱
	result, err := getMailInfo(c, "INBOX", "noreply@tm.openai.com", "Verify your email", form)
	log.Printf("INBOX Mail: %s", result)
	if result != "" {
		return result, nil
	}

	// 选择收件箱
	result, err = getMailInfo(c, "Junk", "noreply@tm.openai.com", "Verify your email", form)
	log.Printf("Junk Mail: %s", result)
	if result != "" {
		return result, nil
	}
	return "", fmt.Errorf("no unread emails found")
}
func getMailInfo(c *client.Client, boxName string, fromAddress string, search_in string, form ImapInput) (string, error) {

	if boxName == "" {
		boxName = "INBOX"
	}
	_, err := c.Select(boxName, false)
	if err != nil {
		return "", err
	}

	// 设置搜索条件
	criteria := imap.NewSearchCriteria()
	criteria.WithFlags = []string{imap.SeenFlag}
	criteria.Header.Add("From", fromAddress)
	if form.ImapDeliveredTo != "" {
		criteria.Header.Add("Delivered-To", form.ImapDeliveredTo)
	}

	// 执行搜索
	ids, err := c.Search(criteria)
	if err != nil {
		return "", fmt.Errorf("could search emails: %v", err)
	}
	if len(ids) == 0 {
		return "", fmt.Errorf("No emails %s found", fromAddress)
	}

	// 创建一个信箱消息的序列号集合
	seqSet := new(imap.SeqSet)
	seqSet.AddNum(ids...)
	if len(ids) == 0 {
		log.Printf("No unread emails from %s found", fromAddress)
	}

	// 设置所需的邮件字段
	section := &imap.BodySectionName{}
	items := []imap.FetchItem{section.FetchItem()}

	// 执行获取操作
	messages := make(chan *imap.Message, len(ids))
	go func() {
		if err := c.Fetch(seqSet, items, messages); err != nil {
			log.Fatalf("Error fetching emails: %v", err)
		}
	}()

	result := ""
	// 处理获取到的邮件
	for msg := range messages {
		if msg == nil {
			return "", fmt.Errorf("server didn't return message")
		}

		r := msg.GetBody(section)
		if r == nil {
			return "", fmt.Errorf("server didn't return message body")
		}

		mr, err := mail.CreateReader(r)
		if err != nil {
			return "", fmt.Errorf("could create mail reader: %v", err)
		}

		// 处理获取到的邮件
		for {
			p, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				return "", fmt.Errorf("could get next part: %v", err)
			}

			switch h := p.Header.(type) {
			case *mail.InlineHeader:
				subject, err := mr.Header.Subject()
				if err == nil && strings.HasPrefix(subject, search_in) {
					return strings.TrimSpace(strings.Replace(subject, search_in, "", 1)), nil
				}
				body, err := io.ReadAll(p.Body)
				if err != nil {
					return "", fmt.Errorf("could read part body: %v", err)
				}
				result = extractURLsFromPlatformOpenAI(string(body))
			case *mail.AttachmentHeader:
				result, _ := h.Filename()
				fmt.Printf("Attachment: %s\n", result)
			}
			if result != "" {
				break
			}
		}
	}
	return result, nil
}

// 提取并打印正文中的URL
func extractURLsFromPlatformOpenAI(s string) string {
	re := regexp.MustCompile(`https://platform\.openai\.com[^\s>]+`)
	matches := re.FindAllString(s, -1)
	for _, match := range matches {
		// 处理HTML字符实体
		url := strings.Replace(match, "&amp;", "&", -1)
		return url
	}

	return ""
}

// 将邮件地址列表格式化成字符串
func formatAddressList(list []*mail.Address) string {
	var formatted []string
	for _, addr := range list {
		formatted = append(formatted, fmt.Sprintf("%q <%s>", addr.Name, addr.Address))
	}
	return fmt.Sprintf("[%s]", strings.Join(formatted, ", "))
}
