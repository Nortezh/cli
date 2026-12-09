package api

import "context"

func (c *Client) ListDisks(ctx context.Context, project string) ([]Disk, error) {
	var all []Disk
	for page := 1; ; page++ {
		body := struct {
			Project  string   `json:"project"`
			Paginate paginate `json:"paginate"`
		}{project, paginate{Page: page, PerPage: 100}}
		var out struct {
			Items    []Disk `json:"items"`
			Paginate struct {
				Next bool `json:"next"`
			} `json:"paginate"`
		}
		if err := c.Invoke(ctx, "disk.list", body, &out); err != nil {
			return nil, err
		}
		all = append(all, out.Items...)
		if !out.Paginate.Next || len(out.Items) == 0 {
			return all, nil
		}
	}
}

func (c *Client) GetDisk(ctx context.Context, project, name string) (*DiskDetail, error) {
	body := struct {
		Project string `json:"project"`
		Name    string `json:"name"`
	}{project, name}
	var out DiskDetail
	if err := c.Invoke(ctx, "disk.get", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateDisk and UpdateDisk take size in MB.
func (c *Client) CreateDisk(ctx context.Context, project, location, name string, size int64) (string, error) {
	return c.writeDisk(ctx, "disk.create", project, location, name, size)
}

func (c *Client) UpdateDisk(ctx context.Context, project, location, name string, size int64) (string, error) {
	return c.writeDisk(ctx, "disk.update", project, location, name, size)
}

func (c *Client) writeDisk(ctx context.Context, method, project, location, name string, size int64) (string, error) {
	body := struct {
		Project  string `json:"project"`
		Location string `json:"location"`
		Name     string `json:"name"`
		Size     int64  `json:"size"`
	}{project, location, name, size}
	var out struct {
		ID string `json:"id"`
	}
	if err := c.Invoke(ctx, method, body, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

func (c *Client) DeleteDisk(ctx context.Context, project, name string) error {
	body := struct {
		Project string `json:"project"`
		Name    string `json:"name"`
	}{project, name}
	return c.Invoke(ctx, "disk.delete", body, nil)
}
