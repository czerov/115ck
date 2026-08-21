package oneonefivecookie

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func (c *Client) GetQRCodeToken(ctx context.Context, proxyMode string) (*QRTokenData, error) {
	endpoint := fmt.Sprintf("%s/api/1.0/%s/1.0/token/", c.qrCodeBaseURL, stableQRCodeTokenApp)
	var envelope APIEnvelope[QRTokenData]
	if err := c.doJSONWithClient(ctx, c.qrHTTPClient(proxyMode), http.MethodGet, endpoint, nil, &envelope); err != nil {
		return nil, annotateNetworkFailure(err, endpoint, networkModeName(proxyMode, true))
	}
	if err := checkEnvelope(envelope, endpoint); err != nil {
		return nil, err
	}
	return &envelope.Data, nil
}

func (c *Client) GetQRCodeImageDataURL(ctx context.Context, uid, proxyMode string) (string, error) {
	endpoint := fmt.Sprintf("%s/api/1.0/%s/1.0/qrcode?uid=%s", c.qrCodeBaseURL, stableQRCodeImageApp, url.QueryEscape(uid))
	body, contentType, err := c.doRawWithClient(ctx, c.qrHTTPClient(proxyMode), http.MethodGet, endpoint, nil)
	if err != nil {
		return "", annotateNetworkFailure(err, endpoint, networkModeName(proxyMode, true))
	}
	if contentType == "" {
		contentType = "image/png"
	}
	if idx := strings.Index(contentType, ";"); idx > 0 {
		contentType = strings.TrimSpace(contentType[:idx])
	}
	return fmt.Sprintf("data:%s;base64,%s", contentType, base64.StdEncoding.EncodeToString(body)), nil
}

func (c *Client) GetQRCodeStatus(ctx context.Context, uid string, issuedAt int64, sign, proxyMode string) (*QRStatusData, error) {
	query := url.Values{}
	query.Set("uid", uid)
	query.Set("time", strconv.FormatInt(issuedAt, 10))
	query.Set("sign", sign)
	query.Set("_", strconv.FormatInt(time.Now().Unix(), 10))
	endpoint := c.qrCodeBaseURL + "/get/status/?" + query.Encode()

	var envelope APIEnvelope[QRStatusData]
	if err := c.doJSONWithClient(ctx, c.qrHTTPClient(proxyMode), http.MethodGet, endpoint, nil, &envelope); err != nil {
		return nil, annotateNetworkFailure(err, endpoint, networkModeName(proxyMode, true))
	}
	if err := checkEnvelope(envelope, endpoint); err != nil {
		return nil, err
	}
	return &envelope.Data, nil
}

func (c *Client) GetLoginResult(ctx context.Context, app, uid, proxyMode string) (*LoginData, error) {
	spec := loginAppSpecFor(app)
	data, err := c.getLoginResult(ctx, c.passportBaseURL, spec, uid, proxyMode)
	if err == nil {
		return data, nil
	}

	fallbackData, fallbackErr := c.getLoginResult(ctx, c.qrCodeBaseURL, spec, uid, proxyMode)
	if fallbackErr == nil {
		return fallbackData, nil
	}
	return nil, fmt.Errorf("passportapi login result: %w; qrcodeapi fallback: %v", err, fallbackErr)
}

func (c *Client) getLoginResult(ctx context.Context, baseURL string, spec loginAppSpec, uid, proxyMode string) (*LoginData, error) {
	endpoint := fmt.Sprintf("%s/app/1.0/%s/1.0/login/qrcode/", baseURL, url.PathEscape(spec.App))
	form := url.Values{}
	form.Set("account", uid)
	form.Set("app", spec.App)

	headers := textproto.MIMEHeader{}
	headers.Set("Content-Type", "application/x-www-form-urlencoded")
	if spec.UserAgent != "" {
		headers.Set("User-Agent", spec.UserAgent)
	}
	var envelope APIEnvelope[LoginData]
	if err := c.doJSONWithClient(ctx, c.loginHTTPClientFor(proxyMode), http.MethodPost, endpoint, &requestBody{reader: strings.NewReader(form.Encode()), headers: headers}, &envelope); err != nil {
		return nil, annotateNetworkFailure(err, endpoint, networkModeName(proxyMode, false))
	}
	if err := checkEnvelope(envelope, endpoint); err != nil {
		return nil, err
	}
	return &envelope.Data, nil
}
