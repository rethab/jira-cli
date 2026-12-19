package jira

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strconv"
	"strings"

	"github.com/rethab/jira-cli/pkg/adf"
)

// CreateResponse struct holds response from POST /issue endpoint.
type CreateResponse struct {
	ID  string `json:"id"`
	Key string `json:"key"`
}

// WikiMarkup is a description already written in Jira wiki markup. Unlike a plain string it is sent
// as is, without the Markdown conversion, so it only works with the v2 API.
type WikiMarkup string

// CreateRequest struct holds request data for create request.
type CreateRequest struct {
	Project   string
	Name      string
	IssueType string
	// ParentIssueKey sets the parent of the new issue. Cloud, next-gen projects
	// and sub-tasks always use the standard parent field. For other issue types
	// in classic projects on non-Cloud installations (Server/Data Center, or an
	// unset installation type) it goes into the Epic Link custom field
	// (EpicField) when that is set. Without EpicField it is sent as the standard
	// parent field, as the key would otherwise be dropped silently; Server/DC
	// rejects it loudly rather than ignoring it.
	ParentIssueKey string
	Summary        string
	// Body is the description: a string (Markdown, converted to wiki markup), WikiMarkup (v2, sent as is),
	// or *adf.ADF and json.RawMessage (v3, sent as is).
	Body             any
	Reporter         string
	Assignee         string
	Priority         string
	Labels           []string
	Components       []string
	FixVersions      []string
	AffectsVersions  []string
	OriginalEstimate string
	// EpicField is the dynamic epic field name
	// that changes per jira installation.
	EpicField string
	// SubtaskField is usually called "Sub-task" but is
	// case-sensitive in Jira and can differ slightly
	// in different Jira versions.
	SubtaskField string
	// CustomFields holds all custom fields passed
	// while creating an issue.
	CustomFields map[string]string

	projectType            string
	installationType       string
	configuredCustomFields []IssueTypeField
}

// ForProjectType sets jira project type.
func (cr *CreateRequest) ForProjectType(pt string) {
	cr.projectType = pt
}

// ForInstallationType sets the jira installation type, Cloud or Local.
func (cr *CreateRequest) ForInstallationType(it string) {
	cr.installationType = it
}

// WithCustomFields sets valid custom fields for the issue.
func (cr *CreateRequest) WithCustomFields(cf []IssueTypeField) {
	cr.configuredCustomFields = cf
}

// Create creates an issue using v3 version of the POST /issue endpoint.
func (c *Client) Create(req *CreateRequest) (*CreateResponse, error) {
	return c.create(req, apiVersion3)
}

// CreateV2 creates an issue using v2 version of the POST /issue endpoint.
func (c *Client) CreateV2(req *CreateRequest) (*CreateResponse, error) {
	return c.create(req, apiVersion2)
}

func (c *Client) create(req *CreateRequest, ver string) (*CreateResponse, error) {
	data := c.getRequestData(req)

	body, err := json.Marshal(&data)
	if err != nil {
		return nil, err
	}

	header := Header{
		"Accept":       "application/json",
		"Content-Type": "application/json",
	}

	var res *http.Response

	switch ver {
	case apiVersion2:
		res, err = c.PostV2(context.Background(), "/issue", body, header)
	default:
		res, err = c.Post(context.Background(), "/issue", body, header)
	}

	if err != nil {
		return nil, err
	}
	if res == nil {
		return nil, ErrEmptyResponse
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusCreated {
		return nil, formatUnexpectedResponse(res)
	}

	var out CreateResponse

	err = json.NewDecoder(res.Body).Decode(&out)

	return &out, err
}

// usesParentField reports whether ParentIssueKey goes into the standard parent
// field rather than the Epic Link custom field.
func (cr *CreateRequest) usesParentField() bool {
	subtaskField := IssueTypeSubTask
	if cr.SubtaskField != "" {
		subtaskField = cr.SubtaskField
	}

	return cr.installationType == InstallationTypeCloud ||
		cr.projectType == ProjectTypeNextGen ||
		strings.EqualFold(cr.IssueType, subtaskField) ||
		cr.EpicField == ""
}

func (c *Client) getRequestData(req *CreateRequest) *createRequest {
	if req.Labels == nil {
		req.Labels = []string{}
	}

	cf := createFields{
		Project: struct {
			Key string `json:"key"`
		}{Key: req.Project},
		IssueType: struct {
			Name string `json:"name"`
		}{Name: req.IssueType},
		Name:      req.Name,
		Summary:   req.Summary,
		Labels:    req.Labels,
		epicField: req.EpicField,
	}

	cf.Description = c.description(req.Body)

	data := createRequest{
		Update: struct{}{},
		Fields: createFieldsMarshaler{cf},
	}

	if req.ParentIssueKey != "" {
		if req.usesParentField() {
			data.Fields.M.Parent = &struct {
				Key string `json:"key"`
			}{Key: req.ParentIssueKey}
		} else {
			data.Fields.M.Name = req.ParentIssueKey
		}
	}
	if req.Reporter != "" {
		if req.installationType == InstallationTypeLocal {
			data.Fields.M.Reporter = &nameOrAccountID{Name: &req.Reporter}
		} else {
			data.Fields.M.Reporter = &nameOrAccountID{AccountID: &req.Reporter}
		}
	}
	if req.Assignee != "" {
		data.Fields.M.Assignee = assigneeField(req.Assignee, req.installationType)
	}
	if req.Priority != "" {
		data.Fields.M.Priority = &struct {
			Name string `json:"name,omitempty"`
		}{Name: req.Priority}
	}
	if len(req.Components) > 0 {
		comps := make([]struct {
			Name string `json:"name,omitempty"`
		}, 0, len(req.Components))

		for _, c := range req.Components {
			comps = append(comps, struct {
				Name string `json:"name,omitempty"`
			}{c})
		}
		data.Fields.M.Components = comps
	}
	if len(req.FixVersions) > 0 {
		versions := make([]struct {
			Name string `json:"name,omitempty"`
		}, 0, len(req.FixVersions))

		for _, v := range req.FixVersions {
			versions = append(versions, struct {
				Name string `json:"name,omitempty"`
			}{v})
		}
		data.Fields.M.FixVersions = versions
	}
	if len(req.AffectsVersions) > 0 {
		versions := make([]struct {
			Name string `json:"name,omitempty"`
		}, 0, len(req.AffectsVersions))

		for _, v := range req.AffectsVersions {
			versions = append(versions, struct {
				Name string `json:"name,omitempty"`
			}{v})
		}
		data.Fields.M.AffectsVersions = versions
	}
	if req.OriginalEstimate != "" {
		data.Fields.M.TimeTracking = &struct {
			OriginalEstimate string `json:"originalEstimate,omitempty"`
		}{OriginalEstimate: req.OriginalEstimate}
	}

	constructCustomFields(req.CustomFields, req.configuredCustomFields, &data)

	return &data
}

func (c *Client) description(body any) any {
	switch v := body.(type) {
	case string:
		return c.ToJiraMD(v)
	case WikiMarkup:
		return string(v)
	case *adf.ADF, json.RawMessage:
		return v
	}
	return nil
}

// assigneeField builds the assignee payload for a create request. Jira unassigns an issue
// when the assignee id is null and falls back to the project's default assignee when it is
// "-1", the same magic values the assignee endpoint uses. nameOrAccountID cannot express the
// null case since its fields are omitempty, so the key is always emitted here instead.
func assigneeField(assignee, installationType string) any {
	id := &assignee

	switch assignee {
	case AssigneeNone:
		id = nil
	case AssigneeDefault:
		def := assigneeDefaultID
		id = &def
	}

	if installationType == InstallationTypeLocal {
		return struct {
			Name *string `json:"name"`
		}{Name: id}
	}
	return struct {
		AccountID *string `json:"accountId"`
	}{AccountID: id}
}

// CustomFieldMatches reports whether a key passed on the command line refers to the configured field,
// either by its name as a dash-separated identifier or by its field id.
// Create, edit, and validation must all go through this so they agree on which keys are applied.
func CustomFieldMatches(key string, configured IssueTypeField) bool {
	if key == "" {
		return false
	}

	if strings.EqualFold(key, configured.Key) {
		return true
	}

	identifier := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(configured.Name)), " ", "-")
	return identifier == strings.ToLower(key)
}

func constructCustomFields(fields map[string]string, configuredFields []IssueTypeField, data *createRequest) {
	if len(fields) == 0 || len(configuredFields) == 0 {
		return
	}

	data.Fields.M.customFields = make(customField)

	for key, val := range fields {
		for _, configured := range configuredFields {
			if !CustomFieldMatches(key, configured) {
				continue
			}

			switch configured.Schema.DataType {
			case customFieldFormatOption:
				data.Fields.M.customFields[configured.Key] = customFieldTypeOption{Value: val}
			case customFieldFormatOptionWithChild:
				data.Fields.M.customFields[configured.Key] = parseCascadingValue(val)
			case customFieldFormatProject:
				data.Fields.M.customFields[configured.Key] = customFieldTypeProject{Value: val}
			case customFieldFormatArray:
				pieces := strings.Split(strings.TrimSpace(val), ",")
				if configured.Schema.Items == customFieldFormatOption {
					items := make([]customFieldTypeOption, 0, len(pieces))
					for _, p := range pieces {
						items = append(items, customFieldTypeOption{Value: p})
					}
					data.Fields.M.customFields[configured.Key] = items
				} else {
					data.Fields.M.customFields[configured.Key] = pieces
				}
			case customFieldFormatNumber:
				num, err := strconv.ParseFloat(val, 64) //nolint:gomnd
				if err != nil {
					// Let Jira API handle data type error for now.
					data.Fields.M.customFields[configured.Key] = val
				} else {
					data.Fields.M.customFields[configured.Key] = customFieldTypeNumber(num)
				}
			default:
				data.Fields.M.customFields[configured.Key] = val
			}
		}
	}
}

type createRequest struct {
	Update struct{}              `json:"update"`
	Fields createFieldsMarshaler `json:"fields"`
}

type nameOrAccountID struct {
	Name      *string `json:"name,omitempty"`      // For local installation.
	AccountID *string `json:"accountId,omitempty"` // For cloud installation.
}

type createFields struct {
	Project struct {
		Key string `json:"key"`
	} `json:"project"`
	IssueType struct {
		Name string `json:"name"`
	} `json:"issuetype"`
	Parent *struct {
		Key string `json:"key"`
	} `json:"parent,omitempty"`
	Name        string           `json:"name,omitempty"`
	Summary     string           `json:"summary"`
	Description any              `json:"description,omitempty"`
	Reporter    *nameOrAccountID `json:"reporter,omitempty"`
	Assignee    any              `json:"assignee,omitempty"`
	Priority    *struct {
		Name string `json:"name,omitempty"`
	} `json:"priority,omitempty"`
	Labels     []string `json:"labels,omitempty"`
	Components []struct {
		Name string `json:"name,omitempty"`
	} `json:"components,omitempty"`
	FixVersions []struct {
		Name string `json:"name,omitempty"`
	} `json:"fixVersions,omitempty"`
	AffectsVersions []struct {
		Name string `json:"name,omitempty"`
	} `json:"versions,omitempty"`
	TimeTracking *struct {
		OriginalEstimate string `json:"originalEstimate,omitempty"`
	} `json:"timetracking,omitempty"`
	epicField    string
	customFields customField
}

type createFieldsMarshaler struct {
	M createFields
}

// MarshalJSON is a custom marshaler to handle dynamic field.
func (cfm *createFieldsMarshaler) MarshalJSON() ([]byte, error) {
	m, err := json.Marshal(cfm.M)
	if err != nil {
		return m, err
	}

	var temp any
	if err := json.Unmarshal(m, &temp); err != nil {
		return nil, err
	}
	dm := temp.(map[string]any)

	if epic, ok := dm["name"]; ok {
		if cfm.M.epicField != "" {
			dm[cfm.M.epicField] = epic
		}
		delete(dm, "name")
	}

	// The round trip above turns numbers into float64, which rounds large integers and rejects ones out of
	// range, so a raw document has to be put back as it was given.
	if raw, ok := cfm.M.Description.(json.RawMessage); ok {
		dm["description"] = raw
	}

	maps.Copy(dm, cfm.M.customFields)

	return json.Marshal(dm)
}
