//go:build embed

package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	htmlpkg "html"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"golang.org/x/sync/singleflight"
)

// PublicModelIDsProvider returns the anonymous main-site catalog. A nil list
// means Model Plaza is unavailable to anonymous visitors.
type PublicModelIDsProvider func(context.Context) ([]string, error)

type publicSEO struct {
	origin        string
	host          string
	manifest      seoManifest
	families      []seoFamily
	docs          map[string]seoDocument
	models        PublicModelIDsProvider
	modelRequests singleflight.Group
}

type seoManifest struct {
	Home, Plaza seoCopy
	Families    []struct{ ID, Name, Pattern, Flags, Guide string }
	DefaultDoc  string
	Docs        []seoDocument
}

type vueRoutes []*regexp.Regexp

func embeddedVueRoutes(dist fs.FS) vueRoutes {
	routes, err := readVueRoutes(dist)
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return routes
	}
	log.Printf("Invalid embedded Vue route manifest: %v", err)
	return vueRoutes{}
}

func readVueRoutes(dist fs.FS) (vueRoutes, error) {
	data, err := fs.ReadFile(dist, "public-seo.json")
	if err != nil {
		return nil, err
	}
	var manifest struct{ Routes []string }
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, err
	}
	if len(manifest.Routes) == 0 {
		return nil, fmt.Errorf("missing Vue routes in public-seo.json")
	}
	routes := make(vueRoutes, 0, len(manifest.Routes))
	for _, path := range manifest.Routes {
		route, err := compileVueRoute(path)
		if err != nil {
			return nil, err
		}
		routes = append(routes, route)
	}
	return routes, nil
}

type seoCopy struct{ Title, Heading, Description, Intro string }
type seoDocument struct {
	ID string
	seoCopy
	Sections []seoSection
}
type seoSection struct {
	ID, Title, Example string
	Paragraphs         []string
	Links              []struct{ Label, Page, Agent string }
}
type seoFamily struct {
	ID, Name, Guide string
	pattern         *regexp.Regexp
	Models          []string
}
type seoSettings struct {
	SiteName          string `json:"site_name"`
	APIBaseURL        string `json:"api_base_url"`
	BackendMode       bool   `json:"backend_mode_enabled"`
	ModelPlaza        bool   `json:"model_plaza_enabled"`
	PlazaRequiresAuth bool   `json:"model_plaza_require_auth"`
	CustomHome        string `json:"home_content"`
}
type seoPage struct {
	seoCopy
	Canonical, Site, Family, ModelGuide, Robots string
	Sections                                    []seoSection
	Catalog                                     []seoFamily
	Links                                       []seoLink
}
type seoLink struct{ URL, Label string }

var seoRouteParameter = regexp.MustCompile(`^:([A-Za-z0-9_]+)(?:\((\\d\+)\))?(\?)?$`)

func compileVueRoute(route string) (*regexp.Regexp, error) {
	if route == "/" {
		return regexp.Compile("^/$")
	}
	var expr strings.Builder
	expr.WriteString("(?i)^")
	for _, part := range strings.Split(strings.TrimPrefix(route, "/"), "/") {
		if !strings.HasPrefix(part, ":") {
			expr.WriteString("/" + regexp.QuoteMeta(part))
			continue
		}
		m := seoRouteParameter.FindStringSubmatch(part)
		if m == nil {
			return nil, fmt.Errorf("unsupported Vue route %q", route)
		}
		pattern := "[^/]+"
		if m[2] != "" {
			pattern = "[0-9]+"
		}
		expr.WriteString("(?:/" + pattern + ")" + m[3])
	}
	expr.WriteString("/?$")
	return regexp.Compile(expr.String())
}

// ConfigurePublicSEO enables indexing enhancements for one explicitly configured origin.
func (s *FrontendServer) ConfigurePublicSEO(rawOrigin string, models PublicModelIDsProvider) error {
	if rawOrigin == "" {
		return nil
	}
	origin, err := url.Parse(rawOrigin)
	if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil ||
		origin.RawQuery != "" || origin.Fragment != "" || (origin.Path != "" && origin.Path != "/") {
		return fmt.Errorf("PUBLIC_SEO_ORIGIN must be an HTTPS origin")
	}
	data, err := fs.ReadFile(s.distFS, "public-seo.json")
	if err != nil {
		return err
	}
	seo := &publicSEO{origin: "https://" + origin.Host, host: origin.Host, models: models, docs: make(map[string]seoDocument)}
	if err := json.Unmarshal(data, &seo.manifest); err != nil {
		return err
	}
	for _, doc := range seo.manifest.Docs {
		seo.docs[doc.ID] = doc
	}
	if seo.docs[seo.manifest.DefaultDoc].ID == "" {
		return fmt.Errorf("invalid public SEO manifest")
	}
	for _, family := range seo.manifest.Families {
		pattern := family.Pattern
		if family.Flags == "i" {
			pattern = "(?i)" + pattern
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return err
		}
		seo.families = append(seo.families, seoFamily{ID: family.ID, Name: family.Name, Guide: family.Guide, pattern: re})
	}
	s.seo = seo
	return nil
}

func (s *FrontendServer) publicSEOFor(c *gin.Context) *publicSEO {
	if s.seo == nil || !strings.EqualFold(c.Request.Host, s.seo.host) {
		return nil
	}
	if _, subsite := activeSubsiteTenant(c.Request.Context()); subsite {
		return nil
	}
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		return nil
	}
	return s.seo
}

func (s *FrontendServer) seoSettings(c *gin.Context) (seoSettings, bool) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	var cfg seoSettings
	var encoded []byte
	tenantKey, version := htmlCacheTenantKey(ctx), s.settingsInjectionVersion()
	if cached := s.cache.GetForKeyAndVersion(tenantKey, version); cached != nil {
		encoded = cached.settingsJSON
	} else {
		settings, err := s.settings.GetPublicSettingsForInjection(ctx)
		if err != nil {
			return cfg, false
		}
		encoded, err = json.Marshal(settings)
		if err != nil {
			return cfg, false
		}
		s.cache.SetForKeyAndVersion(tenantKey, s.injectSettings(encoded), encoded, version)
	}
	if err := json.Unmarshal(encoded, &cfg); err != nil {
		return cfg, false
	}
	cfg.SiteName = strings.TrimSpace(cfg.SiteName)
	if cfg.SiteName == "" {
		cfg.SiteName = "AI API Gateway"
	}
	return cfg, true
}

func (routes vueRoutes) isKnown(path string) bool {
	if routes == nil {
		return true
	}
	for _, route := range routes {
		if route.MatchString(path) {
			return true
		}
	}
	return false
}

func docsAPIOrigin(baseURL, webOrigin string) string {
	origin, ok := ip.ExtractHTTPOrigin(baseURL)
	if !ok {
		return webOrigin
	}
	origin = strings.ToLower(origin)
	if strings.HasPrefix(origin, "https://") {
		return strings.TrimSuffix(origin, ":443")
	}
	return strings.TrimSuffix(origin, ":80")
}

func (seo *publicSEO) modelCatalog(ctx context.Context, familyID string) ([]seoFamily, error) {
	if seo.models == nil {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	result := seo.modelRequests.DoChan("anonymous", func() (any, error) {
		loadCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer stop()
		return seo.models(loadCtx)
	})
	var ids []string
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-result:
		if res.Err != nil {
			return nil, res.Err
		}
		ids, _ = res.Val.([]string)
	}
	if ids == nil {
		return nil, nil
	}
	families := slices.Clone(seo.families)
	ids = slices.Clone(ids)
	slices.Sort(ids)
	for _, id := range slices.Compact(ids) {
		if id == "" {
			continue
		}
		for i := range families {
			if families[i].pattern.MatchString(id) {
				families[i].Models = append(families[i].Models, id)
				break
			}
		}
	}
	return slices.DeleteFunc(families, func(f seoFamily) bool { return len(f.Models) == 0 || (familyID != "" && f.ID != familyID) }), nil
}

func (seo *publicSEO) pageLinks(plaza bool) []seoLink {
	links := []seoLink{{"/docs?page=codex", "Codex 接入"}, {"/docs?page=claude-code", "Claude Code 接入"}, {"/docs?page=gemini", "Gemini API 接入"}, {"/docs?page=deepseek", "DeepSeek API 接入"}, {"/docs?page=pricing", "模型价格怎么算"}}
	if plaza {
		links = append([]seoLink{{"/model-plaza", "查看全部模型与价格"}}, links...)
	}
	return links
}

func (seo *publicSEO) documentPage(r *http.Request) (seoDocument, string, bool) {
	id := r.URL.Query().Get("page")
	if id == "" {
		id = seo.manifest.DefaultDoc
	}
	doc, ok := seo.docs[id]
	path := "/docs"
	if id != seo.manifest.DefaultDoc {
		path += "?page=" + url.QueryEscape(id)
	}
	// The interactive agent guide has legitimate existing variants.
	if id == "agent-setup" {
		q := r.URL.Query()
		if mode := q.Get("device"); mode == "desktop" || mode == "mobile" {
			path += "&device=" + mode
		}
		if agent := q.Get("agent"); agent != "" && len(agent) <= 60 && strings.IndexFunc(agent, func(r rune) bool { return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-') }) < 0 {
			path += "&agent=" + agent
		}
	}
	return doc, path, ok
}

func (s *FrontendServer) servePublicCrawlFile(c *gin.Context, seo *publicSEO) {
	cfg, ok := s.seoSettings(c)
	middleware.AppendVaryHeader(c, "Host")
	middleware.AppendVaryHeader(c, "X-Forwarded-Proto")
	if !ok {
		applyHTMLNoCacheHeaders(c.Writer.Header())
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return
	}
	publicHome := !cfg.BackendMode
	publicPlaza := publicHome && cfg.ModelPlaza && !cfg.PlazaRequiresAuth
	c.Header("Cache-Control", "public, max-age=3600")
	if c.Request.URL.Path == "/robots.txt" {
		c.Data(http.StatusOK, "text/plain; charset=utf-8", buildRobotsTxt(seo.origin, false, publicHome, publicPlaza))
		c.Abort()
		return
	}
	seo.serveSitemap(c, publicHome, publicPlaza)
}

func (s *FrontendServer) servePublicSEO(c *gin.Context, seo *publicSEO) bool {
	path := strings.ToLower(strings.TrimSuffix(c.Request.URL.Path, "/"))
	if path == "/home" {
		middleware.AppendVaryHeader(c, "Host")
		c.Redirect(http.StatusMovedPermanently, (&url.URL{Path: "/", RawQuery: c.Request.URL.RawQuery}).String())
		c.Abort()
		return true
	}
	if path != "" && path != "/docs" && path != "/model-plaza" {
		return false
	}
	cfg, ok := s.seoSettings(c)
	if !ok {
		s.serveIndexHTMLPage(c, http.StatusServiceUnavailable, nil)
		return true
	}
	plaza := !cfg.BackendMode && cfg.ModelPlaza && !cfg.PlazaRequiresAuth
	page := seoPage{Site: cfg.SiteName, Links: seo.pageLinks(plaza)}
	switch path {
	case "":
		if cfg.BackendMode {
			c.Header("X-Robots-Tag", "noindex, nofollow")
			return false
		}
		if strings.TrimSpace(cfg.CustomHome) != "" {
			return false
		}
		page.seoCopy = seo.manifest.Home
		page.Title = strings.ReplaceAll(page.Title, "{site}", cfg.SiteName)
		page.Description = strings.ReplaceAll(page.Description, "{site}", cfg.SiteName)
		page.Intro = strings.ReplaceAll(page.Intro, "{site}", cfg.SiteName)
		page.Canonical = seo.origin + "/"
		if !plaza {
			page.Intro = cfg.SiteName + "是面向开发者的 AI API 聚合平台。选择适合客户端的 OpenAI、Anthropic 或 Gemini 协议，查看接入示例。"
		}
	case "/docs":
		doc, canonical, exists := seo.documentPage(c.Request)
		if !exists {
			c.Header("X-Robots-Tag", "noindex, nofollow")
			s.serveIndexHTMLPage(c, http.StatusNotFound, nil)
			return true
		}
		page.seoCopy = doc.seoCopy
		page.Title += " - " + cfg.SiteName
		if page.Intro == "" {
			page.Intro = page.Description
		}
		page.Canonical = seo.origin + canonical
		apiOrigin := docsAPIOrigin(cfg.APIBaseURL, seo.origin)
		page.Sections = slices.Clone(doc.Sections)
		for i := range page.Sections {
			section := &page.Sections[i]
			section.Paragraphs = slices.Clone(section.Paragraphs)
			for j, v := range section.Paragraphs {
				section.Paragraphs[j] = strings.ReplaceAll(v, "https://example.invalid", apiOrigin)
			}
			section.Example = strings.ReplaceAll(section.Example, "https://example.invalid", apiOrigin)
		}
		page.Intro = strings.ReplaceAll(page.Intro, "https://example.invalid", apiOrigin)
		page.Description = strings.ReplaceAll(page.Description, "https://example.invalid", apiOrigin)
		if plaza {
			switch doc.ID {
			case "codex":
				page.ModelGuide = "gpt"
			case "claude-code":
				page.ModelGuide = "claude"
			case "gemini":
				page.ModelGuide = "gemini"
			case "deepseek":
				page.ModelGuide = "deepseek"
			}
		}
	case "/model-plaza":
		if !plaza || c.Query("embedded") == "1" {
			c.Header("X-Robots-Tag", "noindex, nofollow")
			return false
		}
		family := c.Query("family")
		if family != "" && !slices.ContainsFunc(seo.families, func(item seoFamily) bool { return item.ID == family }) {
			c.Header("X-Robots-Tag", "noindex, nofollow")
			s.serveIndexHTMLPage(c, http.StatusNotFound, nil)
			return true
		}
		var err error
		page.Catalog, err = seo.modelCatalog(c.Request.Context(), family)
		if err != nil {
			s.serveIndexHTMLPage(c, http.StatusServiceUnavailable, nil)
			return true
		}
		if page.Catalog == nil {
			c.Header("X-Robots-Tag", "noindex, nofollow")
			return false
		}
		page.seoCopy = seo.manifest.Plaza
		page.Canonical = seo.origin + "/model-plaza"
		page.Title += " - " + cfg.SiteName
		page.Family = family
		if family != "" {
			if len(page.Catalog) == 0 {
				// A signed-in user may have a model in this family through a private group.
				c.Header("X-Robots-Tag", "noindex, nofollow")
				return false
			}
			page.Canonical += "?family=" + url.QueryEscape(family)
			page.Heading = page.Catalog[0].Name + " 模型目录与价格"
			page.Title = page.Heading + " - " + cfg.SiteName
			page.Description = "查看 " + page.Catalog[0].Name + " 的公开模型 ID、接入说明和计费方式。"
		}
	}
	s.serveIndexHTMLPage(c, http.StatusOK, &page)
	return true
}

func (seo *publicSEO) serveSitemap(c *gin.Context, home, plaza bool) {
	paths := make([]string, 0, len(seo.manifest.Docs)+len(seoLegalCatalog)+4)
	if home {
		paths = append(paths, "/")
	}
	for _, doc := range seo.manifest.Docs {
		if doc.ID == seo.manifest.DefaultDoc {
			paths = append(paths, "/docs")
			continue
		}
		paths = append(paths, "/docs?page="+url.QueryEscape(doc.ID))
	}
	if plaza {
		if families, err := seo.modelCatalog(c.Request.Context(), ""); err == nil && families != nil {
			paths = append(paths, "/model-plaza")
			for _, family := range families {
				paths = append(paths, "/model-plaza?family="+url.QueryEscape(family.ID))
			}
		}
	}
	paths = append(paths, "/key-usage")
	for _, legal := range seoLegalCatalog {
		paths = append(paths, "/legal/"+legal.ID)
	}

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, path := range paths {
		b.WriteString("  <url><loc>")
		b.WriteString(htmlpkg.EscapeString(seo.origin + path))
		b.WriteString("</loc></url>\n")
	}
	b.WriteString("</urlset>\n")
	c.Data(http.StatusOK, "application/xml; charset=utf-8", []byte(b.String()))
	c.Abort()
}

var publicSEOHead = template.Must(template.New("head").Parse(`<title>{{.Title}}</title>
<meta name="description" content="{{.Description}}">
<meta name="robots" content="{{.Robots}}" />
{{if .Canonical}}<link rel="canonical" href="{{.Canonical}}">
<meta property="og:type" content="website">
<meta property="og:site_name" content="{{.Site}}">
<meta property="og:title" content="{{.Title}}">
<meta property="og:description" content="{{.Description}}">
<meta property="og:url" content="{{.Canonical}}">{{end}}`))

var publicSEOBody = template.Must(template.New("page").Parse(`<main class="public-seo-preview mx-auto max-w-5xl space-y-6 px-5 py-8">
<h1 class="text-3xl font-semibold">{{.Heading}}</h1>
<p>{{.Intro}}</p>
<nav aria-label="接入指南" class="flex flex-wrap gap-4">{{range .Links}}<a href="{{.URL}}" class="underline">{{.Label}}</a>{{end}}</nav>
{{if .ModelGuide}}<p><a class="underline" href="/model-plaza?family={{.ModelGuide}}">查看本系列全部模型与价格</a></p>{{end}}
{{range .Sections}}<section id="{{.ID}}"><h2 class="text-xl font-semibold">{{.Title}}</h2>{{range .Paragraphs}}<p>{{.}}</p>{{end}}{{if .Example}}<pre class="overflow-x-auto"><code>{{.Example}}</code></pre>{{end}}{{range .Links}}<a class="underline" href="/docs?page={{.Page}}{{if .Agent}}&amp;agent={{.Agent}}{{end}}">{{.Label}}</a> {{end}}</section>{{end}}
{{range .Catalog}}<section><h2 class="text-xl font-semibold">{{.Name}}</h2><p><a class="underline" href="/docs?page={{.Guide}}">接入指南</a> · <a class="underline" href="/model-plaza{{if not $.Family}}?family={{.ID}}{{end}}">{{if $.Family}}全部模型{{else}}查看本系列与价格{{end}}</a></p><ul class="grid gap-1 sm:grid-cols-2">{{range .Models}}<li><code>{{.}}</code></li>{{end}}</ul></section>{{end}}
</main>`))

func renderPublicSEO(content []byte, page *seoPage) []byte {
	var head, body bytes.Buffer
	if publicSEOHead.Execute(&head, page) != nil || publicSEOBody.Execute(&body, page) != nil {
		return content
	}
	content = stripStaticMetaDescription(content)
	start := bytes.Index(content, []byte("<title>"))
	end := bytes.Index(content, []byte("</title>"))
	marker := []byte(`<div id="app" class="isolate">`)
	if start < 0 || end < start || !bytes.Contains(content, marker) {
		return content
	}
	out := make([]byte, 0, len(content)+head.Len()+body.Len())
	out = append(out, content[:start]...)
	out = append(out, head.Bytes()...)
	out = append(out, content[end+len("</title>"):]...)
	opening := append(slices.Clone(marker), body.Bytes()...)
	return bytes.Replace(out, marker, opening, 1)
}
