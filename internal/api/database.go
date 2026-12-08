package api

import "context"

// Database methods take the engine ("postgres" or "redis") and call db.<engine>.<action>.

func (c *Client) ListDatabases(ctx context.Context, engine, project string) ([]Database, error) {
	var all []Database
	for page := 1; ; page++ {
		body := struct {
			Project  string   `json:"project"`
			Paginate paginate `json:"paginate"`
		}{project, paginate{Page: page, PerPage: 100}}
		var out struct {
			Items    []Database `json:"items"`
			Paginate struct {
				Next bool `json:"next"`
			} `json:"paginate"`
		}
		if err := c.Invoke(ctx, "db."+engine+".list", body, &out); err != nil {
			return nil, err
		}
		all = append(all, out.Items...)
		if !out.Paginate.Next || len(out.Items) == 0 {
			return all, nil
		}
	}
}

func (c *Client) GetDatabase(ctx context.Context, engine, project, name string) (*DatabaseDetail, error) {
	body := struct {
		Project string `json:"project"`
		Name    string `json:"name"`
	}{project, name}
	var out DatabaseDetail
	if err := c.Invoke(ctx, "db."+engine+".get", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateDatabaseParams is the db.<engine>.create body. Version, User and
// Database are postgres-only.
type CreateDatabaseParams struct {
	Location    string  `json:"location"`
	Name        string  `json:"name"`
	Version     string  `json:"version,omitempty"`
	User        string  `json:"user,omitempty"`
	Password    string  `json:"password"`
	Database    string  `json:"database,omitempty"`
	StorageSize int64   `json:"storageSize"`
	CPU         float64 `json:"cpu"`
	Memory      int64   `json:"memory"`
}

func (c *Client) CreateDatabase(ctx context.Context, engine, project string, p CreateDatabaseParams) (string, error) {
	body := struct {
		Project string `json:"project"`
		CreateDatabaseParams
	}{project, p}
	var out struct {
		ID string `json:"id"`
	}
	if err := c.Invoke(ctx, "db."+engine+".create", body, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

func (c *Client) DeleteDatabase(ctx context.Context, engine, project, name string) error {
	body := struct {
		Project string `json:"project"`
		Name    string `json:"name"`
	}{project, name}
	return c.Invoke(ctx, "db."+engine+".delete", body, nil)
}
