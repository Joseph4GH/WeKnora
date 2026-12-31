package atlassian

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	jiraAPIPrefix      = "/rest/api/3"
	jiraPageSize       = 50
	maxJiraPages       = 100 // 5,000 issues per search cap
	jiraIssueFields    = "summary,description,issuetype,status,priority,assignee,reporter,labels,created,updated,parent,project"
	jiraRequirementJQL = "issuetype in (Epic, Story)"
	jiraDefectJQL      = "issuetype in (Bug, Defect)"
)

type jiraUser struct {
	DisplayName  string `json:"displayName"`
	EmailAddress string `json:"emailAddress"`
	Name         string `json:"name"`
}

func (u *jiraUser) label() string {
	if u == nil {
		return ""
	}
	if u.DisplayName != "" {
		return u.DisplayName
	}
	if u.EmailAddress != "" {
		return u.EmailAddress
	}
	return u.Name
}

type jiraNamed struct {
	Name string `json:"name"`
}

type jiraParent struct {
	Key    string `json:"key"`
	Fields struct {
		Summary string `json:"summary"`
	} `json:"fields"`
}

type jiraIssue struct {
	ID     string `json:"id"`
	Key    string `json:"key"`
	Fields struct {
		Summary     string          `json:"summary"`
		Description json.RawMessage `json:"description"`
		IssueType   jiraNamed       `json:"issuetype"`
		Status      jiraNamed       `json:"status"`
		Priority    *jiraNamed      `json:"priority"`
		Assignee    *jiraUser       `json:"assignee"`
		Reporter    *jiraUser       `json:"reporter"`
		Labels      []string        `json:"labels"`
		Created     string          `json:"created"`
		Updated     string          `json:"updated"`
		Parent      *jiraParent     `json:"parent"`
	} `json:"fields"`
}

type jiraProject struct {
	ID             string            `json:"id"`
	Key            string            `json:"key"`
	Name           string            `json:"name"`
	ProjectTypeKey string            `json:"projectTypeKey"`
	AvatarURLs     map[string]string `json:"avatarUrls"`
}

type jiraProjectSearch struct {
	Values     []jiraProject `json:"values"`
	IsLast     bool          `json:"isLast"`
	StartAt    int           `json:"startAt"`
	MaxResults int           `json:"maxResults"`
	Total      int           `json:"total"`
}

type jiraSearchJQLResponse struct {
	Issues        []jiraIssue `json:"issues"`
	NextPageToken string      `json:"nextPageToken"`
	IsLast        bool        `json:"isLast"`
}

type jiraSearchLegacyResponse struct {
	Issues     []jiraIssue `json:"issues"`
	StartAt    int         `json:"startAt"`
	MaxResults int         `json:"maxResults"`
	Total      int         `json:"total"`
}

func (c *client) pingJira(ctx context.Context) error {
	var out map[string]interface{}
	return c.getJSON(ctx, jiraAPIPrefix+"/myself", &out)
}

func (c *client) jiraProjects(ctx context.Context) ([]jiraProject, error) {
	var all []jiraProject
	for start := 0; start < maxJiraPages*jiraPageSize; start += jiraPageSize {
		endpoint := fmt.Sprintf("%s/project/search?maxResults=%d&startAt=%d", jiraAPIPrefix, jiraPageSize, start)
		var page jiraProjectSearch
		if err := c.getJSON(ctx, endpoint, &page); err != nil {
			if isStatus(err, 404, 405) && start == 0 {
				// Older Jira deployments expose only the unpaginated project list.
				var legacy []jiraProject
				if legacyErr := c.getJSON(ctx, jiraAPIPrefix+"/project", &legacy); legacyErr != nil {
					return nil, err
				}
				return legacy, nil
			}
			return nil, err
		}
		all = append(all, page.Values...)
		if page.IsLast || len(page.Values) == 0 || len(all) >= page.Total && page.Total > 0 {
			break
		}
		if len(page.Values) < jiraPageSize {
			break
		}
	}
	return all, nil
}

func jqlForProject(projectKey string, kind resourceKind) string {
	return jiraSearchJQL(projectKey, kind, "")
}

// jiraSearchJQL builds the sync query for one Jira resource group. A user
// supplied JQL scope is ANDed into the query so the imported issues stay within
// the same range used to load the selectable projects.
func jiraSearchJQL(projectKey string, kind resourceKind, scope string) string {
	var condition string
	switch kind {
	case resourceJiraDefects:
		condition = jiraDefectJQL
	default:
		condition = jiraRequirementJQL
	}
	jql := fmt.Sprintf(`project = "%s" AND %s`, escapeJQLString(projectKey), condition)
	scope = stripJQLOrderBy(strings.TrimSpace(scope))
	if scope != "" {
		jql += " AND (" + scope + ")"
	}
	return jql + " ORDER BY updated ASC"
}

func stripJQLOrderBy(jql string) string {
	if idx := strings.Index(strings.ToLower(jql), " order by "); idx >= 0 {
		return strings.TrimSpace(jql[:idx])
	}
	return jql
}

// jiraProjectsInScope narrows the listed Jira projects to those referenced by
// issues matching a user supplied JQL. An empty JQL keeps the full project list.
func (c *client) jiraProjectsInScope(ctx context.Context, jql string) ([]jiraProject, error) {
	jql = strings.TrimSpace(jql)
	if jql == "" {
		return c.jiraProjects(ctx)
	}
	issues, err := c.jiraSearchIssues(ctx, jql)
	if err != nil {
		return nil, fmt.Errorf("apply Jira JQL scope: %w", err)
	}
	keys := map[string]bool{}
	for i := range issues {
		if idx := strings.Index(issues[i].Key, "-"); idx > 0 {
			keys[issues[i].Key[:idx]] = true
		}
	}
	projects, err := c.jiraProjects(ctx)
	if err != nil {
		return nil, err
	}
	var scoped []jiraProject
	for _, project := range projects {
		if keys[project.Key] {
			scoped = append(scoped, project)
		}
	}
	return scoped, nil
}

func escapeJQLString(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	return strings.ReplaceAll(value, `"`, `\"`)
}

func (c *client) jiraSearchIssues(ctx context.Context, jql string) ([]jiraIssue, error) {
	issues, err := c.jiraSearchIssuesV3(ctx, jql)
	if err == nil {
		return issues, nil
	}
	if !isStatus(err, 404, 405, 410) {
		return nil, err
	}
	return c.jiraSearchIssuesLegacy(ctx, jql)
}

func (c *client) jiraSearchIssuesV3(ctx context.Context, jql string) ([]jiraIssue, error) {
	var all []jiraIssue
	nextPageToken := ""
	for page := 0; page < maxJiraPages; page++ {
		query := url.Values{}
		query.Set("jql", jql)
		query.Set("fields", jiraIssueFields)
		query.Set("maxResults", fmt.Sprint(jiraPageSize))
		if nextPageToken != "" {
			query.Set("nextPageToken", nextPageToken)
		}
		var resp jiraSearchJQLResponse
		if err := c.getJSON(ctx, jiraAPIPrefix+"/search/jql?"+query.Encode(), &resp); err != nil {
			return nil, err
		}
		all = append(all, resp.Issues...)
		if resp.IsLast || resp.NextPageToken == "" || len(resp.Issues) == 0 {
			break
		}
		nextPageToken = resp.NextPageToken
	}
	return all, nil
}

func (c *client) jiraSearchIssuesLegacy(ctx context.Context, jql string) ([]jiraIssue, error) {
	var all []jiraIssue
	for start := 0; start < maxJiraPages*jiraPageSize; start += jiraPageSize {
		query := url.Values{}
		query.Set("jql", jql)
		query.Set("fields", jiraIssueFields)
		query.Set("maxResults", fmt.Sprint(jiraPageSize))
		query.Set("startAt", fmt.Sprint(start))
		var resp jiraSearchLegacyResponse
		if err := c.getJSON(ctx, jiraAPIPrefix+"/search?"+query.Encode(), &resp); err != nil {
			return nil, err
		}
		all = append(all, resp.Issues...)
		if len(resp.Issues) == 0 || len(all) >= resp.Total {
			break
		}
	}
	return all, nil
}

func (c *client) jiraIssueURL(issueKey string) string {
	return c.cfg.baseURL + "/browse/" + url.PathEscape(issueKey)
}

// jiraIssueMarkdown renders one issue as a standalone Markdown document with
// all metadata needed to reason about the requirement or defect later.
func jiraIssueMarkdown(issue *jiraIssue, issueURL string) string {
	if issue == nil {
		return ""
	}
	var b strings.Builder
	summary := strings.TrimSpace(issue.Fields.Summary)
	if summary == "" {
		summary = issue.Key
	}
	fmt.Fprintf(&b, "# [%s] %s\n\n", issue.Key, summary)
	fmt.Fprintf(&b, "- **Key**: %s\n", issue.Key)
	if issue.Fields.IssueType.Name != "" {
		fmt.Fprintf(&b, "- **Type**: %s\n", issue.Fields.IssueType.Name)
	}
	if issue.Fields.Status.Name != "" {
		fmt.Fprintf(&b, "- **Status**: %s\n", issue.Fields.Status.Name)
	}
	if issue.Fields.Priority != nil && issue.Fields.Priority.Name != "" {
		fmt.Fprintf(&b, "- **Priority**: %s\n", issue.Fields.Priority.Name)
	}
	if assignee := issue.Fields.Assignee.label(); assignee != "" {
		fmt.Fprintf(&b, "- **Assignee**: %s\n", assignee)
	}
	if reporter := issue.Fields.Reporter.label(); reporter != "" {
		fmt.Fprintf(&b, "- **Reporter**: %s\n", reporter)
	}
	if len(issue.Fields.Labels) > 0 {
		fmt.Fprintf(&b, "- **Labels**: %s\n", strings.Join(issue.Fields.Labels, ", "))
	}
	if parent := issue.Fields.Parent; parent != nil && parent.Key != "" {
		if strings.TrimSpace(parent.Fields.Summary) != "" {
			fmt.Fprintf(&b, "- **Parent**: %s (%s)\n", parent.Key, strings.TrimSpace(parent.Fields.Summary))
		} else {
			fmt.Fprintf(&b, "- **Parent**: %s\n", parent.Key)
		}
	}
	if created := parseAtlassianTime(issue.Fields.Created); !created.IsZero() {
		fmt.Fprintf(&b, "- **Created**: %s\n", created.UTC().Format(time.RFC3339))
	}
	if updated := parseAtlassianTime(issue.Fields.Updated); !updated.IsZero() {
		fmt.Fprintf(&b, "- **Updated**: %s\n", updated.UTC().Format(time.RFC3339))
	}
	if issueURL != "" {
		fmt.Fprintf(&b, "- **Link**: %s\n", issueURL)
	}
	description := adfToMarkdown(issue.Fields.Description)
	if description != "" {
		b.WriteString("\n## Description\n\n")
		b.WriteString(description)
		b.WriteString("\n")
	}
	return strings.TrimSpace(b.String()) + "\n"
}

func (c *client) jiraIssueTime(issue *jiraIssue) time.Time {
	if issue == nil {
		return time.Time{}
	}
	updated := parseAtlassianTime(issue.Fields.Updated)
	if !updated.IsZero() {
		return updated
	}
	return parseAtlassianTime(issue.Fields.Created)
}
