package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	maxImageBytes      = 32 << 20
	maxResponseBytes   = 4 << 20
	maxTemplateBytes   = 64 << 10
	defaultJSONBody    = `{"imageBase64":"{{imageBase64}}","mimeType":"{{imageMIME}}","languages":"{{languages}}"}`
	maxErrorBodyLength = 400
)

var (
	placeholderPattern = regexp.MustCompile(`\{\{([^{}]*)\}\}`)
	remoteHTTPClient   = &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
)

// remoteRequest performs one generic HTTP OCR request configured by the user.
// The request shape is fully declarative: endpoint/query/headers/body template
// strings may contain {{imageBase64}}, {{imageDataURL}}, {{imageMIME}},
// {{imagePath}}, {{languages}}, {{language}} and {{apiKey}} placeholders.
func recognizeRemote(ctx context.Context, cfg ocrConfig, imagePath string, languages []string) (string, error) {
	if cfg.Endpoint == "" {
		return "", errors.New("第三方 OCR 服务地址（endpoint）未配置")
	}
	if cfg.ResponseTextPath == "" {
		return "", errors.New("第三方 OCR 响应文本路径（responseTextPath）未配置")
	}
	data, mimeType, err := readImageFile(imagePath)
	if err != nil {
		return "", err
	}
	languageText := strings.Join(languages, ",")
	firstLanguage := ""
	if len(languages) > 0 {
		firstLanguage = languages[0]
	}
	imageBase64 := base64.StdEncoding.EncodeToString(data)
	vars := map[string]string{
		"imageBase64":  imageBase64,
		"imageDataURL": "data:" + mimeType + ";base64," + imageBase64,
		"imageMIME":    mimeType,
		"imagePath":    imagePath,
		"languages":    languageText,
		"language":     firstLanguage,
		"apiKey":       cfg.APIKey,
	}

	endpoint, err := renderString(cfg.Endpoint, vars)
	if err != nil {
		return "", err
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("第三方 OCR 服务地址无效：%s", cfg.Endpoint)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", errors.New("第三方 OCR 服务地址仅支持 http 或 https")
	}
	if err := applyQuery(parsed, cfg.Query, vars); err != nil {
		return "", err
	}

	headers, err := renderObject(cfg.Headers, vars, "headers")
	if err != nil {
		return "", err
	}
	body, contentType, err := buildRequestBody(cfg, vars)
	if err != nil {
		return "", err
	}

	requestCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, cfg.Method, parsed.String(), bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("构造 OCR 请求失败：%w", err)
	}
	for key, value := range headers {
		if strings.EqualFold(key, "Content-Type") && cfg.BodyFormat == "multipart" {
			continue
		}
		request.Header.Set(key, value)
	}
	if request.Header.Get("Content-Type") == "" && contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	request.Header.Set("Accept", "application/json")

	response, err := remoteHTTPClient.Do(request)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return "", errors.New("第三方 OCR 请求超时")
		}
		return "", fmt.Errorf("第三方 OCR 请求失败：%w", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return "", fmt.Errorf("读取第三方 OCR 响应失败：%w", err)
	}
	if len(raw) > maxResponseBytes {
		return "", errors.New("第三方 OCR 响应超过 4 MiB 限制")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("第三方 OCR 服务返回 HTTP %d：%s", response.StatusCode, truncate(strings.TrimSpace(string(raw)), maxErrorBodyLength))
	}

	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return "", fmt.Errorf("第三方 OCR 响应不是有效 JSON：%w", err)
	}
	if cfg.ResponseErrorPath != "" {
		if value, ok := extractPath(decoded, cfg.ResponseErrorPath); ok {
			if message := strings.TrimSpace(value); message != "" {
				return "", fmt.Errorf("第三方 OCR 服务报错：%s", truncate(message, maxErrorBodyLength))
			}
		}
	}
	text, ok := extractPath(decoded, cfg.ResponseTextPath)
	if !ok {
		return "", fmt.Errorf("第三方 OCR 响应中找不到文本路径 %q", cfg.ResponseTextPath)
	}
	return text, nil
}

func readImageFile(path string) ([]byte, string, error) {
	if strings.TrimSpace(path) == "" {
		return nil, "", errors.New("图片路径不能为空")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, "", fmt.Errorf("无法读取图片：%w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, "", fmt.Errorf("无法读取图片：%w", err)
	}
	if info.IsDir() {
		return nil, "", errors.New("图片路径是目录")
	}
	if info.Size() > maxImageBytes {
		return nil, "", fmt.Errorf("图片超过 %d MiB 限制", maxImageBytes>>20)
	}
	data, err := io.ReadAll(io.LimitReader(file, maxImageBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("无法读取图片：%w", err)
	}
	if len(data) > maxImageBytes {
		return nil, "", fmt.Errorf("图片超过 %d MiB 限制", maxImageBytes>>20)
	}
	if len(data) == 0 {
		return nil, "", errors.New("图片内容为空")
	}
	mimeType := http.DetectContentType(data)
	switch filepath.Ext(strings.ToLower(path)) {
	case ".png":
		if strings.HasPrefix(mimeType, "image/") {
			mimeType = "image/png"
		}
	}
	return data, mimeType, nil
}

func applyQuery(parsed *url.URL, template string, vars map[string]string) error {
	if strings.TrimSpace(template) == "" {
		return nil
	}
	values, err := renderObject(template, vars, "query")
	if err != nil {
		return err
	}
	query := parsed.Query()
	for key, value := range values {
		query.Set(key, value)
	}
	parsed.RawQuery = query.Encode()
	return nil
}

// renderObject parses a JSON object template and substitutes placeholders in
// every string value. Scalar values are converted to strings.
func renderObject(template string, vars map[string]string, field string) (map[string]string, error) {
	trimmed := strings.TrimSpace(template)
	if trimmed == "" {
		return map[string]string{}, nil
	}
	var parsed any
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
		return nil, fmt.Errorf("%s 必须是 JSON 对象：%v", field, err)
	}
	object, ok := parsed.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s 必须是 JSON 对象", field)
	}
	rendered, err := renderValue(object, vars)
	if err != nil {
		return nil, fmt.Errorf("%s 模板错误：%v", field, err)
	}
	result := make(map[string]string, len(object))
	for key, value := range rendered.(map[string]any) {
		text, err := scalarString(value)
		if err != nil {
			return nil, fmt.Errorf("%s.%s：%v", field, key, err)
		}
		result[key] = text
	}
	return result, nil
}

func buildRequestBody(cfg ocrConfig, vars map[string]string) ([]byte, string, error) {
	template := strings.TrimSpace(cfg.BodyTemplate)
	if template == "" && cfg.BodyFormat == "json" {
		template = defaultJSONBody
	}
	if len(template) > maxTemplateBytes {
		return nil, "", errors.New("请求体模板过长")
	}
	if template == "" {
		return nil, "", errors.New("请求体模板（bodyTemplate）未配置")
	}
	var parsed any
	if err := json.Unmarshal([]byte(template), &parsed); err != nil {
		return nil, "", fmt.Errorf("请求体模板必须是有效 JSON：%v", err)
	}
	object, ok := parsed.(map[string]any)
	if !ok {
		return nil, "", errors.New("请求体模板顶层必须是 JSON 对象")
	}
	rendered, err := renderValue(object, vars)
	if err != nil {
		return nil, "", fmt.Errorf("请求体模板错误：%v", err)
	}
	fields := rendered.(map[string]any)

	switch cfg.BodyFormat {
	case "form":
		values := url.Values{}
		for key, value := range fields {
			text, err := scalarString(value)
			if err != nil {
				return nil, "", fmt.Errorf("请求体字段 %s：%v", key, err)
			}
			values.Set(key, text)
		}
		return []byte(values.Encode()), "application/x-www-form-urlencoded", nil
	case "multipart":
		var buffer bytes.Buffer
		writer := multipart.NewWriter(&buffer)
		for key, value := range fields {
			text, err := scalarString(value)
			if err != nil {
				return nil, "", fmt.Errorf("请求体字段 %s：%v", key, err)
			}
			if err := writer.WriteField(key, text); err != nil {
				return nil, "", fmt.Errorf("构造 multipart 请求失败：%w", err)
			}
		}
		if err := writer.Close(); err != nil {
			return nil, "", fmt.Errorf("构造 multipart 请求失败：%w", err)
		}
		return buffer.Bytes(), writer.FormDataContentType(), nil
	default:
		body, err := json.Marshal(fields)
		if err != nil {
			return nil, "", fmt.Errorf("编码 JSON 请求失败：%w", err)
		}
		return body, "application/json", nil
	}
}

func renderValue(value any, vars map[string]string) (any, error) {
	switch typed := value.(type) {
	case string:
		return renderString(typed, vars)
	case []any:
		result := make([]any, len(typed))
		for index, item := range typed {
			rendered, err := renderValue(item, vars)
			if err != nil {
				return nil, err
			}
			result[index] = rendered
		}
		return result, nil
	case map[string]any:
		result := make(map[string]any, len(typed))
		for key, item := range typed {
			rendered, err := renderValue(item, vars)
			if err != nil {
				return nil, err
			}
			result[key] = rendered
		}
		return result, nil
	default:
		return value, nil
	}
}

func renderString(template string, vars map[string]string) (string, error) {
	trimmed := strings.TrimSpace(template)
	matches := placeholderPattern.FindAllStringSubmatchIndex(trimmed, -1)
	if len(matches) == 1 && matches[0][0] == 0 && matches[0][1] == len(trimmed) {
		name := strings.TrimSpace(trimmed[matches[0][2]:matches[0][3]])
		if value, ok := vars[name]; ok {
			return value, nil
		}
		return "", fmt.Errorf("未知占位符 {{%s}}", name)
	}
	var renderErr error
	result := placeholderPattern.ReplaceAllStringFunc(template, func(match string) string {
		if renderErr != nil {
			return match
		}
		name := strings.TrimSpace(match[2 : len(match)-2])
		value, ok := vars[name]
		if !ok {
			renderErr = fmt.Errorf("未知占位符 {{%s}}", name)
			return match
		}
		return value
	})
	if renderErr != nil {
		return "", renderErr
	}
	return result, nil
}

func scalarString(value any) (string, error) {
	switch typed := value.(type) {
	case string:
		return typed, nil
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64), nil
	case bool:
		return strconv.FormatBool(typed), nil
	case nil:
		return "", nil
	default:
		return "", errors.New("仅支持字符串、数字或布尔值")
	}
}

// extractPath resolves a dot-separated path into a decoded JSON document.
// Numeric segments index arrays and "*" maps the remaining path over all
// array elements, joining their text with newlines.
func extractPath(document any, path string) (string, bool) {
	segments := strings.Split(path, ".")
	values := extractSegments([]any{document}, segments)
	if len(values) == 0 {
		return "", false
	}
	cleaned := make([]string, 0, len(values))
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			cleaned = append(cleaned, value)
		}
	}
	if len(cleaned) == 0 {
		return "", false
	}
	return strings.Join(cleaned, "\n"), true
}

func extractSegments(current []any, segments []string) []string {
	if len(segments) == 0 {
		result := make([]string, 0, len(current))
		for _, value := range current {
			switch typed := value.(type) {
			case string:
				result = append(result, typed)
			case float64:
				result = append(result, strconv.FormatFloat(typed, 'f', -1, 64))
			case bool:
				result = append(result, strconv.FormatBool(typed))
			case []any:
				for _, item := range typed {
					if text, ok := item.(string); ok {
						result = append(result, text)
					}
				}
			}
		}
		return result
	}
	head, tail := segments[0], segments[1:]
	var result []string
	for _, node := range current {
		switch typed := node.(type) {
		case map[string]any:
			if child, ok := typed[head]; ok {
				result = append(result, extractSegments([]any{child}, tail)...)
			}
		case []any:
			if head == "*" {
				result = append(result, extractSegments(typed, tail)...)
				continue
			}
			index, err := strconv.Atoi(head)
			if err != nil || index < 0 || index >= len(typed) {
				continue
			}
			result = append(result, extractSegments([]any{typed[index]}, tail)...)
		}
	}
	return result
}

func truncate(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}
