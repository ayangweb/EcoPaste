package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
)

func writeTestImage(t *testing.T) (string, []byte) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "image.png")
	if err := os.WriteFile(path, buffer.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, buffer.Bytes()
}

func TestRenderStringPlaceholders(t *testing.T) {
	vars := map[string]string{"apiKey": "secret", "language": "zh-Hans"}
	if got, err := renderString("https://example.com/ocr?key={{apiKey}}", vars); err != nil || got != "https://example.com/ocr?key=secret" {
		t.Fatalf("render = %q err=%v", got, err)
	}
	if got, err := renderString("{{language}}", vars); err != nil || got != "zh-Hans" {
		t.Fatalf("exact = %q err=%v", got, err)
	}
	if _, err := renderString("{{unknown}}", vars); err == nil {
		t.Fatal("unknown placeholder should fail")
	}
	if _, err := renderString("prefix {{unknown}}", vars); err == nil {
		t.Fatal("inline unknown placeholder should fail")
	}
	if _, err := renderString("{{language}} {{unknown}}", vars); err == nil {
		t.Fatal("mixed unknown placeholder should fail")
	}
	if got, err := renderString("{{language}}:{{apiKey}}", vars); err != nil || got != "zh-Hans:secret" {
		t.Fatalf("mixed render = %q err=%v", got, err)
	}
	if got, err := renderString("key={{apiKey}}", map[string]string{"apiKey": "{{language}}", "language": "zh-Hans"}); err != nil || got != "key={{language}}" {
		t.Fatalf("replacement was rescanned: %q err=%v", got, err)
	}
	if got, err := renderString("prefix {{language", vars); err != nil || got != "prefix {{language" {
		t.Fatalf("unclosed placeholder = %q err=%v", got, err)
	}
}

func TestExtractPathNestedIndexesAndWildcard(t *testing.T) {
	var document any
	raw := `{"responses":[{"fullTextAnnotation":{"text":"hello"}}],"blocks":[{"text":"a"},{"text":"b"}],"error":{"message":""}}`
	if err := json.Unmarshal([]byte(raw), &document); err != nil {
		t.Fatal(err)
	}
	if value, ok := extractPath(document, "responses.0.fullTextAnnotation.text"); !ok || value != "hello" {
		t.Fatalf("nested extract = %q ok=%v", value, ok)
	}
	if value, ok := extractPath(document, "blocks.*.text"); !ok || value != "a\nb" {
		t.Fatalf("wildcard extract = %q ok=%v", value, ok)
	}
	if _, ok := extractPath(document, "missing.path"); ok {
		t.Fatal("missing path should not resolve")
	}
	if value, ok := extractPath(document, "error.message"); ok || value != "" {
		t.Fatalf("empty error path = %q ok=%v", value, ok)
	}
}

func TestRemoteJSONRequestWithHeadersQueryAndNestedResponse(t *testing.T) {
	imagePath, imageBytes := writeTestImage(t)
	var gotSecret, gotQuery, gotAuth, gotLang string
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		gotSecret = request.URL.Query().Get("key")
		gotQuery = request.URL.Query().Get("lang")
		gotAuth = request.Header.Get("X-Api-Key")
		body, _ := io.ReadAll(request.Body)
		if request.Header.Get("Content-Type") != "application/json" {
			t.Errorf("content-type = %q", request.Header.Get("Content-Type"))
		}
		if err := json.Unmarshal(body, &gotBody); err != nil {
			t.Errorf("body json: %v", err)
		}
		gotLang, _ = gotBody["language"].(string)
		_, _ = writer.Write([]byte(`{"result":{"items":[{"text":"first"},{"text":"second"}]}}`))
	}))
	defer server.Close()

	cfg := defaultConfig()
	cfg.Provider = "remote"
	cfg.Endpoint = server.URL + "/ocr?key={{apiKey}}"
	cfg.Headers = `{"X-Api-Key":"{{apiKey}}","Content-Type":"application/json"}`
	cfg.Query = `{"lang":"{{language}}"}`
	cfg.BodyTemplate = `{"image":"{{imageBase64}}","mime":"{{imageMIME}}","language":"{{language}}"}`
	cfg.ResponseTextPath = "result.items.*.text"
	cfg.APIKey = "top-secret"
	cfg.Timeout = defaultConfig().Timeout

	text, err := recognizeRemote(context.Background(), cfg, imagePath, []string{"zh-Hans", "en-US"})
	if err != nil {
		t.Fatalf("recognizeRemote: %v", err)
	}
	if text != "first\nsecond" {
		t.Fatalf("text = %q", text)
	}
	if gotSecret != "top-secret" || gotAuth != "top-secret" {
		t.Fatalf("auth placeholders: query=%q header=%q", gotSecret, gotAuth)
	}
	if gotQuery != "zh-Hans" || gotLang != "zh-Hans" {
		t.Fatalf("language placeholders: query=%q body=%q", gotQuery, gotLang)
	}
	encoded, _ := gotBody["image"].(string)
	if encoded != base64.StdEncoding.EncodeToString(imageBytes) {
		t.Fatalf("image base64 mismatch")
	}
	if gotBody["mime"] != "image/png" {
		t.Fatalf("mime = %v", gotBody["mime"])
	}
}

func TestRemoteFormAndMultipartBodies(t *testing.T) {
	imagePath, _ := writeTestImage(t)
	var formImage, multipartImage string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/form":
			if contentType := request.Header.Get("Content-Type"); contentType != "application/x-www-form-urlencoded" {
				t.Errorf("form content-type = %q", contentType)
			}
			if err := request.ParseForm(); err != nil {
				t.Errorf("parse form: %v", err)
			}
			formImage = request.PostForm.Get("image")
			_, _ = writer.Write([]byte(`{"text":"form-text"}`))
		case "/multipart":
			mediaType, params, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
			if err != nil || mediaType != "multipart/form-data" {
				t.Errorf("multipart content-type = %q err=%v", request.Header.Get("Content-Type"), err)
			}
			reader := multipart.NewReader(request.Body, params["boundary"])
			for {
				part, err := reader.NextPart()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Errorf("next part: %v", err)
					break
				}
				if part.FormName() == "base64Image" {
					data, _ := io.ReadAll(part)
					multipartImage = string(data)
				}
			}
			_, _ = writer.Write([]byte(`{"text":"multipart-text"}`))
		}
	}))
	defer server.Close()

	cfg := defaultConfig()
	cfg.Endpoint = server.URL + "/form"
	cfg.BodyFormat = "form"
	cfg.BodyTemplate = `{"image":"{{imageBase64}}","key":"{{apiKey}}"}`
	cfg.ResponseTextPath = "text"
	cfg.APIKey = "a+b&c=d"
	text, err := recognizeRemote(context.Background(), cfg, imagePath, nil)
	if err != nil || text != "form-text" {
		t.Fatalf("form = %q err=%v", text, err)
	}
	if formImage == "" || strings.Contains(formImage, " ") {
		t.Fatalf("form image was not url-encoded base64: %q", formImage[:min(20, len(formImage))])
	}

	cfg.Endpoint = server.URL + "/multipart"
	cfg.Endpoint = server.URL + "/multipart"
	cfg.BodyFormat = "multipart"
	cfg.BodyTemplate = `{"apikey":"{{apiKey}}","base64Image":"data:{{imageMIME}};base64,{{imageBase64}}"}`
	text, err = recognizeRemote(context.Background(), cfg, imagePath, nil)
	if err != nil || text != "multipart-text" {
		t.Fatalf("multipart = %q err=%v", text, err)
	}
	if !strings.HasPrefix(multipartImage, "data:image/png;base64,") {
		t.Fatalf("multipart image prefix = %q", multipartImage[:min(30, len(multipartImage))])
	}
}

func TestRemoteErrorsAndConfigurationValidation(t *testing.T) {
	imagePath, _ := writeTestImage(t)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/http-error":
			http.Error(writer, "bad gateway", http.StatusBadGateway)
		case "/payload-error":
			_, _ = writer.Write([]byte(`{"error":{"message":"quota exceeded"}}`))
		case "/not-json":
			_, _ = writer.Write([]byte(`<html>oops</html>`))
		case "/missing-path":
			_, _ = writer.Write([]byte(`{"result":{}}`))
		case "/redirect":
			http.Redirect(writer, request, "/elsewhere", http.StatusFound)
		}
	}))
	defer server.Close()

	base := defaultConfig()
	base.Endpoint = server.URL + "/http-error"
	base.ResponseTextPath = "text"
	if _, err := recognizeRemote(context.Background(), base, imagePath, nil); err == nil || !strings.Contains(err.Error(), "HTTP 502") {
		t.Fatalf("http error = %v", err)
	}

	cases := []struct {
		path     string
		errPath  string
		contains string
	}{
		{"/payload-error", "error.message", "quota exceeded"},
		{"/not-json", "", "不是有效 JSON"},
		{"/missing-path", "", "找不到文本路径"},
		{"/redirect", "", "HTTP 302"},
	}
	for _, tc := range cases {
		cfg := base
		cfg.Endpoint = server.URL + tc.path
		cfg.ResponseErrorPath = tc.errPath
		if _, err := recognizeRemote(context.Background(), cfg, imagePath, nil); err == nil || !strings.Contains(err.Error(), tc.contains) {
			t.Errorf("%s error = %v, want %q", tc.path, err, tc.contains)
		}
	}

	noEndpoint := defaultConfig()
	noEndpoint.ResponseTextPath = "text"
	if _, err := recognizeRemote(context.Background(), noEndpoint, imagePath, nil); err == nil || !strings.Contains(err.Error(), "endpoint") {
		t.Fatalf("missing endpoint error = %v", err)
	}
	noPath := defaultConfig()
	noPath.Endpoint = server.URL
	if _, err := recognizeRemote(context.Background(), noPath, imagePath, nil); err == nil || !strings.Contains(err.Error(), "responseTextPath") {
		t.Fatalf("missing response path error = %v", err)
	}
	badScheme := defaultConfig()
	badScheme.Endpoint = "ftp://example.com/ocr"
	badScheme.ResponseTextPath = "text"
	if _, err := recognizeRemote(context.Background(), badScheme, imagePath, nil); err == nil || !strings.Contains(err.Error(), "http") {
		t.Fatalf("bad scheme error = %v", err)
	}
	if _, err := recognizeRemote(context.Background(), base, filepath.Join(t.TempDir(), "missing.png"), nil); err == nil {
		t.Fatal("missing image should fail")
	}
}

func TestParseConfigDefaultsAndClamping(t *testing.T) {
	cfg := parseConfig(nil)
	if cfg.Provider != "auto" || cfg.Languages != "zh-Hans,en-US" || cfg.Method != "POST" || cfg.BodyFormat != "json" || cfg.Timeout != defaultConfig().Timeout {
		t.Fatalf("defaults = %+v", cfg)
	}
	cfg = parseConfig(map[string]any{
		"provider": "weird", "method": "delete", "bodyFormat": "xml",
		"timeoutSec": float64(1), "languages": "  ",
	})
	if cfg.Provider != "auto" || cfg.Method != "POST" || cfg.BodyFormat != "json" || cfg.Timeout.Seconds() != float64(minTimeoutSec) || cfg.Languages != defaultLanguages {
		t.Fatalf("fallbacks = %+v", cfg)
	}
	cfg = parseConfig(map[string]any{"provider": "remote", "method": "put", "bodyFormat": "multipart", "timeoutSec": float64(999), "languages": "en-US"})
	if cfg.Provider != "remote" || cfg.Method != "PUT" || cfg.BodyFormat != "multipart" || cfg.Timeout.Seconds() != float64(maxTimeoutSec) {
		t.Fatalf("overrides = %+v", cfg)
	}
}

func TestPluginRecognizeUsesNativeWhenAvailableAndValidatesPath(t *testing.T) {
	imagePath, _ := writeTestImage(t)
	plugin := newOCRPlugin()
	server := pluginapi.NewServer(pluginName, pluginVersion, pluginapi.Handlers{OCRRecognize: func(ctx context.Context, params pluginapi.OCRRecognizeParams) (pluginapi.OCRRecognizeResult, error) {
		return plugin.recognize(ctx, params.ImagePath, params.Languages)
	}})
	_ = server
	if _, err := plugin.initialize(context.Background(), pluginapi.InitializeParams{}); err != nil {
		t.Fatal(err)
	}
	result, err := plugin.recognize(context.Background(), imagePath, nil)
	if nativeAvailable() {
		if err != nil {
			t.Fatalf("recognize blank image: %v", err)
		}
		if strings.TrimSpace(result.Text) != "" {
			t.Fatalf("blank image text = %q", result.Text)
		}
		if result.Provider != "native" {
			t.Fatalf("provider = %q, want native", result.Provider)
		}
	} else if err == nil || !strings.Contains(err.Error(), "endpoint") {
		// Without native OCR, auto mode falls back to the remote provider and
		// reports the missing endpoint until the user configures one.
		t.Fatalf("recognize blank image without native OCR = %+v, %v; want endpoint error", result, err)
	}
	if _, err := plugin.recognize(context.Background(), "", nil); err == nil {
		t.Fatal("empty path should fail")
	}
	if _, err := plugin.recognize(context.Background(), t.TempDir(), nil); err == nil {
		t.Fatal("directory path should fail")
	}

	// Force remote mode without configuration to verify a clear error.
	plugin.onConfigChanged(map[string]any{"provider": "remote"})
	if _, err := plugin.recognize(context.Background(), imagePath, nil); err == nil || !strings.Contains(err.Error(), "endpoint") {
		t.Fatalf("remote without endpoint error = %v", err)
	}

	// Point remote mode at a local test server.
	remoteServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte(`{"text":"remote result"}`))
	}))
	defer remoteServer.Close()
	plugin.onConfigChanged(map[string]any{
		"provider": "remote", "endpoint": remoteServer.URL, "responseTextPath": "text",
		"headers": `{"Authorization":"Bearer {{apiKey}}"}`, "apiKey": "k",
	})
	remoteResult, err := plugin.recognize(context.Background(), imagePath, nil)
	if err != nil || remoteResult.Text != "remote result" || remoteResult.Provider != "remote" {
		t.Fatalf("remote result = %+v err=%v", remoteResult, err)
	}
}

func TestManifestDeclaresOCRContract(t *testing.T) {
	data, err := os.ReadFile("plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		ID           string            `json:"id"`
		Name         map[string]string `json:"name"`
		Version      string            `json:"version"`
		Capabilities []string          `json:"capabilities"`
		APIVersion   string            `json:"apiVersion"`
		Config       []struct {
			Key string `json:"key"`
		} `json:"config"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.ID != pluginID || manifest.Version != pluginVersion || manifest.Name["en-US"] != pluginName || manifest.APIVersion != pluginapi.ProtocolVersion {
		t.Fatalf("manifest = %+v", manifest)
	}
	found := false
	for _, capability := range manifest.Capabilities {
		if capability == pluginapi.CapabilityOCR {
			found = true
		}
	}
	if !found {
		t.Fatalf("capabilities = %v, missing ocr", manifest.Capabilities)
	}
	keys := map[string]bool{}
	for _, field := range manifest.Config {
		keys[field.Key] = true
	}
	for _, want := range []string{"provider", "languages", "endpoint", "method", "bodyFormat", "headers", "query", "bodyTemplate", "responseTextPath", "responseErrorPath", "apiKey", "timeoutSec"} {
		if !keys[want] {
			t.Errorf("config missing %q", want)
		}
	}
}
