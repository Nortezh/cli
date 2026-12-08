package api

import "context"

// ListEnvGroups returns every env group in the project. Pages until the
// backend reports no next page. Items carry a variable count, not the data.
func (c *Client) ListEnvGroups(ctx context.Context, project string) ([]EnvGroup, error) {
	var all []EnvGroup
	for page := 1; ; page++ {
		body := struct {
			Project  string   `json:"project"`
			Paginate paginate `json:"paginate"`
		}{project, paginate{Page: page, PerPage: 1000}}
		var out struct {
			Items    []EnvGroup `json:"items"`
			Paginate struct {
				Next bool `json:"next"`
			} `json:"paginate"`
		}
		if err := c.Invoke(ctx, "envgroup.list", body, &out); err != nil {
			return nil, err
		}
		all = append(all, out.Items...)
		if !out.Paginate.Next || len(out.Items) == 0 {
			return all, nil
		}
	}
}

func (c *Client) GetEnvGroup(ctx context.Context, project, name string) (*EnvGroupDetail, error) {
	body := struct {
		Project string `json:"project"`
		Name    string `json:"name"`
	}{project, name}
	var out EnvGroupDetail
	if err := c.Invoke(ctx, "envgroup.get", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) CreateEnvGroup(ctx context.Context, project, name string, data map[string]string) (string, error) {
	body := struct {
		Project string            `json:"project"`
		Name    string            `json:"name"`
		Data    map[string]string `json:"data"`
	}{project, name, data}
	var out struct {
		ID string `json:"id"`
	}
	if err := c.Invoke(ctx, "envgroup.create", body, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

// UpdateEnvGroup replaces the whole data map: keys not in data are removed.
func (c *Client) UpdateEnvGroup(ctx context.Context, project, name string, data map[string]string) error {
	body := struct {
		Project string            `json:"project"`
		Name    string            `json:"name"`
		Data    map[string]string `json:"data"`
	}{project, name, data}
	return c.Invoke(ctx, "envgroup.update", body, nil)
}

func (c *Client) DeleteEnvGroup(ctx context.Context, project, name string) error {
	body := struct {
		Project string `json:"project"`
		Name    string `json:"name"`
	}{project, name}
	return c.Invoke(ctx, "envgroup.delete", body, nil)
}
