//go:build embed

package web

import (
	"context"
	"encoding/xml"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestPublicSEOHTTP(t *testing.T) {
	const origin = "https://gateway.example.test"
	const manifest = `{
   "routes":["/","/home","/docs","/model-plaza","/login","/setup","/key-usage","/tickets/:id(\\d+)?","/teams/invite/:token","/agent-setup/:agent?","/legal/:documentId"],
   "home":{"title":"{site}｜AI API 聚合平台","heading":"一个入口，接入多种 AI 模型","description":"在{site}查看模型","intro":"{site}支持多种模型"},
   "plaza":{"title":"AI 模型目录与价格","heading":"AI 模型目录与价格","intro":"完整公开目录"},
   "families":[{"id":"gpt-image","name":"GPT Image","pattern":"^gpt-image-","flags":"i","guide":"image-generation"},{"id":"gpt","name":"GPT / Codex","pattern":"^gpt-","flags":"i","guide":"codex"},{"id":"other","name":"其他模型","pattern":".+","guide":"quick-start"}],
   "defaultDoc":"quick-start",
   "docs":[{"id":"quick-start","title":"开始使用","heading":"开始使用","description":"配置你的密钥"},{"id":"codex","title":"Codex API 接入指南","heading":"接入 Codex","description":"使用 https://example.invalid/v1","sections":[{"id":"settings","title":"配置","paragraphs":["端点 https://example.invalid/v1"],"example":"curl https://example.invalid/v1/models"}]}]
 }`
	const base = `<html lang="zh-CN"><head><title>默认</title></head><body><div id="app" class="isolate"></div></body></html>`
	files := fstest.MapFS{
		"index.html":                {Data: []byte(base)},
		"public-seo.json":           {Data: []byte(manifest)},
		"assets/client-X6L2KS92.js": {Data: []byte("window.ready=true")},
	}
	settings := map[string]any{"site_name": "A < B", "model_plaza_enabled": true, "api_base_url": "https://api.example.test/v1"}
	provider := &mockSettingsProvider{settings: settings}
	server := &FrontendServer{distFS: files, fileServer: http.FileServer(http.FS(files)), baseHTML: []byte(base), cache: NewHTMLCache(), settings: provider}
	routes, err := readVueRoutes(files)
	require.NoError(t, err)
	server.routes = routes
	var ids = []string{"gpt-6.2-sol", "gpt-image-2.6", "gpt-6.2-sol", "Unknown/V2"}
	var modelErr error
	calls := 0
	require.NoError(t, server.ConfigurePublicSEO(origin, func(context.Context) ([]string, error) { calls++; return ids, modelErr }))
	router := gin.New()
	router.Use(server.Middleware())
	router.GET("/api/v1/untouched", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	router.GET("/download/:name", func(c *gin.Context) { c.String(http.StatusOK, c.Param("name")) })
	request := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, origin+path, nil))
		return w
	}
	home := request("/?utm_source=example")
	require.Equal(t, http.StatusOK, home.Code)
	require.Contains(t, home.Body.String(), `<link rel="canonical" href="https://gateway.example.test/">`)
	require.Contains(t, home.Body.String(), "A &lt; B")
	require.Contains(t, home.Body.String(), "一个入口，接入多种 AI 模型")
	require.Equal(t, 0, calls)
	alias := request("/home?ref=partner")
	require.Equal(t, http.StatusMovedPermanently, alias.Code)
	require.Equal(t, "/?ref=partner", alias.Header().Get("Location"))
	robots := request("/robots.txt")
	require.Equal(t, http.StatusOK, robots.Code)
	require.Contains(t, robots.Header().Get("Content-Type"), "text/plain")
	require.Contains(t, robots.Body.String(), "Sitemap: "+origin+"/sitemap.xml")
	sitemap := request("/sitemap.xml")
	require.Equal(t, http.StatusOK, sitemap.Code)
	require.Contains(t, sitemap.Header().Get("Content-Type"), "application/xml")
	var parsed struct {
		XMLName   xml.Name `xml:"urlset"`
		Locations []string `xml:"url>loc"`
	}
	require.NoError(t, xml.Unmarshal(sitemap.Body.Bytes(), &parsed))
	require.Equal(t, "http://www.sitemaps.org/schemas/sitemap/0.9", parsed.XMLName.Space)
	require.Contains(t, parsed.Locations, origin+"/model-plaza?family=gpt-image")
	require.NotContains(t, parsed.Locations, origin+"/login")
	for _, path := range []string{"/legal/about", "/key-usage"} {
		resp := request(path)
		require.Equal(t, http.StatusOK, resp.Code, path)
		require.Contains(t, resp.Body.String(), `rel="canonical" href="`+origin+path+`"`, path)
		require.Contains(t, resp.Body.String(), `property="og:url" content="`+origin+path+`"`, path)
		require.Contains(t, parsed.Locations, origin+path)
	}
	doc := request("/docs?page=codex&utm_campaign=example")
	require.Equal(t, http.StatusOK, doc.Code)
	require.Contains(t, doc.Body.String(), "Codex API 接入指南")
	require.Contains(t, doc.Body.String(), `href="https://gateway.example.test/docs?page=codex"`)
	require.Contains(t, doc.Body.String(), `curl https://api.example.test/v1/models`)
	require.Contains(t, doc.Body.String(), "/model-plaza?family=gpt")
	require.NotContains(t, doc.Body.String(), "example.invalid")
	for _, tc := range []struct{ name, configured, want string }{
		{"same host", origin + "/v1", origin},
		{"split host", " https://API.example.test:443/service/v1/v1/ ", "https://api.example.test"},
		{"nondefault port", "http://[::1]:8080/v1", "http://[::1]:8080"},
		{"empty", "", origin},
		{"relative", "/gateway/v1", origin},
		{"invalid scheme", "ftp://api.example.test", origin},
		{"credentials", "https://user@api.example.test", origin},
		{"invalid port", "https://api.example.test:70000", origin},
	} {
		t.Run("document origin/"+tc.name, func(t *testing.T) {
			settings["api_base_url"] = tc.configured
			server.InvalidateCache()
			response := request("/docs?page=codex")
			require.Equal(t, http.StatusOK, response.Code)
			html := response.Body.String()
			require.Contains(t, html, `<link rel="canonical" href="`+origin+`/docs?page=codex">`)
			require.Contains(t, html, `<meta property="og:url" content="`+origin+`/docs?page=codex">`)
			require.Contains(t, html, `<meta name="description" content="使用 `+tc.want+`/v1">`)
			require.Contains(t, html, `<p>使用 `+tc.want+`/v1</p>`)
			require.Contains(t, html, `<p>端点 `+tc.want+`/v1</p>`)
			require.Contains(t, html, `<code>curl `+tc.want+`/v1/models</code>`)
			require.Contains(t, request("/sitemap.xml").Body.String(), `<loc>`+origin+`/docs?page=codex</loc>`)
		})
	}
	catalog := request("/model-plaza")
	require.Equal(t, http.StatusOK, catalog.Code)
	require.Equal(t, 1, strings.Count(catalog.Body.String(), "<code>gpt-6.2-sol</code>"))
	require.Contains(t, catalog.Body.String(), "<code>Unknown/V2</code>")
	family := request("/model-plaza?family=gpt-image")
	require.Equal(t, http.StatusOK, family.Code)
	require.Contains(t, family.Body.String(), "<code>gpt-image-2.6</code>")
	require.NotContains(t, family.Body.String(), "<code>gpt-6.2-sol</code>")
	for _, path := range []string{"/missing", "/tickets/nope", "/agent-setup/codex/extra", "/docs?page=missing", "/model-plaza?family=missing"} {
		response := request(path)
		require.Equal(t, http.StatusNotFound, response.Code, path)
		require.Equal(t, "noindex, nofollow", response.Header().Get("X-Robots-Tag"), path)
		require.Contains(t, response.Body.String(), `<meta name="robots" content="noindex, nofollow" />`, path)
		assertNoStoreHTMLHeaders(t, response.Header())
	}
	for _, path := range []string{"/tickets/42", "/tickets", "/teams/invite/abc%2Fdef", "/agent-setup/codex", "/setup/"} {
		require.Equal(t, http.StatusOK, request(path).Code, path)
	}
	head := httptest.NewRecorder()
	router.ServeHTTP(head, httptest.NewRequest(http.MethodHead, origin+"/missing", nil))
	require.Equal(t, http.StatusNotFound, head.Code)
	require.Empty(t, head.Body.Bytes())
	require.Contains(t, head.Header().Get("X-Robots-Tag"), "noindex")
	asset := request("/assets/client-X6L2KS92.js")
	require.Equal(t, http.StatusOK, asset.Code)
	require.Equal(t, "window.ready=true", asset.Body.String())
	require.Contains(t, asset.Header().Get("Cache-Control"), "immutable")
	missingAsset := request("/assets/missing.js")
	require.Equal(t, http.StatusNotFound, missingAsset.Code)
	require.NotContains(t, missingAsset.Body.String(), "<html")
	require.Equal(t, "report", request("/download/report").Body.String())
	require.Equal(t, http.StatusNoContent, request("/api/v1/untouched").Code)
	require.Empty(t, request("/legal/privacy").Header().Get("X-Robots-Tag"))
	require.Equal(t, "noindex, nofollow", request("/login").Header().Get("X-Robots-Tag"))
	other := httptest.NewRecorder()
	router.ServeHTTP(other, httptest.NewRequest(http.MethodGet, "https://tenant.example.test/", nil))
	require.NotContains(t, other.Body.String(), "public-seo-preview")
	require.NotContains(t, other.Body.String(), "gpt-6.2-sol")
	settings["model_plaza_require_auth"] = true
	server.InvalidateCache()
	before := calls
	private := request("/model-plaza")
	require.Equal(t, "noindex, nofollow", private.Header().Get("X-Robots-Tag"))
	require.NotContains(t, private.Body.String(), "gpt-6.2-sol")
	require.NotContains(t, request("/sitemap.xml").Body.String(), "/model-plaza")
	require.Equal(t, before, calls)
	settings["backend_mode_enabled"] = true
	server.InvalidateCache()
	backendDoc := request("/docs?page=codex")
	require.Equal(t, http.StatusOK, backendDoc.Code)
	require.Empty(t, backendDoc.Header().Get("X-Robots-Tag"))
	require.Contains(t, backendDoc.Body.String(), `<meta name="robots" content="index, follow" />`)
	require.Contains(t, request("/sitemap.xml").Body.String(), "<loc>"+origin+"/docs?page=codex</loc>")
	require.Contains(t, request("/robots.txt").Body.String(), "Allow: /docs\n")
	for _, path := range []string{"/", "/model-plaza", "/login", "/tickets"} {
		resp := request(path)
		require.Equal(t, http.StatusOK, resp.Code, path)
		require.Equal(t, "noindex, nofollow", resp.Header().Get("X-Robots-Tag"), path)
		require.Contains(t, resp.Body.String(), `<meta name="robots" content="noindex, nofollow" />`, path)
		require.NotContains(t, request("/sitemap.xml").Body.String(), "<loc>"+origin+path+"</loc>", path)
	}
	require.Contains(t, request("/robots.txt").Body.String(), "Disallow: /model-plaza\n")
	settings["backend_mode_enabled"] = false
	settings["model_plaza_require_auth"] = false
	server.InvalidateCache()
	modelErr = errors.New("catalog unavailable")
	require.Equal(t, http.StatusServiceUnavailable, request("/model-plaza").Code)
}
