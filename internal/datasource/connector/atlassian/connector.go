package atlassian

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tencent/WeKnora/internal/datasource"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
)

var (
	_ datasource.Connector          = (*Connector)(nil)
	_ datasource.StreamingConnector = (*Connector)(nil)
)

// Connector imports Confluence pages and Jira requirements and defects from an
// Atlassian Cloud site into a knowledge base.
type Connector struct {
	newClient func(config) (*client, error)
}

// NewConnector constructs an Atlassian connector.
func NewConnector() *Connector { return &Connector{newClient: newClient} }

// Type identifies the connector in data source configs.
func (*Connector) Type() string { return types.ConnectorTypeAtlassian }

func (c *Connector) configured(ds *types.DataSourceConfig) (*client, config, error) {
	cfg, err := parseConfig(ds)
	if err != nil {
		return nil, config{}, err
	}
	factory := c.newClient
	if factory == nil {
		factory = newClient
	}
	cli, err := factory(cfg)
	if err != nil {
		return nil, config{}, err
	}
	return cli, cfg, nil
}

// ValidateCredentials checks the site reachability and PAT access for each
// selected product. Confluence and Jira apply their own IP restriction
// policies, so one product's check is never a precondition for the other.
func (c *Connector) ValidateCredentials(ctx context.Context, ds *types.DataSourceConfig) error {
	cli, _, err := c.configured(ds)
	if err != nil {
		return err
	}
	return verifyAtlassianAccess(ctx, cli)
}

func verifyAtlassianAccess(ctx context.Context, cli *client) error {
	var failures []string
	if cli.cfg.confluenceEnabled() {
		if err := cli.pingConfluence(ctx); err != nil {
			failures = append(failures, fmt.Sprintf("confluence connection failed: %v", err))
		}
	}
	if cli.cfg.jiraEnabled() {
		if err := cli.pingJira(ctx); err != nil {
			failures = append(failures, fmt.Sprintf("jira connection failed: %v", err))
		}
	}
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, "; "))
	}
	return nil
}

// Validate checks the credentials and any selected resource IDs. An empty
// selection is tolerated while the integration is saved as a draft so the
// credential can be stored before resources are loaded; syncing without a
// selection fails explicitly in streamItems.
func (c *Connector) Validate(ctx context.Context, ds *types.DataSourceConfig) error {
	if ds == nil {
		return datasource.ErrInvalidConfig
	}
	for _, id := range ds.ResourceIDs {
		if _, err := parseResourceID(id); err != nil {
			return err
		}
	}
	return c.ValidateCredentials(ctx, ds)
}

// ListResources exposes a lazy Confluence Space → Page tree and Jira Project →
// Requirements / Defects selection.
func (c *Connector) ListResources(
	ctx context.Context, ds *types.DataSourceConfig, parentID string,
) ([]types.Resource, error) {
	cli, _, err := c.configured(ds)
	if err != nil {
		return nil, err
	}
	parentID = strings.TrimSpace(parentID)
	if parentID == "" {
		return listRootResources(ctx, cli)
	}
	switch {
	case strings.HasPrefix(parentID, confluenceSpacePrefix):
		if !cli.cfg.confluenceEnabled() {
			return []types.Resource{}, nil
		}
		return listConfluenceSpaceResources(ctx, cli, parentID)
	case strings.HasPrefix(parentID, jiraProjectPrefix):
		if !cli.cfg.jiraEnabled() {
			return []types.Resource{}, nil
		}
		return listJiraProjectResources(ctx, cli, parentID)
	case strings.HasPrefix(parentID, confluencePagePrefix):
		return []types.Resource{}, nil
	default:
		return nil, fmt.Errorf("%w: unknown Atlassian parent resource %q", datasource.ErrInvalidConfig, parentID)
	}
}

func listRootResources(ctx context.Context, cli *client) ([]types.Resource, error) {
	var out []types.Resource
	var spaceErr, projectErr error
	if cli.cfg.confluenceEnabled() {
		var spaces []confluenceSpace
		spaces, spaceErr = cli.confluenceSpaces(ctx)
		if spaceErr != nil {
			logger.Warnf(ctx, "[Atlassian] list Confluence spaces failed: %v", spaceErr)
		} else {
			for _, s := range spaces {
				if s.Key == "" {
					continue
				}
				resourceURL := ""
				if s.Links.WebUI != "" {
					resourceURL = absoluteLink(cli.cfg.baseURL, s.Links.WebUI)
				}
				out = append(out, types.Resource{
					ExternalID:  confluenceSpacePrefix + s.Key,
					Name:        s.Name,
					Type:        "confluence_space",
					URL:         resourceURL,
					HasChildren: true,
					Metadata:    map[string]interface{}{"space_key": s.Key, "space_id": s.ID},
				})
			}
		}
	}
	if cli.cfg.jiraEnabled() {
		var projects []jiraProject
		projects, projectErr = cli.jiraProjectsInScope(ctx, cli.cfg.jql)
		if projectErr != nil {
			logger.Warnf(ctx, "[Atlassian] list Jira projects failed: %v", projectErr)
		} else {
			for _, p := range projects {
				if p.Key == "" {
					continue
				}
				out = append(out, types.Resource{
					ExternalID:  jiraProjectPrefix + p.Key,
					Name:        p.Name,
					Type:        "jira_project",
					Description: p.Key,
					URL:         cli.cfg.baseURL + "/browse/" + p.Key,
					HasChildren: true,
					Metadata:    map[string]interface{}{"project_key": p.Key, "project_id": p.ID},
				})
			}
		}
	}
	if spaceErr != nil && projectErr != nil {
		return nil, fmt.Errorf("list Atlassian resources: confluence: %v; jira: %v", spaceErr, projectErr)
	}
	return out, nil
}

func listConfluenceSpaceResources(
	ctx context.Context, cli *client, parentID string,
) ([]types.Resource, error) {
	spaceKey := strings.TrimSpace(strings.TrimPrefix(parentID, confluenceSpacePrefix))
	if spaceKey == "" {
		return nil, fmt.Errorf("%w: missing Confluence space key", datasource.ErrInvalidConfig)
	}
	pages, err := cli.confluenceSpacePages(ctx, spaceKey)
	if err != nil {
		return nil, fmt.Errorf("list Confluence pages in space %s: %w", spaceKey, err)
	}
	out := make([]types.Resource, 0, len(pages))
	for _, p := range pages {
		if p.ID == "" {
			continue
		}
		out = append(out, types.Resource{
			ExternalID: pageResourceID(spaceKey, p.ID),
			ParentID:   parentID,
			Name:       p.Title,
			Type:       "confluence_page",
			URL:        cli.confluencePageURL(&p),
			ModifiedAt: parseAtlassianTime(p.Version.When),
			Metadata: map[string]interface{}{
				"space_key": spaceKey,
				"page_id":   p.ID,
			},
		})
	}
	return out, nil
}

func listJiraProjectResources(
	ctx context.Context, cli *client, parentID string,
) ([]types.Resource, error) {
	projectKey := strings.TrimSpace(strings.TrimPrefix(parentID, jiraProjectPrefix))
	if projectKey == "" || strings.Contains(projectKey, ":") {
		return nil, fmt.Errorf("%w: invalid Jira project resource %q", datasource.ErrInvalidConfig, parentID)
	}
	return []types.Resource{
		{
			ExternalID:  parentID + jiraRequirementsTail,
			ParentID:    parentID,
			Name:        "Requirements (Epic / Story)",
			Description: "Epic and Story issues in this project",
			Type:        "jira_requirements",
			URL:         cli.cfg.baseURL + "/browse/" + projectKey,
			Metadata:    map[string]interface{}{"project_key": projectKey, "category": "requirements"},
		},
		{
			ExternalID:  parentID + jiraDefectsTail,
			ParentID:    parentID,
			Name:        "Defects (Bug)",
			Description: "Bug and Defect issues in this project",
			Type:        "jira_defects",
			URL:         cli.cfg.baseURL + "/browse/" + projectKey,
			Metadata:    map[string]interface{}{"project_key": projectKey, "category": "defects"},
		},
	}, nil
}

// ResolveResourceAncestors reveals each selected page's Confluence space and
// each selected Jira requirement/defect group's project in a lazy picker.
func (c *Connector) ResolveResourceAncestors(
	_ context.Context, _ *types.DataSourceConfig, resourceIDs []string,
) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, id := range resourceIDs {
		ref, err := parseResourceID(id)
		if err != nil {
			continue
		}
		switch ref.kind {
		case resourceConfluencePage:
			add(confluenceSpacePrefix + ref.spaceKey)
		case resourceJiraRequirements, resourceJiraDefects:
			add(jiraProjectPrefix + ref.projectKey)
		}
	}
	return out, nil
}

// FetchAll performs a full sync of the selected resources.
func (c *Connector) FetchAll(
	ctx context.Context, ds *types.DataSourceConfig, resourceIDs []string,
) ([]types.FetchedItem, error) {
	if ds == nil {
		return nil, datasource.ErrInvalidConfig
	}
	selected := *ds
	selected.ResourceIDs = resourceIDs
	var items []types.FetchedItem
	_, err := c.streamItems(ctx, &selected, func(item types.FetchedItem) error {
		items = append(items, item)
		return nil
	}, nil)
	return items, err
}

// FetchIncremental returns the current snapshot so updates to pages and issues
// are always picked up; the returned cursor records the completion time.
func (c *Connector) FetchIncremental(
	ctx context.Context, ds *types.DataSourceConfig, old *types.SyncCursor,
) ([]types.FetchedItem, *types.SyncCursor, error) {
	if ds == nil {
		return nil, nil, datasource.ErrInvalidConfig
	}
	var items []types.FetchedItem
	emit := func(item types.FetchedItem) error {
		items = append(items, item)
		return nil
	}
	_ = old
	next, err := c.streamItems(ctx, ds, emit, nil)
	return items, next, err
}

// FetchStream emits each page or issue as it is fetched so the sync log shows
// live progress; checkpoints persist the cursor after every resource.
func (c *Connector) FetchStream(
	ctx context.Context, ds *types.DataSourceConfig, _ *types.SyncCursor, h datasource.StreamHandler,
) (*types.SyncCursor, error) {
	if ds == nil {
		return nil, datasource.ErrInvalidConfig
	}
	return c.streamItems(ctx, ds, func(item types.FetchedItem) error {
		return h.Emit(ctx, item)
	}, func(cursor *types.SyncCursor) error {
		return h.Checkpoint(ctx, cursor)
	})
}

func newCursor() *types.SyncCursor {
	return &types.SyncCursor{
		LastSyncTime: time.Now().UTC(),
		ConnectorCursor: map[string]interface{}{
			"platform": "atlassian",
		},
	}
}

func (c *Connector) streamItems(
	ctx context.Context,
	ds *types.DataSourceConfig,
	emit func(types.FetchedItem) error,
	checkpoint func(*types.SyncCursor) error,
) (*types.SyncCursor, error) {
	if len(ds.ResourceIDs) == 0 {
		return nil, fmt.Errorf("%w: select at least one Confluence page or Jira project resource", datasource.ErrInvalidConfig)
	}
	cli, _, err := c.configured(ds)
	if err != nil {
		return nil, err
	}
	seenResources := map[string]bool{}
	seenItems := map[string]bool{}
	emitOnce := func(item types.FetchedItem) error {
		if item.ExternalID == "" || seenItems[item.ExternalID] {
			return nil
		}
		seenItems[item.ExternalID] = true
		return emit(item)
	}
	doCheckpoint := func() error {
		if checkpoint == nil {
			return nil
		}
		return checkpoint(newCursor())
	}

	for _, resourceID := range ds.ResourceIDs {
		resourceID = strings.TrimSpace(resourceID)
		if resourceID == "" || seenResources[resourceID] {
			continue
		}
		seenResources[resourceID] = true
		ref, err := parseResourceID(resourceID)
		if err != nil {
			return nil, err
		}
		if ref.isConfluence() && !cli.cfg.confluenceEnabled() {
			continue
		}
		if !ref.isConfluence() && !cli.cfg.jiraEnabled() {
			continue
		}
		switch ref.kind {
		case resourceConfluencePage:
			content, err := cli.confluencePage(ctx, ref.pageID)
			if err != nil {
				return nil, fmt.Errorf("fetch Confluence page %s: %w", ref.pageID, err)
			}
			item, err := confluenceFetchedItem(cli, content, resourceID, ref.spaceKey)
			if err != nil {
				return nil, err
			}
			if err := emitOnce(item); err != nil {
				return nil, err
			}
		case resourceConfluenceSpace:
			pages, err := cli.confluenceSpacePages(ctx, ref.spaceKey)
			if err != nil {
				return nil, fmt.Errorf("list Confluence pages in space %s: %w", ref.spaceKey, err)
			}
			for _, summary := range pages {
				if summary.ID == "" {
					continue
				}
				content, err := cli.confluencePage(ctx, summary.ID)
				if err != nil {
					return nil, fmt.Errorf("fetch Confluence page %s: %w", summary.ID, err)
				}
				item, err := confluenceFetchedItem(cli, content, resourceID, ref.spaceKey)
				if err != nil {
					return nil, err
				}
				if err := emitOnce(item); err != nil {
					return nil, err
				}
			}
		case resourceJiraProject, resourceJiraRequirements, resourceJiraDefects:
			kinds := []resourceKind{ref.kind}
			if ref.kind == resourceJiraProject {
				kinds = []resourceKind{resourceJiraRequirements, resourceJiraDefects}
			}
			for _, kind := range kinds {
				issues, err := cli.jiraSearchIssues(ctx, jiraSearchJQL(ref.projectKey, kind, cli.cfg.jql))
				if err != nil {
					return nil, fmt.Errorf("search Jira %s in project %s: %w", kindLabel(kind), ref.projectKey, err)
				}
				for i := range issues {
					item := jiraFetchedItem(cli, &issues[i], resourceID)
					if err := emitOnce(item); err != nil {
						return nil, err
					}
				}
			}
		default:
			return nil, fmt.Errorf("%w: unsupported Atlassian resource %q", datasource.ErrInvalidConfig, resourceID)
		}
		if err := doCheckpoint(); err != nil {
			return nil, err
		}
	}
	if err := doCheckpoint(); err != nil {
		return nil, err
	}
	return newCursor(), nil
}

func kindLabel(kind resourceKind) string {
	if kind == resourceJiraDefects {
		return "defects"
	}
	return "requirements"
}

func markdownFileName(title string) string {
	title = strings.TrimSpace(title)
	title = strings.TrimSuffix(title, ".md")
	if title == "" {
		title = "untitled"
	}
	name := datasource.SanitizeFileName(title)
	if len(name) > 190 {
		name = name[:190]
		for len(name) > 0 && !utf8.ValidString(name) {
			name = name[:len(name)-1]
		}
	}
	return strings.TrimSpace(name) + ".md"
}

func confluenceFetchedItem(
	cli *client, content *confluenceContent, resourceID, spaceKey string,
) (types.FetchedItem, error) {
	if content == nil {
		return types.FetchedItem{}, errors.New("confluence returned an empty page")
	}
	markdown, err := cli.confluencePageMarkdown(content)
	if err != nil {
		return types.FetchedItem{}, err
	}
	effectiveSpace := spaceKey
	if content.Space.Key != "" {
		effectiveSpace = content.Space.Key
	}
	title := strings.TrimSpace(content.Title)
	if title == "" {
		title = "Confluence page " + content.ID
	}
	updated := parseAtlassianTime(content.Version.When)
	return types.FetchedItem{
		ExternalID:       pageResourceID(effectiveSpace, content.ID),
		Title:            title,
		Content:          []byte(markdown),
		ContentType:      "text/markdown",
		FileName:         markdownFileName(title),
		URL:              cli.confluencePageURL(content),
		UpdatedAt:        updated,
		CreatedAt:        updated,
		SourceResourceID: resourceID,
		Metadata: map[string]string{
			"platform":  "atlassian",
			"source":    "confluence",
			"channel":   "atlassian",
			"space_key": effectiveSpace,
			"page_id":   content.ID,
		},
	}, nil
}

func jiraFetchedItem(cli *client, issue *jiraIssue, resourceID string) types.FetchedItem {
	summary := strings.TrimSpace(issue.Fields.Summary)
	title := issue.Key
	if summary != "" {
		title = "[" + issue.Key + "] " + summary
	}
	issueURL := cli.jiraIssueURL(issue.Key)
	markdown := jiraIssueMarkdown(issue, issueURL)
	projectKey := ""
	if idx := strings.Index(issue.Key, "-"); idx > 0 {
		projectKey = issue.Key[:idx]
	}
	return types.FetchedItem{
		ExternalID:       "jira:" + issue.Key,
		Title:            title,
		Content:          []byte(markdown),
		ContentType:      "text/markdown",
		FileName:         markdownFileName(issue.Key + " " + summary),
		URL:              issueURL,
		UpdatedAt:        cli.jiraIssueTime(issue),
		CreatedAt:        parseAtlassianTime(issue.Fields.Created),
		SourceResourceID: resourceID,
		Metadata: map[string]string{
			"platform":    "atlassian",
			"source":      "jira",
			"channel":     "atlassian",
			"project_key": projectKey,
			"issue_key":   issue.Key,
			"issue_type":  issue.Fields.IssueType.Name,
		},
	}
}
