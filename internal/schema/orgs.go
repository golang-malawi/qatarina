package schema

type Org struct {
	ID         int32  `json:"id"`
	Name       string `json:"name"`
	Address    string `json:"address,omitempty"`
	Country    string `json:"country,omitempty"`
	GithubURL  string `json:"github_url,omitempty"`
	WebsiteURL string `json:"website_url,omitempty"`
	CreatedBy  int64  `json:"created_by,omitempty"`
	CreatedAt  string `json:"created_at,omitempty"`
	UpdatedAt  string `json:"updated_at,omitempty"`
	// A user's own organization for their personal projects
	IsPersonal bool `json:"is_personal"`
	// The signed-in user's role; empty when they aren't a member
	RoleID       int32  `json:"role_id,omitempty"`
	RoleName     string `json:"role_name,omitempty"`
	MemberCount  int64  `json:"member_count"`
	ProjectCount int64  `json:"project_count"`
}

type CreateOrgRequest struct {
	Name       string `json:"name" validate:"required"`
	Address    string `json:"address,omitempty"`
	Country    string `json:"country,omitempty"`
	GithubURL  string `json:"github_url,omitempty"`
	WebsiteURL string `json:"website_url,omitempty"`
}

type UpdateOrgRequest struct {
	// Ignored: the organization in the path is the one updated
	ID         int32  `json:"id"`
	Name       string `json:"name" validate:"required"`
	Address    string `json:"address,omitempty"`
	Country    string `json:"country,omitempty"`
	GithubURL  string `json:"github_url,omitempty"`
	WebsiteURL string `json:"website_url,omitempty"`
}

type OrgListResponse struct {
	Total int   `json:"total"`
	Orgs  []Org `json:"orgs"`
}
