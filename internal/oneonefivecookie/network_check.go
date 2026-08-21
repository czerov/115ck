package oneonefivecookie

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"time"
)

func (c *Client) CheckNetwork(ctx context.Context, app, proxyMode string) []NetworkCheckResult {
	proxyMode = NormalizeProxyMode(proxyMode)
	spec := loginAppSpecFor(app)
	qrEndpoint := fmt.Sprintf("%s/api/1.0/%s/1.0/token/", c.qrCodeBaseURL, stableQRCodeTokenApp)
	loginEndpoint := fmt.Sprintf("%s/app/1.0/%s/1.0/login/qrcode/", c.passportBaseURL, url.PathEscape(spec.App))

	results := []NetworkCheckResult{
		c.runNetworkCheck(ctx, "二维码接口（当前设置）", networkModeName(proxyMode, true), http.MethodGet, qrEndpoint, c.qrHTTPClient(proxyMode), nil),
		c.runNetworkCheck(ctx, "绑定接口（当前设置）", networkModeName(proxyMode, false), http.MethodPost, loginEndpoint, c.loginHTTPClientFor(proxyMode), newInvalidLoginProbeBody()),
	}
	switch proxyMode {
	case ProxyModeDirect:
		results = append(results,
			c.runNetworkCheck(ctx, "二维码接口（代理对照）", "proxy", http.MethodGet, qrEndpoint, c.proxyHTTPClient, nil),
			c.runNetworkCheck(ctx, "绑定接口（代理对照）", "proxy", http.MethodPost, loginEndpoint, c.proxyHTTPClient, newInvalidLoginProbeBody()),
		)
	case ProxyModeQRCodeOnly:
		results = append(results,
			c.runNetworkCheck(ctx, "二维码接口（直连对照）", "direct", http.MethodGet, qrEndpoint, c.httpClient, nil),
			c.runNetworkCheck(ctx, "绑定接口（代理对照）", "proxy", http.MethodPost, loginEndpoint, c.proxyHTTPClient, newInvalidLoginProbeBody()),
		)
	case ProxyModeAll:
		results = append(results,
			c.runNetworkCheck(ctx, "二维码接口（直连对照）", "direct", http.MethodGet, qrEndpoint, c.httpClient, nil),
			c.runNetworkCheck(ctx, "绑定接口（直连对照）", "direct", http.MethodPost, loginEndpoint, c.loginHTTPClient, newInvalidLoginProbeBody()),
		)
	}
	return results
}

func networkModeName(proxyMode string, isQRCode bool) string {
	proxyMode = NormalizeProxyMode(proxyMode)
	if proxyMode == ProxyModeAll || (proxyMode == ProxyModeQRCodeOnly && isQRCode) {
		return "proxy"
	}
	return "direct"
}

func newInvalidLoginProbeBody() *requestBody {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("account", "115ck-network-check")
	_ = writer.Close()
	headers := textproto.MIMEHeader{}
	headers.Set("Content-Type", writer.FormDataContentType())
	return &requestBody{reader: &body, headers: headers}
}

func (c *Client) runNetworkCheck(ctx context.Context, name, mode, method, endpoint string, httpClient *http.Client, body *requestBody) NetworkCheckResult {
	result := NetworkCheckResult{Name: name, Mode: mode, Transport: networkTransportLabel(mode), Method: method, URL: endpoint}
	if parsed, err := url.Parse(endpoint); err == nil {
		result.Host = parsed.Hostname()
		result.IPs, result.ResolveError = lookupHostIPs(ctx, result.Host)
	}

	requestCtx, cancel := context.WithTimeout(ctx, c.requestTimeout)
	defer cancel()
	var reader io.Reader
	if body != nil {
		reader = body.reader
	}
	req, err := http.NewRequestWithContext(requestCtx, method, endpoint, reader)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
	req.Header.Set("User-Agent", c.userAgent)
	if body != nil {
		for key, values := range body.headers {
			for index, value := range values {
				if index == 0 {
					req.Header.Set(key, value)
				} else {
					req.Header.Add(key, value)
				}
			}
		}
	}
	if httpClient == nil {
		httpClient = defaultDirectHTTPClient()
	}
	start := time.Now()
	resp, err := httpClient.Do(req)
	result.DurationMS = time.Since(start).Milliseconds()
	if err != nil {
		if isTimeoutError(err) {
			result.Error = fmt.Sprintf("request timeout: %v", err)
		} else {
			result.Error = err.Error()
		}
		result.Advice = networkAdviceFor(mode, result.Host, result.IPs, err)
		return result
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	result.StatusCode = resp.StatusCode
	result.OK = resp.StatusCode < http.StatusInternalServerError
	if !result.OK {
		result.Error = fmt.Sprintf("upstream returned HTTP %d", resp.StatusCode)
		result.Advice = networkAdviceFor(mode, result.Host, result.IPs, nil)
	}
	return result
}

func networkTransportLabel(mode string) string {
	if mode == "proxy" {
		return "代理链路（按环境配置，未配置代理时会直连）"
	}
	return "硬直连（不读取系统或环境代理）"
}

func networkAdviceFor(mode, host string, ips []string, err error) string {
	if mode == "proxy" {
		if err != nil && isTimeoutError(err) {
			return "代理链路超时；检查代理配置是否可用，或临时切回全程直连验证。"
		}
		return "代理链路未成功；检查代理地址、端口和主机到代理的连通性。"
	}
	target := host
	if len(ips) > 0 {
		target = fmt.Sprintf("%s（%s）", host, strings.Join(ips, ", "))
	}
	if err != nil && isTimeoutError(err) {
		return fmt.Sprintf("当前是硬直连；到 %s 超时，请检查出站、防火墙、DNS 或运营商线路。", target)
	}
	return fmt.Sprintf("当前是硬直连；如果 %s 不可达，请优先检查网络出口。", target)
}

func lookupHostIPs(ctx context.Context, host string) ([]string, string) {
	if host == "" {
		return nil, ""
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(lookupCtx, host)
	if err != nil {
		return nil, err.Error()
	}
	ips := make([]string, 0, len(addrs))
	seen := make(map[string]struct{}, len(addrs))
	for _, addr := range addrs {
		ip := addr.IP.String()
		if _, ok := seen[ip]; ok {
			continue
		}
		seen[ip] = struct{}{}
		ips = append(ips, ip)
	}
	return ips, ""
}

func (c *Client) qrHTTPClient(proxyMode string) *http.Client {
	switch NormalizeProxyMode(proxyMode) {
	case ProxyModeQRCodeOnly, ProxyModeAll:
		return c.proxyHTTPClient
	default:
		return c.httpClient
	}
}

func (c *Client) loginHTTPClientFor(proxyMode string) *http.Client {
	if NormalizeProxyMode(proxyMode) == ProxyModeAll {
		return c.proxyHTTPClient
	}
	return c.loginHTTPClient
}
