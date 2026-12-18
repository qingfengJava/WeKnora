// Package feishuapi is a minimal Feishu (Lark) Open Platform client covering
// exactly the two surfaces WeKnora needs:
//
//   - SSO: authen/v1 authorization-code exchange + user_info
//   - Address book: contact/v3 departments and department users
//
// It is deliberately separate from internal/im/feishu: that package speaks the
// IM long-connection protocol for chat channels, while this one is a plain
// REST client for platform identity features.
package feishuapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// 区域取值：feishu = 飞书（国内），lark = Lark（国际）。
const (
	RegionFeishu = "feishu"
	RegionLark   = "lark"
)

// 飞书开放平台 API 错误码：token 失效需要重新获取。
const (
	codeAppTokenInvalid    = 99991661
	codeTenantTokenInvalid = 99991663
)

// baseURL 返回区域对应的开放平台域名。白名单式拼接，拒绝任意 host，
// 避免把 app_secret 发到运营者误填的地址上。
func baseURL(region string) string {
	if strings.EqualFold(strings.TrimSpace(region), RegionLark) {
		return "https://open.larksuite.com"
	}
	return "https://open.feishu.cn"
}

// Client 是带 token 缓存的飞书 REST 客户端，可并发安全复用。
type Client struct {
	appID      string
	appSecret  string
	base       string
	httpClient *http.Client

	mu             sync.Mutex
	appToken       string
	appTokenExpiry time.Time
	tenantToken    string
	tenantTokenExp time.Time
}

// New 构造客户端。region 为空时按国内飞书处理。
func New(appID, appSecret, region string) *Client {
	return &Client{
		appID:      strings.TrimSpace(appID),
		appSecret:  strings.TrimSpace(appSecret),
		base:       baseURL(region),
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}
}

// envelope 是飞书所有 REST 响应的公共外壳。
type envelope struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

// apiError 把 code/msg 变成可读错误，方便同步记录里直接展示。
type apiError struct {
	Code int
	Msg  string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("feishu api error code=%d msg=%s", e.Code, e.Msg)
}

// do 执行一次 JSON 请求，解包 envelope 并把 data 反序列化到 out。
func (c *Client) do(
	ctx context.Context, method, path string, query url.Values,
	header map[string]string, body any, out any,
) error {
	endpoint := c.base + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}

	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(payload)
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	for key, value := range header {
		req.Header.Set(key, value)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 && len(raw) == 0 {
		return fmt.Errorf("feishu http %d", resp.StatusCode)
	}

	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("feishu response decode failed (http %d): %w", resp.StatusCode, err)
	}
	if env.Code != 0 {
		return &apiError{Code: env.Code, Msg: env.Msg}
	}
	if out != nil {
		// 飞书响应分两种形态：业务接口把结果放在 data 里，而
		// tenant_access_token / app_access_token 等鉴权接口把字段平铺在顶层。
		// 无 data 时按顶层字段解码，否则这两类接口会拿到空令牌。
		if len(env.Data) > 0 && string(env.Data) != "null" {
			if err := json.Unmarshal(env.Data, out); err != nil {
				return fmt.Errorf("feishu data decode failed: %w", err)
			}
		} else if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("feishu response decode failed: %w", err)
		}
	}
	return nil
}

// AppAccessToken 获取并缓存 app_access_token（用于换 user_access_token）。
func (c *Client) AppAccessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	if c.appToken != "" && time.Now().Before(c.appTokenExpiry) {
		token := c.appToken
		c.mu.Unlock()
		return token, nil
	}
	c.mu.Unlock()

	var out struct {
		AppAccessToken string `json:"app_access_token"`
		Expire         int    `json:"expire"`
	}
	err := c.do(ctx, http.MethodPost, "/open-apis/auth/v3/app_access_token/internal",
		nil, nil, map[string]string{"app_id": c.appID, "app_secret": c.appSecret}, &out)
	if err != nil {
		return "", err
	}
	if out.AppAccessToken == "" {
		return "", errors.New("feishu app_access_token empty")
	}

	c.mu.Lock()
	c.appToken = out.AppAccessToken
	c.appTokenExpiry = time.Now().Add(time.Duration(out.Expire-120) * time.Second)
	c.mu.Unlock()
	return out.AppAccessToken, nil
}

// TenantAccessToken 获取并缓存 tenant_access_token（用于通讯录接口）。
func (c *Client) TenantAccessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	if c.tenantToken != "" && time.Now().Before(c.tenantTokenExp) {
		token := c.tenantToken
		c.mu.Unlock()
		return token, nil
	}
	c.mu.Unlock()

	var out struct {
		TenantAccessToken string `json:"tenant_access_token"`
		Expire            int    `json:"expire"`
	}
	err := c.do(ctx, http.MethodPost, "/open-apis/auth/v3/tenant_access_token/internal",
		nil, nil, map[string]string{"app_id": c.appID, "app_secret": c.appSecret}, &out)
	if err != nil {
		return "", err
	}
	if out.TenantAccessToken == "" {
		return "", errors.New("feishu tenant_access_token empty")
	}

	c.mu.Lock()
	c.tenantToken = out.TenantAccessToken
	c.tenantTokenExp = time.Now().Add(time.Duration(out.Expire-120) * time.Second)
	c.mu.Unlock()
	return out.TenantAccessToken, nil
}

// UserToken 是授权码换来的用户态 token。
type UserToken struct {
	AccessToken string `json:"access_token"`
	OpenID      string `json:"open_id"`
	UnionID     string `json:"union_id"`
	ExpiresIn   int    `json:"expires_in"`
	Scope       string `json:"scope"`
}

// ExchangeCode 用授权码换取 user_access_token。
func (c *Client) ExchangeCode(ctx context.Context, code string) (*UserToken, error) {
	appToken, err := c.AppAccessToken(ctx)
	if err != nil {
		return nil, err
	}
	var out UserToken
	err = c.do(ctx, http.MethodPost, "/open-apis/authen/v1/oidc/access_token",
		nil,
		map[string]string{"Authorization": "Bearer " + appToken},
		map[string]string{"grant_type": "authorization_code", "code": strings.TrimSpace(code)},
		&out)
	if err != nil {
		return nil, err
	}
	if out.AccessToken == "" {
		return nil, errors.New("feishu user_access_token empty")
	}
	return &out, nil
}

// UserProfile 是 authen/v1/user_info 的关键字段（字段名与飞书保持一致）。
type UserProfile struct {
	OpenID         string   `json:"open_id"`
	UnionID        string   `json:"union_id"`
	UserID         string   `json:"user_id"`
	Name           string   `json:"name"`
	EnName         string   `json:"en_name"`
	Email          string   `json:"email"`
	EnterpriseMail string   `json:"enterprise_email"`
	Mobile         string   `json:"mobile"`
	AvatarURL      string   `json:"avatar_url"`
	EmployeeNo     string   `json:"employee_no"`
	TenantKey      string   `json:"tenant_key"`
	DepartmentIDs  []string `json:"department_ids"`
}

// UserInfo 用 user_access_token 拉取登录人资料。employee_no 在部分应用
// 权限下不返回，调用方可再用 FetchEmployeeNo 补一次。
func (c *Client) UserInfo(ctx context.Context, userAccessToken string) (*UserProfile, error) {
	var out UserProfile
	err := c.do(ctx, http.MethodGet, "/open-apis/authen/v1/user_info",
		nil, map[string]string{"Authorization": "Bearer " + userAccessToken}, nil, &out)
	if err != nil {
		return nil, err
	}
	if out.OpenID == "" {
		return nil, errors.New("feishu user_info missing open_id")
	}
	return &out, nil
}

// contactUser 是通讯录 v3 的用户对象（只取用到的字段）。
type contactUser struct {
	OpenID         string `json:"open_id"`
	UnionID        string `json:"union_id"`
	UserID         string `json:"user_id"`
	Name           string `json:"name"`
	EnName         string `json:"en_name"`
	Email          string `json:"email"`
	EnterpriseMail string `json:"enterprise_email"`
	Mobile         string `json:"mobile"`
	Avatar         struct {
		Avatar240 string `json:"avatar_240"`
		Avatar640 string `json:"avatar_640"`
	} `json:"avatar"`
	EmployeeNo    string   `json:"employee_no"`
	JobTitle      string   `json:"job_title"`
	LeaderUserID  string   `json:"leader_user_id"`
	DepartmentIDs []string `json:"department_ids"`
	Status        struct {
		IsActivated bool `json:"is_activated"`
		IsResigned  bool `json:"is_resigned"`
	} `json:"status"`
}

// FetchEmployeeNo 通过通讯录接口补取工号。缺少通讯录权限时返回空串与错误，
// 调用方按“工号不可用”降级处理，不影响登录。
func (c *Client) FetchEmployeeNo(ctx context.Context, openID string) (string, error) {
	tenantToken, err := c.TenantAccessToken(ctx)
	if err != nil {
		return "", err
	}
	var out struct {
		User contactUser `json:"user"`
	}
	query := url.Values{}
	query.Set("user_id_type", "open_id")
	query.Set("department_id_type", "open_department_id")
	err = c.do(ctx, http.MethodGet, "/open-apis/contact/v3/users/"+url.PathEscape(openID),
		query, map[string]string{"Authorization": "Bearer " + tenantToken}, nil, &out)
	if err != nil {
		return "", err
	}
	return out.User.EmployeeNo, nil
}

// Department 是通讯录部门节点。
type Department struct {
	DepartmentID     string `json:"open_department_id"`
	ParentDepartment string `json:"parent_department_id"`
	Name             string `json:"name"`
	MemberCount      int    `json:"member_count"`
	LeaderUserID     string `json:"leader_user_id"`
}

// ListDepartments 从根部门（id=0）广度优先拉取整棵部门树。
func (c *Client) ListDepartments(ctx context.Context) ([]*Department, error) {
	tenantToken, err := c.TenantAccessToken(ctx)
	if err != nil {
		return nil, err
	}

	header := map[string]string{"Authorization": "Bearer " + tenantToken}
	seen := map[string]bool{"0": true}
	queue := []string{"0"}
	result := make([]*Department, 0, 64)

	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]

		pageToken := ""
		for {
			query := url.Values{}
			query.Set("department_id_type", "open_department_id")
			query.Set("page_size", "50")
			if pageToken != "" {
				query.Set("page_token", pageToken)
			}

			var out struct {
				Items     []*Department `json:"items"`
				HasMore   bool          `json:"has_more"`
				PageToken string        `json:"page_token"`
			}
			path := "/open-apis/contact/v3/departments/" + url.PathEscape(parent) + "/children"
			if err := c.do(ctx, http.MethodGet, path, query, header, nil, &out); err != nil {
				return nil, err
			}
			for _, dept := range out.Items {
				if dept == nil || dept.DepartmentID == "" || seen[dept.DepartmentID] {
					continue
				}
				// children 接口在部分版本不返回 parent，用 BFS 的父节点兜底，
				// 否则镜像里的部门树会断链。
				if dept.ParentDepartment == "" {
					dept.ParentDepartment = parent
				}
				seen[dept.DepartmentID] = true
				queue = append(queue, dept.DepartmentID)
				result = append(result, dept)
			}
			if !out.HasMore || out.PageToken == "" {
				break
			}
			pageToken = out.PageToken
		}
	}
	return result, nil
}

// User 是同步用的员工快照。
type User struct {
	OpenID        string
	UnionID       string
	UserID        string
	Name          string
	EnName        string
	Email         string
	Mobile        string
	AvatarURL     string
	EmployeeNo    string
	JobTitle      string
	LeaderUserID  string
	DepartmentIDs []string
	IsActivated   bool
	IsResigned    bool
}

// ListDepartmentUsers 拉取某部门直属员工（不含子部门），自动翻页。
func (c *Client) ListDepartmentUsers(ctx context.Context, departmentID string) ([]*User, error) {
	tenantToken, err := c.TenantAccessToken(ctx)
	if err != nil {
		return nil, err
	}
	header := map[string]string{"Authorization": "Bearer " + tenantToken}

	if departmentID == "" {
		departmentID = "0"
	}

	result := make([]*User, 0, 64)
	pageToken := ""
	for {
		query := url.Values{}
		query.Set("department_id", departmentID)
		query.Set("department_id_type", "open_department_id")
		query.Set("user_id_type", "open_id")
		query.Set("page_size", "50")
		if pageToken != "" {
			query.Set("page_token", pageToken)
		}

		var out struct {
			Items     []contactUser `json:"items"`
			HasMore   bool          `json:"has_more"`
			PageToken string        `json:"page_token"`
		}
		err := c.do(ctx, http.MethodGet, "/open-apis/contact/v3/users/find_by_department",
			query, header, nil, &out)
		if err != nil {
			return nil, err
		}
		for _, item := range out.Items {
			if item.OpenID == "" {
				continue
			}
			avatar := item.Avatar.Avatar640
			if avatar == "" {
				avatar = item.Avatar.Avatar240
			}
			email := item.Email
			if email == "" {
				email = item.EnterpriseMail
			}
			result = append(result, &User{
				OpenID:        item.OpenID,
				UnionID:       item.UnionID,
				UserID:        item.UserID,
				Name:          item.Name,
				EnName:        item.EnName,
				Email:         email,
				Mobile:        item.Mobile,
				AvatarURL:     avatar,
				EmployeeNo:    item.EmployeeNo,
				JobTitle:      item.JobTitle,
				LeaderUserID:  item.LeaderUserID,
				DepartmentIDs: item.DepartmentIDs,
				IsActivated:   item.Status.IsActivated,
				IsResigned:    item.Status.IsResigned,
			})
		}
		if !out.HasMore || out.PageToken == "" {
			break
		}
		pageToken = out.PageToken
	}
	return result, nil
}
