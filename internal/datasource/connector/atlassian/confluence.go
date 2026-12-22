package atlassian

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/datasource/connector/confluence"
)

const (
	confluenceAPIPrefix = "/wiki/rest/api"
	confluencePageLimit = 100
	maxSpacePages       = 50 // 5,000 pages per space cap
)

type confluenceSpace struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Name  string `json:"name"`
	Links struct {
		WebUI string `json:"webui"`
	} `json:"_links"`
}

type confluenceSpaceList struct {
	Results []confluenceSpace `json:"results"`
	Size    int               `json:"size"`
}

type confluenceContent struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Title   string `json:"title"`
	Status  string `json:"status"`
	Version struct {
		Number int    `json:"number"`
		When   string `json:"when"`
	} `json:"version"`
	Space struct {
		Key  string `json:"key"`
		Name string `json:"name"`
	} `json:"space"`
	Body struct {
		Storage struct {
			Value string `json:"value"`
		} `json:"storage"`
	} `json:"body"`
	Links struct {
		WebUI string `json:"webui"`
	} `json:"_links"`
}

type confluenceContentList struct {
	Results []confluenceContent `json:"results"`
	Size    int                 `json:"size"`
}

func (c *client) pingConfluence(ctx context.Context) error {
	var out struct {
		Results []map[string]interface{} `json:"results"`
	}
	return c.getJSON(ctx, confluenceAPIPrefix+"/space?limit=1", &out)
}

func (c *client) confluenceSpaces(ctx context.Context) ([]confluenceSpace, error) {
	var all []confluenceSpace
	for start := 0; start < maxSpacePages*confluencePageLimit; start += confluencePageLimit {
		endpoint := confluenceAPIPrefix + "/space?limit=" + fmt.Sprint(confluencePageLimit) + "&start=" + fmt.Sprint(start)
		var page confluenceSpaceList
		if err := c.getJSON(ctx, endpoint, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Results...)
		if len(page.Results) < confluencePageLimit {
			break
		}
	}
	return all, nil
}

func (c *client) confluenceSpacePages(ctx context.Context, spaceKey string) ([]confluenceContent, error) {
	var all []confluenceContent
	for start := 0; start < maxSpacePages*confluencePageLimit; start += confluencePageLimit {
		query := url.Values{}
		query.Set("spaceKey", spaceKey)
		query.Set("type", "page")
		query.Set("status", "current")
		query.Set("limit", fmt.Sprint(confluencePageLimit))
		query.Set("start", fmt.Sprint(start))
		query.Set("expand", "version,space")
		var page confluenceContentList
		if err := c.getJSON(ctx, confluenceAPIPrefix+"/content?"+query.Encode(), &page); err != nil {
			return nil, err
		}
		for _, item := range page.Results {
			if item.Type == "" || item.Type == "page" {
				all = append(all, item)
			}
		}
		if len(page.Results) < confluencePageLimit {
			break
		}
	}
	return all, nil
}

func (c *client) confluencePage(ctx context.Context, pageID string) (*confluenceContent, error) {
	endpoint := confluenceAPIPrefix + "/content/" + url.PathEscape(pageID) + "?expand=body.storage,version,space"
	var page confluenceContent
	if err := c.getJSON(ctx, endpoint, &page); err != nil {
		return nil, err
	}
	return &page, nil
}

func (c *client) confluencePageURL(content *confluenceContent) string {
	if content == nil || content.Links.WebUI == "" {
		return c.cfg.baseURL + "/wiki"
	}
	return absoluteLink(c.cfg.baseURL, content.Links.WebUI)
}

func absoluteLink(baseURL, webui string) string {
	if strings.HasPrefix(webui, "http://") || strings.HasPrefix(webui, "https://") {
		return webui
	}
	if !strings.HasPrefix(webui, "/") {
		webui = "/" + webui
	}
	return baseURL + webui
}

func (c *client) confluenceSpaceResource(space confluenceSpace) map[string]string {
	links := map[string]string{}
	if space.Links.WebUI != "" {
		links["url"] = absoluteLink(c.cfg.baseURL, space.Links.WebUI)
	}
	return links
}

func parseAtlassianTime(value string) time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.000-0700",
		"2006-01-02T15:04:05.000Z",
		"2006-01-02T15:04:05Z",
	} {
		if t, err := time.Parse(layout, value); err == nil {
			return t
		}
	}
	return time.Time{}
}

func (c *client) confluencePageMarkdown(content *confluenceContent) (string, error) {
	if content == nil {
		return "", nil
	}
	markdown, err := confluence.ConvertStorageHTML(content.Body.Storage.Value)
	if err != nil {
		return "", fmt.Errorf("convert Confluence page %s: %w", content.ID, err)
	}
	return strings.TrimSpace(markdown), nil
}
